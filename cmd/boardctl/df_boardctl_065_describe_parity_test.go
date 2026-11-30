package main

// DF-BOARDCTL-065: describe-parity gate.
//
// Every flag a command REGISTERS must be named by the surfaces that describe
// it: the command's own `-h` usage closure and, for the create/update/show
// entries, the root usageText const. Those surfaces are hand-maintained
// fs.Usage strings — flag.PrintDefaults never runs — so a registered flag no
// surface mentions is invisible everywhere at once. That is exactly how the
// BT-099 drift shipped: create/update grew --parent/--expected-files/
// --verify-steps and show grew --json while usageText, the `-h` closures and
// the README kept silence, and the pre-existing parity test
// (TestRootUsageTextCreateUpdateMatchClosures) stayed green because it
// compares usageText against the `-h` closure — two description surfaces
// that drifted together. This gate anchors one level deeper: the flag
// REGISTRATIONS (fs.String/fs.Bool/fs.Var/addCFlag/useSkipBad) are extracted
// from the command sources themselves, so a new registration fails the gate
// until a usage line documents it.
//
// Known limitation (zero false positives by construction): a flag
// registered through any helper other than addCFlag/useSkipBad, or via a
// table loop instead of a literal registration call, is invisible to the
// scan — the gate under-covers rather than over-fails.

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	// df065FlagSetDeclRe matches the `newFlagSet("cmd")` declaration each
	// command builds its flagset through.
	df065FlagSetDeclRe = regexp.MustCompile(`newFlagSet\("([^"]+)"\)`)
	// df065ValueFlagRe matches literal fs.String/fs.Bool registrations.
	df065ValueFlagRe = regexp.MustCompile(`fs\.(?:String|Bool)\("([^"]+)"`)
	// df065VarFlagRe matches fs.Var(&sink, "name", ...) registrations.
	df065VarFlagRe = regexp.MustCompile(`fs\.Var\([^,]*,\s*"([^"]+)"`)
	// df065CFlagRe / df065SkipBadRe match the two shared registration
	// helpers: addCFlag registers -C, useSkipBad registers --skip-bad-lines.
	df065CFlagRe   = regexp.MustCompile(`addCFlag\(fs`)
	df065SkipBadRe = regexp.MustCompile(`useSkipBad\(fs`)
)

// df065RegisteredFlags scans the package sources (non-test .go files) and
// maps each newFlagSet("cmd") declaration to the flag names registered on
// it. Registrations are attributed line-by-line to the nearest preceding
// newFlagSet declaration in the same function body; a body with no
// declaration contributes nothing (the hook verbs register their flags on a
// flagset built by hookFlagSet, whose own body registers only -C — those
// verb flags are outside the scan, as documented above).
func df065RegisteredFlags(t *testing.T) map[string][]string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string][]string{}
	seen := map[string]map[string]bool{}
	add := func(cmd, name string) {
		if seen[cmd] == nil {
			seen[cmd] = map[string]bool{}
		}
		if !seen[cmd][name] {
			seen[cmd][name] = true
			registered[cmd] = append(registered[cmd], name)
		}
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		raw, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		// Split into function bodies: each starts at a "func " line and
		// runs to the next one (or EOF).
		starts := []int{}
		for i, line := range lines {
			if strings.HasPrefix(line, "func ") {
				starts = append(starts, i)
			}
		}
		for si, start := range starts {
			end := len(lines)
			if si+1 < len(starts) {
				end = starts[si+1]
			}
			cmd := ""
			for _, line := range lines[start:end] {
				if m := df065FlagSetDeclRe.FindStringSubmatch(line); m != nil {
					cmd = m[1]
					continue
				}
				if cmd == "" {
					continue
				}
				for _, m := range df065ValueFlagRe.FindAllStringSubmatch(line, -1) {
					add(cmd, m[1])
				}
				for _, m := range df065VarFlagRe.FindAllStringSubmatch(line, -1) {
					add(cmd, m[1])
				}
				if df065CFlagRe.MatchString(line) {
					add(cmd, "C")
				}
				if df065SkipBadRe.MatchString(line) {
					add(cmd, "skip-bad-lines")
				}
			}
		}
	}
	if len(registered) == 0 {
		t.Fatal("scanned zero flagsets — the extractor is blind (package layout changed?)")
	}
	return registered
}

