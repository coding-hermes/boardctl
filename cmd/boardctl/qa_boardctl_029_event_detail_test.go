package main

// QA-BOARDCTL-029 regression: `boardctl event` must accept --detail-text and
// --evidence-run-id together in EITHER flag order and the appended event row's
// detail must carry BOTH bodies. The pre-fix binary refused the run-id-first
// order with "event takes no positional args" (--evidence-run-id was missing
// from cmdEvent's reorderArgs valueFlags list, so its value became a
// positional arg) and silently dropped the text body in the text-first order
// (the run-id payload overwrote spec.DetailText; the board-layer detail
// switch gives spec.Detail precedence).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// qa029AppendEvent initializes a scratch board in dir, appends one event with
// the given args (after "-C dir"), and returns the appended row decoded from
// events.jsonl.
func qa029AppendEvent(t *testing.T, dir string, args ...string) map[string]any {
	t.Helper()
	if code := run([]string{"-C", dir, "init", "--project", "qa029", "--namespace", "test"}); code != 0 {
		t.Fatalf("init exit = %d, want 0", code)
	}
	full := append([]string{"-C", dir}, args...)
	if code := run(full); code != 0 {
		t.Fatalf("event exit = %d, want 0 (args %v)", code, full)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".coding-hermes", "board", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) == 0 {
		t.Fatalf("events.jsonl empty after append")
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &row); err != nil {
		t.Fatalf("last events.jsonl row does not parse: %v\n%s", err, lines[len(lines)-1])
	}
	return row
}

// The documented combined form: --detail-text then --evidence-run-id. The
// appended detail must contain BOTH the text body and the run id — not just
// the run-id payload.
func TestQABoardctl029EventDetailTextThenRunIDMerged(t *testing.T) {
	dir := t.TempDir()
	const body = "qa029 body text one"
	const runID = "QA-RUN-1"
	row := qa029AppendEvent(t, dir,
		"event", "--type", "audit", "--detail-text", body, "--evidence-run-id", runID)
	detail, _ := row["detail"].(string)
	if !strings.Contains(detail, body) || !strings.Contains(detail, runID) {
		t.Fatalf("event detail lost a provided body: got %q, want both %q and %q", detail, body, runID)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(detail), &payload); err != nil {
		t.Fatalf("detail does not decode to the merged payload: %v (detail %q)", err, detail)
	}
	if payload["run_id"] != runID || payload["text"] != body {
		t.Fatalf("merged payload mismatch: got run_id %q text %q, want %q / %q", payload["run_id"], payload["text"], runID, body)
	}
}

// Reverse flag order: --evidence-run-id then --detail-text must also be
// accepted (pre-fix: positional-arg refusal) with both bodies merged.
func TestQABoardctl029EventRunIDThenDetailTextAccepted(t *testing.T) {
	dir := t.TempDir()
	const body = "qa029 body text two"
	const runID = "QA-RUN-2"
	row := qa029AppendEvent(t, dir,
		"event", "--type", "audit", "--evidence-run-id", runID, "--detail-text", body)
	detail, _ := row["detail"].(string)
	if !strings.Contains(detail, body) || !strings.Contains(detail, runID) {
		t.Fatalf("event detail lost a provided body: got %q, want both %q and %q", detail, body, runID)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(detail), &payload); err != nil {
		t.Fatalf("detail does not decode to the merged payload: %v (detail %q)", err, detail)
	}
	if payload["run_id"] != runID || payload["text"] != body {
		t.Fatalf("merged payload mismatch: got run_id %q text %q, want %q / %q", payload["run_id"], payload["text"], runID, body)
	}
}
