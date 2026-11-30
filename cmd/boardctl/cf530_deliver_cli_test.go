package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// CF-530 CLI coverage: --deliver / --deliver-mode write routing-hint keys on
// the created row; omitted flags write NO keys (no placeholders); bad modes
// are refused. Delivery hints are routing metadata only — boardctl never
// sends chat messages.

func seedDeliverBoard(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	boardDir := filepath.Join(dir, ".coding-hermes", "board")
	if err := os.MkdirAll(boardDir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"tasks.jsonl":  `{"id":"EXIST-1","title":"Existing","status":"pending","priority":"P2","guard_result":null,"ci_result":null,"depends_on":[]}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-11-30 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"test","namespace":"test","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(boardDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runBoardctl(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	// INT-CI-747: a clean checkout has NO prebuilt CLI (neither ./boardctl
	// nor ../../bin/boardctl) — CI failed with "fork/exec ../../bin/boardctl:
	// no such file or directory". Build the binary in-test into t.TempDir(),
	// mirroring bt057_freshness_test.go / bt069_lint_mode_test.go.
	bin := filepath.Join(t.TempDir(), "boardctl")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build boardctl: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func lastTaskRow(t *testing.T, dir string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".coding-hermes", "board", "tasks.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	var row map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &row); err != nil {
		t.Fatalf("last row not valid JSON: %v\n%s", err, lines[len(lines)-1])
	}
	return row
}

func TestCreateDeliverRoutingKeys(t *testing.T) {
	dir := seedDeliverBoard(t)

	// With flags: both keys land verbatim.
	if out, err := runBoardctl(t, dir, "create", "--id", "CF-T1", "--title", "With delivery",
		"--deliver", "telegram:-1003310984808:196286", "--deliver-mode", "link"); err != nil {
		t.Fatalf("create with flags failed: %v\n%s", err, out)
	}
	row := lastTaskRow(t, dir)
	if row["deliver"] != "telegram:-1003310984808:196286" {
		t.Fatalf("deliver key wrong: %v", row["deliver"])
	}
	if row["deliver_mode"] != "link" {
		t.Fatalf("deliver_mode key wrong: %v", row["deliver_mode"])
	}

	// Without flags: NEITHER key may appear (no neutral-mirrored placeholder).
	if out, err := runBoardctl(t, dir, "create", "--id", "CF-T2", "--title", "Without delivery"); err != nil {
		t.Fatalf("create without flags failed: %v\n%s", err, out)
	}
	row = lastTaskRow(t, dir)
	if _, present := row["deliver"]; present {
		t.Fatalf("deliver key must be absent when flag omitted, got %v", row["deliver"])
	}
	if _, present := row["deliver_mode"]; present {
		t.Fatalf("deliver_mode key must be absent when flag omitted, got %v", row["deliver_mode"])
	}

	// Bad mode refused, nothing written.
	if _, err := runBoardctl(t, dir, "create", "--id", "CF-T3", "--title", "Bad mode", "--deliver-mode", "carrier-pigeon"); err == nil {
		t.Fatal("bad --deliver-mode must be refused")
	}
	row = lastTaskRow(t, dir)
	if row["id"] == "CF-T3" {
		t.Fatalf("refused create must not leave a row, last row is %v", row["id"])
	}
}
