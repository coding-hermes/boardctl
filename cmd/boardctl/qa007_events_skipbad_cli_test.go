package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QA-BOARDCTL-007: the CLI-level contract for validate --skip-bad-lines on a
// torn events.jsonl — the per-line SKIPPED finding in the stdout report, the
// SKIPPED-LINES evidence block on stderr, RESULT: FAIL, exit 1 — while the
// plain fail-closed invocation (no flag) stays byte-equivalent to before.

func qa007SeedBoard(t *testing.T) (dir, boardDir string) {
	t.Helper()
	dir = t.TempDir()
	if err := cmdInit(dir, []string{"--project", "qa007"}); err != nil {
		t.Fatalf("init: %v", err)
	}
	boardDir = filepath.Join(dir, ".coding-hermes", "board")
	return dir, boardDir
}

func qa007TearEventsCLI(t *testing.T, boardDir string, line2 string) {
	t.Helper()
	events := `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n" +
		line2 + "\n"
	if err := os.WriteFile(filepath.Join(boardDir, "events.jsonl"), []byte(events), 0o644); err != nil {
		t.Fatal(err)
	}
	// tear: truncate the last 40 bytes (mid-line, no trailing newline)
	path := filepath.Join(boardDir, "events.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data[:len(data)-40], 0o644); err != nil {
		t.Fatal(err)
	}
}

// AC 1: `validate -C torn --skip-bad-lines` FAILs (exit 1, RESULT: FAIL) with
// the per-line SKIPPED error finding naming events.jsonl + the 1-based line,
// and the SKIPPED-LINES block on stderr naming the file and line; the
// salvageable event row is still counted (degraded with evidence).
func TestQA007CLITolerantValidateTornEventsFailsWithEvidence(t *testing.T) {
	dir, boardDir := qa007SeedBoard(t)
	qa007TearEventsCLI(t, boardDir,
		`{"id":2,"timestamp":"2026-09-04 00:00:01","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":2}`)
	var out, errOut string
	var code int
	var err error
	out, err = captureStdout(func() {
		serr, cerr := captureStderr(func() {
			code = run([]string{"-C", dir, "validate", "--skip-bad-lines"})
		})
		if cerr != nil {
			t.Fatal(cerr)
		}
		errOut = serr
	})
	if err != nil {
		t.Fatal(err)
	}
	if code != 1 {
		t.Fatalf("validate --skip-bad-lines on torn events exit = %d, want 1 (degraded must not read as success)", code)
	}
	boardDirCanon, _ := filepath.EvalSymlinks(boardDir)
	for _, want := range []string{
		"RESULT: FAIL",
		"events.jsonl line 2: SKIPPED unparseable event",
		"unexpected EOF",
		string(filepath.Separator) + filepath.Base(boardDirCanon),
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout report missing %q:\n%s", want, out)
		}
	}
	for _, want := range []string{
		"SKIPPED-LINES: 1",
		filepath.Join(boardDirCanon, "events.jsonl"),
		"events.jsonl line 2: unexpected EOF",
	} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("stderr missing %q:\n%s", want, errOut)
		}
	}
	if !strings.Contains(out, "events") {
		t.Fatalf("stdout report must carry the row counts:\n%s\n(errOut was:\n%s)", out, errOut)
	}
}

// AC 2: plain `validate -C torn` (NO flag) fails closed exactly as before:
// the aggregate error naming file + line, no SKIPPED finding, no
// SKIPPED-LINES block, exit 1.
func TestQA007CLIFailClosedValidateTornEvents(t *testing.T) {
	dir, boardDir := qa007SeedBoard(t)
	qa007TearEventsCLI(t, boardDir,
		`{"id":2,"timestamp":"2026-09-04 00:00:01","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":2}`)
	var out, errOut string
	var code int
	var err error
	out, err = captureStdout(func() {
		serr, cerr := captureStderr(func() {
			code = run([]string{"-C", dir, "validate"})
		})
		if cerr != nil {
			t.Fatal(cerr)
		}
		errOut = serr
	})
	if err != nil {
		t.Fatal(err)
	}
	if code != 1 {
		t.Fatalf("plain validate on torn events exit = %d, want 1", code)
	}
	if !strings.Contains(out, "events.jsonl: line 2: unexpected EOF") {
		t.Fatalf("stdout report missing the fail-closed aggregate error:\n%s", out)
	}
	if !strings.Contains(out, "RESULT: FAIL") {
		t.Fatalf("stdout report missing RESULT: FAIL:\n%s", out)
	}
	if strings.Contains(out, "SKIPPED unparseable") || strings.Contains(errOut, "SKIPPED-LINES") {
		t.Fatalf("fail-closed validate must not emit SKIPPED evidence:\nstdout:\n%s\nstderr:\n%s", out, errOut)
	}
}
