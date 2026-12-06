package main

// BT-111 CLI: the explicit dual-key remedy on `update --normalize`.
//
// A row carrying BOTH a legacy alias key (e.g. "acceptance") and its
// canonical key ("acceptance_criteria") used to dead-end `update <id>
// --normalize` (rc=1, "decide which value survives by hand") with NO tool
// path to resolution. The contract pinned here:
//
//   - WITHOUT --drop-conflicting-alias nothing changes: rc=1, refusal names
//     the dual-key remedy, tasks.jsonl byte-identical;
//   - the flag ALONE (no --normalize) is a usage error, and it never
//     bypasses the change-flag gate (--title/--priority/--evidence-run-id/
//     --worktree next to --normalize are still refused);
//   - WITH the flag the row resolves: legacy key dropped, canonical key's
//     value and position preserved, and validate stops reporting the row;
//   - the flag is documented in the update help closure and the root
//     usageText update entry (flag-for-flag parity gate).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// seedBT111CLIBoard is seedCLIBoard whose row carries the dual-key clash:
// acceptance (legacy alias) beside acceptance_criteria (canonical) with
// DIFFERENT values.
func seedBT111CLIBoard(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	boardDir := filepath.Join(dir, ".coding-hermes", "board")
	if err := os.MkdirAll(boardDir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"tasks.jsonl":  `{"id":"BT-81","title":"Dual-key row","status":"pending","priority":"P2","acceptance":"legacy prose","acceptance_criteria":"real criteria","guard_result":null,"ci_result":null,"depends_on":[]}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"demo","namespace":"demo","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(boardDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// BT-111 CLI tests reuse the package-level captureStderr helper
// (import_test.go) for refusal messages.

// AC(1): without the flag, the refusal is rc=1, names the remedy, and the
// row is byte-unchanged.
func TestBT111NormalizeDualKeyRefusesWithoutFlag(t *testing.T) {
	dir := seedBT111CLIBoard(t)
	tasksPath := filepath.Join(dir, ".coding-hermes", "board", "tasks.jsonl")
	before, err := os.ReadFile(tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	var errOut string
	code := 0
	errOut, err = captureStderr(func() {
		code = run([]string{"-C", dir, "update", "BT-81", "--normalize"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if code != 1 {
		t.Fatalf("plain normalize on a dual-key row exit = %d, want 1", code)
	}
	if !strings.Contains(errOut, `key "acceptance_criteria" already present — refusing to rename "acceptance" over it (decide which value survives by hand)`) {
		t.Fatalf("refusal core not byte-identical to the pre-BT-111 message: %s", errOut)
	}
	if !strings.Contains(errOut, "boardctl update BT-81 --normalize --drop-conflicting-alias") {
		t.Fatalf("refusal must name the exact remedy command: %s", errOut)
	}
	after, err := os.ReadFile(tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("refused normalize mutated tasks.jsonl")
	}
}

// The flag alone (no --normalize) is a usage error — it is a policy on
// normalize, not a change of its own.
func TestBT111DropFlagRequiresNormalize(t *testing.T) {
	dir := seedBT111CLIBoard(t)
	tasksPath := filepath.Join(dir, ".coding-hermes", "board", "tasks.jsonl")
	before, err := os.ReadFile(tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	var errOut string
	code := 0
	errOut, err = captureStderr(func() {
		code = run([]string{"-C", dir, "update", "BT-81", "--drop-conflicting-alias"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if code != 1 {
		t.Fatalf("update --drop-conflicting-alias alone exit = %d, want 1", code)
	}
	if !strings.Contains(errOut, "--drop-conflicting-alias requires --normalize") {
		t.Fatalf("refusal must name the requirement: %s", errOut)
	}
	after, err := os.ReadFile(tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("refused flag mutated tasks.jsonl")
	}
}

// The flag never bypasses the change-flag gate: with --normalize present,
// every change flag is still refused (same contract as
// TestCmdNormalizeRefusesTitle), and without --normalize the
// requires-normalize gate fires first.
func TestBT111DropFlagRefusesChangeFlags(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string // the refusal that must fire
	}{
		{[]string{"--normalize", "--drop-conflicting-alias", "--title", "x"}, "--normalize cannot be combined with --title"},
		{[]string{"--normalize", "--drop-conflicting-alias", "--priority", "P1"}, "--normalize cannot be combined with --priority"},
		{[]string{"--normalize", "--drop-conflicting-alias", "--evidence-run-id", "R"}, "--normalize cannot be combined with --evidence-run-id"},
		{[]string{"--normalize", "--drop-conflicting-alias", "--worktree", "/tmp/wt"}, "--normalize cannot be combined with --worktree"},
		{[]string{"--drop-conflicting-alias", "--title", "x"}, "--drop-conflicting-alias requires --normalize"},
	} {
		dir := seedBT111CLIBoard(t)
		tasksPath := filepath.Join(dir, ".coding-hermes", "board", "tasks.jsonl")
		before, err := os.ReadFile(tasksPath)
		if err != nil {
			t.Fatal(err)
		}
		args := append([]string{"-C", dir, "update", "BT-81"}, tc.args...)
		var errOut string
		code := 0
		errOut, err = captureStderr(func() {
			code = run(args)
		})
		if err != nil {
			t.Fatal(err)
		}
		if code != 1 {
			t.Fatalf("args %v exit = %d, want 1", tc.args, code)
		}
		if !strings.Contains(errOut, tc.want) {
			t.Fatalf("args %v: refusal must name %q, got: %s", tc.args, tc.want, errOut)
		}
		after, err := os.ReadFile(tasksPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(before) != string(after) {
			t.Fatalf("args %v: refused combination mutated tasks.jsonl", tc.args)
		}
	}
}

// AC(2): with the flag the same command succeeds — legacy key removed,
// canonical key/value/position preserved, validate no longer reports the row.
func TestBT111DropFlagResolvesDualKeyRow(t *testing.T) {
	dir := seedBT111CLIBoard(t)
	tasksPath := filepath.Join(dir, ".coding-hermes", "board", "tasks.jsonl")
	var out string
	var err error
	out, err = captureStdout(func() {
		if code := run([]string{"-C", dir, "update", "BT-81", "--normalize", "--drop-conflicting-alias"}); code != 0 {
			t.Fatalf("update --normalize --drop-conflicting-alias exit = %d, want 0", code)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `key-drop "acceptance" -> "acceptance_criteria"`) {
		t.Fatalf("stdout must report the drop honestly: %s", out)
	}
	after, err := os.ReadFile(tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(after)
	if strings.Contains(got, `"acceptance"`) || strings.Contains(got, "legacy prose") {
		t.Fatalf("legacy alias key/value must be gone: %s", got)
	}
	if !strings.Contains(got, `"acceptance_criteria":"real criteria"`) {
		t.Fatalf("canonical value not preserved: %s", got)
	}
	if strings.Index(got, `"acceptance_criteria"`) > strings.Index(got, `"guard_result"`) {
		t.Fatalf("canonical key must keep its position (before guard_result): %s", got)
	}
	// validate no longer reports the row: no "outside the declared canon"
	// warning names BT-81
	out, err = captureStdout(func() {
		if code := run([]string{"-C", dir, "validate"}); code != 0 {
			t.Fatalf("validate exit = %d, want 0", code)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "BT-81") && strings.Contains(line, "outside the declared canon") {
			t.Fatalf("validate still reports the row after the drop: %s", line)
		}
	}
	// idempotent second run: already canonical, rc 0
	out, err = captureStdout(func() {
		if code := run([]string{"-C", dir, "update", "BT-81", "--normalize", "--drop-conflicting-alias"}); code != 0 {
			t.Fatalf("second normalize exit = %d, want 0", code)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "already canonical") {
		t.Fatalf("second run must be a reported no-op: %s", out)
	}
}

// The remedy is documented in BOTH help surfaces (the flag-for-flag parity
// gate covers exact sets; this pins the human-readable doc exists).
func TestBT111DropFlagDocumentedInHelp(t *testing.T) {
	got, err := captureStdout(func() {
		if code := run([]string{"update", "-h"}); code != 0 {
			t.Fatalf("update -h exit code = %d, want 0", code)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "--drop-conflicting-alias") {
		t.Fatalf("update -h must document --drop-conflicting-alias:\n%s", got)
	}
	if !strings.Contains(got, "requires --normalize") {
		t.Fatalf("update -h must state the flag requires --normalize:\n%s", got)
	}
}