// df065UsageTextEntryFlags extracts the `--flag` tokens from one command's
// usageText entry (the 2-space line plus its deeper-hanging continuation
// lines, the convention TestSkillCoverageParserProvesGatesBite pins).
func df065UsageTextEntryFlags(t *testing.T, cmd string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	lines := strings.Split(usageText, "\n")
	start := -1
	for i, line := range lines {
		if leadingSpaces(line) == 2 && strings.HasPrefix(strings.TrimSpace(line), cmd+" ") {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("usageText has no entry line for %q", cmd)
	}
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if i > start && leadingSpaces(line) <= 2 {
			break
		}
		for _, m := range rootFlagRe.FindAllStringSubmatch(line, -1) {
			out[m[1]] = true
		}
	}
	if len(out) == 0 {
		t.Fatalf("usageText entry for %q parsed zero flags — the extractor is blind", cmd)
	}
	return out
}

// TestRegisteredFlagsDocumentedInHelp: every flag a command registers must
// appear by name in that command's `-h` usage output, and every registered
// flag of create/update/show (the surfaces DF-BOARDCTL-065 names) must also
// appear in the root usageText entry. RED at the DF-BOARDCTL-065 HEAD:
// create and update registered --parent/--expected-files/--verify-steps and
// show registered --json/--skip-bad-lines while both description surfaces
// kept silence.
func TestRegisteredFlagsDocumentedInHelp(t *testing.T) {
	registered := df065RegisteredFlags(t)
	cmds := make([]string, 0, len(registered))
	for cmd := range registered {
		cmds = append(cmds, cmd)
	}
	sort.Strings(cmds)

	for _, cmd := range cmds {
		cmd := cmd
		help, err := captureStdout(func() {
			if code := run([]string{cmd, "-h"}); code != 0 {
				t.Errorf("%s -h exit code = %d, want 0", cmd, code)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(help) == 0 {
			t.Errorf("%s -h printed nothing — no usage surface at all", cmd)
			continue
		}
		for _, f := range registered[cmd] {
			needle := "--" + f
			if len(f) == 1 {
				needle = "-" + f // single-letter flags: -o, -C
			}
			if !strings.Contains(help, needle) {
				t.Errorf("%s: registered flag --%s is MISSING from its -h usage output:\n%s", cmd, f, help)
			}
		}
	}

	// The root usageText entries must carry the registered flags too — the
	// show line gains --json/--skip-bad-lines, create/update gain the three
	// BT-099 flags (and create's missing --initiative).
	for _, cmd := range []string{"create", "update", "show"} {
		entry := df065UsageTextEntryFlags(t, cmd)
		for _, f := range registered[cmd] {
			if f == "C" {
				continue // usageText entries spell it `-C dir`; rootFlagRe needs the double dash
			}
			if !entry[f] {
				t.Errorf("%s: registered flag --%s is MISSING from the root usageText entry", cmd, f)
			}
		}
	}

	// BT-099 pins (named explicitly so a usage REWORDING that drops the
	// tokens while keeping other flags fails loudly, not silently).
	for _, cmd := range []string{"create", "update"} {
		help, err := captureStdout(func() { run([]string{cmd, "-h"}) })
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"--parent", "--expected-files", "--verify-steps"} {
			if !strings.Contains(help, want) {
				t.Errorf("%s -h lost %q (BT-099 describe pin)", cmd, want)
			}
		}
	}
	showHelp, err := captureStdout(func() { run([]string{"show", "-h"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(showHelp, "--json") {
		t.Errorf("show -h lost --json (BT-099 describe pin):\n%s", showHelp)
	}
}
