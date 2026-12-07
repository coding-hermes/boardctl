package freshness

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// ---------- QA-BOARDCTL-013: board-only source delta is silence-worthy ----------
//
// Most of this repo's commit history touches only .coding-hermes/ (154 of the
// last 200 commits at the QA-BOARDCTL-013 base): warning on commit ancestry
// alone told operators to rebuild for board-only deltas, where `make build`
// reproduces the stamped binary byte for byte and the remedy cannot change
// anything. The tests below pin the delta rule: silence when the delta
// between the stamp and HEAD touches no path outside .coding-hermes/
// (including an empty path list), the UNCHANGED one-line warning when it
// does. No new env var, config key, or CLI flag is introduced.

// commitBoard writes a file under .coding-hermes/ and commits it: a board
// delta the gate must NOT warn about. Returns the new HEAD sha.
func commitBoard(t *testing.T, dir string) string {
	t.Helper()
	n := atomic.AddInt64(&fixtureSeq, 1)
	name := filepath.Join(".coding-hermes", "board", fmt.Sprintf("tick-%d.jsonl", n))
	sub(t, dir, name, fmt.Sprintf("{board row %d}\n", n))
	gitRun(t, dir, "add", name)
	gitRun(t, dir, "commit", "-q", "-m", fmt.Sprintf("board%d", n))
	return gitRun(t, dir, "rev-parse", "HEAD")
}

// commitEvidenceBoard writes under a second board surface
// (.coding-hermes/evidence) to prove the exclusion is the whole .coding-hermes/
// directory, not its board/ subpath alone.
func commitEvidenceBoard(t *testing.T, dir string) string {
	t.Helper()
	n := atomic.AddInt64(&fixtureSeq, 1)
	name := filepath.Join(".coding-hermes", "evidence", fmt.Sprintf("run%d.md", n))
	sub(t, dir, name, fmt.Sprintf("evidence %d\n", n))
	gitRun(t, dir, "add", name)
	gitRun(t, dir, "commit", "-q", "-m", fmt.Sprintf("evidence%d", n))
	return gitRun(t, dir, "rev-parse", "HEAD")
}

// commitOther writes a source path outside src/ (cmd/c<N>.go) so the
// mixed-range source change is not tied to one directory.
func commitOther(t *testing.T, dir string) string {
	t.Helper()
	n := atomic.AddInt64(&fixtureSeq, 1)
	name := fmt.Sprintf("cmd/c%d.go", n)
	sub(t, dir, name, fmt.Sprintf("package main // fixture change %d\n", n))
	gitRun(t, dir, "add", name)
	gitRun(t, dir, "commit", "-q", "-m", fmt.Sprintf("other%d", n))
	return gitRun(t, dir, "rev-parse", "HEAD")
}

// TestQA13BoardOnlyDeltaSilent covers fixture history (a): a commit range
// touching only .coding-hermes/ — the stamp is genuinely N commits behind
// HEAD, but every delta path lives under .coding-hermes/, so the gate emits
// NOTHING on any stream (silence is correct: `make build` here produces a
// byte-identical binary).
func TestQA13BoardOnlyDeltaSilent(t *testing.T) {
	repo := t.TempDir()
	stamp := initRepo(t, repo)
	commitBoard(t, repo)         // .coding-hermes/board/...
	commitEvidenceBoard(t, repo) // .coding-hermes/evidence/... — also excluded

	assertAncestorBehindHEAD(t, repo, stamp)
	qa13BoardOnlyDeltaSilent(t, stamp, repo)
	// Also silent from a subdirectory of the same checkout.
	qa13BoardOnlyDeltaSilent(t, stamp, filepath.Join(repo, ".coding-hermes", "board"))
}

// TestQA13EmptyDeltaSilent: an EMPTY path list is the same silence case —
// `--allow-empty` commits carry no paths at all, so no rebuild-relevant
// change exists and the gate stays silent.
func TestQA13EmptyDeltaSilent(t *testing.T) {
	repo := t.TempDir()
	stamp := initRepo(t, repo)
	commitEmpty(t, repo)
	assertAncestorBehindHEAD(t, repo, stamp)
	qa13BoardOnlyDeltaSilent(t, stamp, repo)
}

// assertAncestorBehindHEAD proves the stale-binary precondition with the
// same git probes the gate itself runs (merge-base --is-ancestor + the
// source-delta diff), so the silence can only be attributed to the delta
// rule, never to an early probe shortcut.
func assertAncestorBehindHEAD(t *testing.T, repo, stamp string) {
	t.Helper()
	git := gitBinary()
	if !isAncestor(git, repo, stamp) {
		t.Fatalf("precondition: stamp must be an ancestor of HEAD")
	}
	if headOf(git, repo) == strings.TrimSpace(stamp) {
		t.Fatalf("precondition: stamp must not be HEAD itself")
	}
	if got := runGitOut(git, repo, "diff", "--name-only", stamp+"..HEAD", "--", ".", ":(exclude).coding-hermes"); got != "" {
		t.Fatalf("precondition: delta must expose no non-.coding-hermes path, got %q", got)
	}
}

