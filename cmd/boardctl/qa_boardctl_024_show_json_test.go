package main

// QA-BOARDCTL-024 regression: `show <id> --json` must emit the task row as one
// JSON OBJECT (top-level "id"), not an empty comment-thread array, for a row
// that exists. A missing id must keep the definite not-found contract and exit
// 1. Both arms drive the built CLI as a subprocess.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func qa024BuildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "boardctl")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build boardctl: %v\n%s", err, out)
	}
	return bin
}

func qa024RunCLI(t *testing.T, bin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	if err == nil {
		return out.String(), errOut.String(), 0
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("run boardctl %v: %v (stderr: %s)", args, err, errOut.String())
	}
	return out.String(), errOut.String(), exitErr.ExitCode()
}

func TestQABoardctl024ShowJSONFoundAndMissing(t *testing.T) {
	bin := qa024BuildCLI(t)
	dir := seedCLIBoard(t)

	// The help surface must name the pinned shape, not just the flag.
	helpOut, helpErr, helpCode := qa024RunCLI(t, bin, "show", "-h")
	if helpCode != 0 {
		t.Fatalf("show -h exit = %d, want 0 (stderr: %q)", helpCode, helpErr)
	}
	if !strings.Contains(helpOut, "--json shape (alone): one JSON object") ||
		!strings.Contains(helpOut, `top-level "id"`) ||
		!strings.Contains(helpOut, "--events --json shape: the comment thread as one JSON array") {
		t.Fatalf("show -h does not document BOTH --json shapes (row object + thread array):\n%s", helpOut)
	}

	// Found arm: exactly one row object whose .id is the requested id.
	stdout, stderr, code := qa024RunCLI(t, bin, "-C", dir, "show", "EXIST-1", "--json")
	if code != 0 {
		t.Fatalf("show EXIST-1 --json exit = %d, want 0 (stderr: %q)", code, stderr)
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(stdout), &row); err != nil {
		t.Fatalf("show --json is not one JSON object: %v\nstdout: %s", err, stdout)
	}
	if got, _ := row["id"].(string); got != "EXIST-1" {
		t.Fatalf("show --json .id = %q, want EXIST-1\nstdout: %s", got, stdout)
	}
	if got, _ := row["title"].(string); got != "Existing" {
		t.Fatalf("show --json .title = %q, want Existing\nstdout: %s", got, stdout)
	}

	// Missing arm: exit 1 with the definite not-found stderr message.
	stdout, stderr, code = qa024RunCLI(t, bin, "-C", dir, "show", "GHOST-1", "--json")
	if code != 1 {
		t.Fatalf("show GHOST-1 --json exit = %d, want 1 (stdout: %q, stderr: %q)", code, stdout, stderr)
	}
	if !strings.Contains(stderr, `task "GHOST-1" not found`) {
		t.Fatalf("missing-id stderr = %q, want it to contain %q", stderr, `task "GHOST-1" not found`)
	}
	if strings.TrimSpace(stdout) != "" {
		t.Fatalf("missing-id stdout = %q, want empty JSON payload", stdout)
	}
}

// TestQABoardctl024ShowEventsJSONEmptyThread: `show <id> --events --json` on a
// row with NO comments emits the empty thread array `[]` and exits 0 (the
// BT-099 thread contract under --events). A missing id still exits 1 with the
// not-found stderr message before any payload.
func TestQABoardctl024ShowEventsJSONEmptyThread(t *testing.T) {
	bin := qa024BuildCLI(t)
	dir := seedCLIBoard(t) // EXIST-1 has no comment events

	stdout, stderr, code := qa024RunCLI(t, bin, "-C", dir, "show", "EXIST-1", "--events", "--json")
	if code != 0 {
		t.Fatalf("show EXIST-1 --events --json exit = %d, want 0 (stderr: %q)", code, stderr)
	}
	var thread []map[string]any
	if err := json.Unmarshal([]byte(stdout), &thread); err != nil {
		t.Fatalf("show --events --json is not one JSON array: %v\nstdout: %s", err, stdout)
	}
	if len(thread) != 0 {
		t.Fatalf("comment-free row thread = %+v, want []", thread)
	}

	stdout, stderr, code = qa024RunCLI(t, bin, "-C", dir, "show", "GHOST-1", "--events", "--json")
	if code != 1 {
		t.Fatalf("missing id with --events --json exit = %d, want 1 (stdout: %q, stderr: %q)", code, stdout, stderr)
	}
	if !strings.Contains(stderr, `task "GHOST-1" not found`) {
		t.Fatalf("missing-id stderr = %q, want it to contain %q", stderr, `task "GHOST-1" not found`)
	}
	if strings.TrimSpace(stdout) != "" {
		t.Fatalf("missing-id stdout = %q, want empty JSON payload", stdout)
	}
}
