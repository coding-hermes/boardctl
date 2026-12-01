//go:build unix

package main

import (
	"bufio"
	"bytes"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestServeOrphanTempRootSweptAfterKill is the QA-BOARDCTL-020 regression:
// a real serve process is SIGKILLed right after a completed upload, so its
// upload temp root survives it (the graceful path never ran). A FRESH serve
// started on the same temp dir must, at startup, remove the killed
// process's orphaned root while keeping a pid-stamped root owned by a live
// process. Red before the fix: every killed serve leaked ALL of its upload
// roots forever (29,703 trees and counting when this row was implemented).
func TestServeOrphanTempRootSweptAfterKill(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the real binary and SIGKILLs a real serve process; skipped under -short")
	}

	// Build the real stamped binary (same pattern as the DF-BOARDCTL-29 e2e).
	bin := filepath.Join(t.TempDir(), "boardctl")
	build := exec.Command("go", "build", "-o", bin, "./cmd/boardctl")
	build.Dir = repoRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	// Shared temp dir: BOTH serve children get TMPDIR pointed here, so
	// their upload roots and the startup sweep all land in this isolated
	// directory (never in the host's shared system temp dir).
	tempDir := t.TempDir()
	childEnv := append(os.Environ(), "TMPDIR="+tempDir)

	zipRoot := t.TempDir()
	dirA := seedServeBoard(t, filepath.Join(zipRoot, "proj"), "A")
	zipBytes := zipFromPaths(t, zipRoot,
		filepath.Join(dirA, "tasks.jsonl"), filepath.Join(dirA, "events.jsonl"))

	freePort := func() string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		_ = ln.Close() // probe socket closed before the child binds it; a lost race is retried below
		return addr
	}

	// waitForListenOrExit samples lines until the banner or an early exit;
	// the skipped pre-listen lines are returned (a retrying attempt's sweep
	// notice would land here).
	waitForListenOrExit := func(lines <-chan string, deadline time.Duration) (up bool, skipped []string) {
		timer := time.NewTimer(deadline)
		defer timer.Stop()
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					return false, skipped // exited before its banner
				}
				if strings.Contains(line, "listening on http://") {
					return true, skipped
				}
				skipped = append(skipped, line)
			case <-timer.C:
				t.Fatal("serve never reached the listening banner in time")
			}
		}
	}

	// startServe spawns a real boardctl serve and returns it once up, with
	// (pre-listen stdout lines, stderr buffer, bound addr) alongside. The
	// probe port is closed before the serve binds, so under load another
	// process can take it in that window: a serve that exits before its
	// banner is re-spawned on a fresh port (3 attempts).
	startServe := func() (*exec.Cmd, <-chan string, *bytes.Buffer, []string, string) {
		for attempt := 1; ; attempt++ {
			addr := freePort()
			cmd := exec.Command(bin, "serve", "--addr", addr)
			cmd.Env = childEnv
			stderrBuf := &bytes.Buffer{}
			cmd.Stderr = stderrBuf
			stdoutPipe, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			lines := make(chan string, 128)
			go func() {
				defer close(lines)
				sc := bufio.NewScanner(stdoutPipe)
				for sc.Scan() {
					lines <- sc.Text()
				}
			}()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			up, pre := waitForListenOrExit(lines, 60*time.Second)
			if up {
				running := cmd
				t.Cleanup(func() {
					if running.ProcessState == nil { // not waited yet: kill for safety
						_ = syscall.Kill(running.Process.Pid, syscall.SIGKILL)
						_, _ = running.Process.Wait()
					}
				})
				return cmd, lines, stderrBuf, pre, addr
			}
			_, _ = cmd.Process.Wait() // reap the early-exit attempt
			if attempt == 3 {
				t.Fatalf("serve never came up in 3 attempts (last stderr: %q)", stderrBuf.String())
			}
		}
	}
	// drainLines collects everything a serve printed so far.
	drainLines := func(lines <-chan string) []string {
		var out []string
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					return out
				}
				out = append(out, line)
			default:
				return out
			}
		}
	}
	listServeRoots := func() []string {
		entries, err := os.ReadDir(tempDir)
		if err != nil {
			t.Fatal(err)
		}
		var roots []string
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), serveTempPrefix) {
				roots = append(roots, e.Name())
			}
		}
		return roots
	}

	// 1. Run a serve, complete one upload, then SIGKILL the process.
	serve1, _, _, _, addr1 := startServe()
	if code, body := postZip(t, "http://"+addr1+"/", zipBytes); code != http.StatusOK {
		t.Fatalf("upload to the live serve: status %d, want 200 (body: %q)", code, body)
	}

	var orphanRoot string
	for _, name := range listServeRoots() {
		if pid, ok := serveUploadTempOwner(name); ok && pid == serve1.Process.Pid {
			if orphanRoot != "" {
				t.Fatalf("two pid-stamped roots after one upload: %s and %s", orphanRoot, name)
			}
			orphanRoot = name
		}
	}
	if orphanRoot == "" {
		t.Fatalf("no upload root carries the serving process's pid stamp after the upload (roots: %v) — the pid stamp is missing",
			listServeRoots())
	}

	if err := syscall.Kill(serve1.Process.Pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	// Reap the zombie BEFORE the fresh serve starts: a zombie still answers
	// the alive probe (kill(pid,0) succeeds on a zombie), so the sweep must
	// see the post-crash reality where the pid is gone.
	_, _ = serve1.Process.Wait()
	if _, err := os.Stat(filepath.Join(tempDir, orphanRoot)); err != nil {
		t.Fatalf("premise broken: the killed serve's root %q already vanished before the fresh serve ran: %v", orphanRoot, err)
	}

	// 2. Another live process's pid-stamped root must SURVIVE the sweep.
	// This test process is demonstrably alive, so stamp its pid.
	liveRoot := filepath.Join(tempDir,
		serveTempPrefix+strconv.Itoa(os.Getpid())+"-livesweeps-keep")
	if err := os.MkdirAll(liveRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	// 3. Fresh serve on the same temp dir: its startup sweep must remove
	// the killed process's root and keep the live one. The sweep runs
	// synchronously BEFORE the listening banner, so the moment the banner
	// prints the filesystem state is final.
	serve2, lines2, stderr2, pre2, addr2 := startServe()
	names := listServeRoots()
	if len(names) != 1 || names[0] != filepath.Base(liveRoot) {
		t.Fatalf("after the fresh serve's startup sweep, remaining roots = %v; want exactly %q (orphan %q must be gone, live root kept)",
			names, filepath.Base(liveRoot), orphanRoot)
	}
	var sweptNotice bool
	for _, line := range append(pre2, drainLines(lines2)...) {
		if strings.Contains(line, "swept 1 orphaned upload temp dir(s) left by dead serve processes") {
			sweptNotice = true
		}
	}
	if !sweptNotice {
		t.Fatalf("fresh serve (%s) printed no sweep notice for the orphaned root; stderr: %q", addr2, stderr2.String())
	}

	// 4. Stop the fresh serve gracefully (the unchanged 7.2.8 path).
	_ = serve2.Process.Signal(syscall.SIGTERM)
	_ = serve2.Wait()
}

// postZip POSTs a zip part to url and returns (status, body).
func postZip(t *testing.T, url string, zipBytes []byte) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("zip", "zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(zipBytes); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(url, mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body := new(bytes.Buffer)
	_, _ = body.ReadFrom(resp.Body)
	return resp.StatusCode, body.String()
}