// qa13BoardOnlyDeltaSilent asserts silence: Check emits NOTHING on stderr
// and the gate keeps its silent contract (never writes to stdout, never
// changes the exit code).
func qa13BoardOnlyDeltaSilent(t *testing.T, stamp, cwd string) {
	t.Helper()
	var stderr bytes.Buffer
	Check(stamp, cwd, &stderr)
	if stderr.Len() != 0 {
		t.Fatalf("board-only delta must be silent, got stderr %q", stderr.String())
	}
}

// TestQA13SourceDeltaWarnsOneLine covers fixture history (b): a range
// touching a source path — exactly ONE line on stderr, nothing on stdout,
// no exit-code change, same warning shape as before the change.
func TestQA13SourceDeltaWarnsOneLine(t *testing.T) {
	repo := t.TempDir()
	stamp := initRepo(t, repo)
	head := commitMore(t, repo) // src/c<N>.go — a real source path

	var stderr bytes.Buffer
	Check(stamp, repo, &stderr)
	assertOneWarningLine(t, stderr.String())
	assertWarningShape(t, stderr.String(), stamp, head, 1)
}

// TestQA13MixedDeltaWarnsOneLine covers fixture history (c): a mixed range —
// board commits AND a source commit. A board-only commit inside the range
// must NOT suppress the warning the source commit owes the operator; the
// count still reports every commit HEAD is ahead (git rev-list).
func TestQA13MixedDeltaWarnsOneLine(t *testing.T) {
	repo := t.TempDir()
	stamp := initRepo(t, repo)
	commitBoard(t, repo)         // board-only: silent on its own
	head := commitOther(t, repo) // source path: the warning survives

	var stderr bytes.Buffer
	Check(stamp, repo, &stderr)
	assertOneWarningLine(t, stderr.String())
	assertWarningShape(t, stderr.String(), stamp, head, 2)
}

// assertOneWarningLine pins the emission shape: exactly ONE line on stderr,
// carrying the boardctl warning prefix.
func assertOneWarningLine(t *testing.T, got string) {
	t.Helper()
	if got == "" {
		t.Fatal("source delta must warn on stderr, got silence")
	}
	if lines := strings.Count(got, "\n"); lines != 1 {
		t.Fatalf("want exactly one warning line, got %d: %q", lines, got)
	}
	if !strings.HasPrefix(got, "boardctl: warning: ") {
		t.Fatalf("warning must keep the boardctl warning prefix, got %q", got)
	}
}

// assertWarningShape pins the message content: stamp, count, HEAD, remedy,
// and the silence hint — the shape AC2 says must be unchanged. count is how
// many commits HEAD is ahead of the stamp (git rev-list semantics).
func assertWarningShape(t *testing.T, got, stamp, head string, count int) {
	t.Helper()
	unit := "commits"
	if count == 1 {
		unit = "commit"
	}
	for _, want := range []string{
		"built from commit " + stamp[:shortLen],
		fmt.Sprintf("%d %s behind HEAD", count, unit),
		"HEAD (" + head[:shortLen] + ")",
		"stage the released asset + SHA256SUMS into dist/ and run make install",
		"make build refreshes only the repo copy",
		SkipEnv + "=1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("warning %q missing %q", got, want)
		}
	}
}

// TestQA13SkipEnvBeforeAnyGitProbe: BOARDCTL_SKIP_FRESHNESS=1 is honored
// BEFORE any git subprocess runs. A fake `git` sits first on PATH and
// records every invocation to a marker file; with the skip var set the
// marker must stay absent AND the gate must stay silent.
func TestQA13SkipEnvBeforeAnyGitProbe(t *testing.T) {
	repo := t.TempDir()
	stamp := initRepo(t, repo)
	commitMore(t, repo) // genuinely stale — but the probes are skipped anyway
	silenceSwitch(t, "1")

	fakeBin := t.TempDir()
	marker := filepath.Join(fakeBin, "invocations.log")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\nexit 0\n", marker)
	if err := os.WriteFile(filepath.Join(fakeBin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+"/nonexistent")

	var stderr bytes.Buffer
	Check(stamp, repo, &stderr)
	if stderr.Len() != 0 {
		t.Fatalf("skip var must silence the gate before probing, got stderr %q", stderr.String())
	}
	if data, err := os.ReadFile(marker); err == nil {
		t.Fatalf("no git subprocess may run with the skip var set, git was invoked with: %q", data)
	} else if !os.IsNotExist(err) {
		t.Fatalf("marker read failed: %v", err)
	}
}
