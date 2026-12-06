package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceFlagsUnknownRejected(t *testing.T) {
	for _, command := range []string{"create", "update"} {
		t.Run(command, func(t *testing.T) {
			dir := seedCLIBoard(t)
			path := filepath.Join(dir, ".coding-hermes", "board", "tasks.jsonl")
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"-C", dir, command}
			if command == "create" {
				args = append(args, "--id", "SCHED-17011", "--title", "evidence", "--reasoning", "test")
			} else {
				args = append(args, "EXIST-1")
			}
			args = append(args, "--evidence-run-idd", "12345")
			var code int
			stderr, err := captureStderr(func() { code = run(args) })
			if err != nil {
				t.Fatal(err)
			}
			if code == 0 || !strings.Contains(stderr, "evidence-run-idd") {
				t.Fatalf("unknown flag accepted: code=%d stderr=%q", code, stderr)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Fatal("unknown flag changed board")
			}
		})
	}
}
