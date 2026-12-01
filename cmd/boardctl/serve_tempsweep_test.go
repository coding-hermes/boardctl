package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestServeUploadTempOwnerParsesPid pins the QA-BOARDCTL-020 name grammar:
// boardctl-serve-<pid>-<random> parses to its pid; a pid-less Legacy name
// (pre-stamp format) and foreign names report ok=false (always orphan).
func TestServeUploadTempOwnerParsesPid(t *testing.T) {
	for _, tc := range []struct {
		name string
		pid  int
		ok   bool
	}{
		{"boardctl-serve-4242-a1b2c3d4", 4242, true},
		{"boardctl-serve-7-0", 7, true},
		{serveTempPrefix + "1" + "-x", 1, true},
		// Legacy pre-stamp roots: no pid segment, no dash at all.
		{"boardctl-serve-abcdefg", 0, false},
		// A foreign suffix starting with a dash is not a pid.
		{"boardctl-serve--abcdefg", 0, false},
		// Not our prefix at all.
		{"multipart-123", 0, false},
		{"", 0, false},
	} {
		pid, ok := serveUploadTempOwner(tc.name)
		if ok != tc.ok || (ok && pid != tc.pid) {
			t.Errorf("serveUploadTempOwner(%q) = (%d,%v), want (%d,%v)", tc.name, pid, ok, tc.pid, tc.ok)
		}
	}
}

// TestServeTempSweepKeepsLiveRemovesDead: the startup sweep removes
// pid-stamped roots of DEAD processes, keeps pid-stamped roots of LIVE
// processes, and treats legacy pid-less roots as orphans; unrelated files
// and directories (same prefix, wrong shape) are never touched.
func TestServeTempSweepKeepsLiveRemovesDead(t *testing.T) {
	tempDir := t.TempDir()
	mk := func(name string) string {
		p := filepath.Join(tempDir, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	deadRoot := mk("boardctl-serve-999999-deadpid")
	liveRoot := mk("boardctl-serve-" + strconv.Itoa(os.Getpid()) + "-liveown")

	alive := func(pid int) bool { return pid == os.Getpid() }
	removed := sweepOrphanUploadTempsIn(tempDir, alive)
	if removed != 1 {
		t.Fatalf("sweep removed %d trees, want 1", removed)
	}
	if _, err := os.Stat(deadRoot); !os.IsNotExist(err) {
		t.Fatal("orphaned root of a dead pid was NOT removed")
	}
	if _, err := os.Stat(liveRoot); err != nil {
		t.Fatalf("root of a live process was removed: %v", err)
	}

	// Legacy pid-less roots are unattributable orphans (see
	// serve_tempsweep.go): swept.
	legacy := mk("boardctl-serve-legacy1")
	if removed := sweepOrphanUploadTempsIn(tempDir, alive); removed != 1 {
		t.Fatalf("legacy sweep removed %d trees, want 1", removed)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("legacy pid-less root was NOT removed")
	}

	// Non-directory entries and non-matching names are skipped untouched.
	notADir := filepath.Join(tempDir, "boardctl-serve-4242-a1b2c3d4")
	if err := os.WriteFile(notADir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	foreign := mk("multipart-4242")
	if removed := sweepOrphanUploadTempsIn(tempDir, func(int) bool { return false }); removed != 1 {
		t.Fatalf("foreign sweep removed %d trees, want 1", removed)
	}
	if _, err := os.Stat(notADir); err != nil {
		t.Fatalf("non-directory entry with our prefix was touched: %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("foreign dir was touched: %v", err)
	}
}

// TestMakeUploadTempRootPidStamped: the single upload-root creation site
// names every root with the owning pid (the stamp the sweep reads).
func TestMakeUploadTempRootPidStamped(t *testing.T) {
	// Isolate from the system temp dir: TMPDIR is the unix knob; on windows
	// this test keeps going through the real temp dir (harmless, the prefix
	// assertion below still holds for the root we just created and remove).
	t.Setenv("TMPDIR", t.TempDir())
	root, err := makeUploadTempRoot()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	pid, ok := serveUploadTempOwner(filepath.Base(root))
	if !ok || pid != os.Getpid() {
		t.Fatalf("root %q does not carry this process's pid stamp (parsed pid=%d ok=%v)", filepath.Base(root), pid, ok)
	}
}

// deadPidForSweep returns a pid that the sweep's OWN liveness probe reports as
// dead, so a fixture built from it is an orphan by the production rule rather
// than by luck (a hardcoded pid can be a live process on a busy host).
func deadPidForSweep(t *testing.T) int {
	t.Helper()
	for pid := 999983; pid > 900000; pid -= 13 {
		if !processAlive(pid) {
			return pid
		}
	}
	t.Fatal("no pid in the search window reports dead; cannot build a dead-pid orphan fixture")
	return 0
}

// TestInProcessServeConstructionSweepsDeadPidRoot is the BT-106 regression:
// an IN-PROCESS upload cell (newServeServer + handleUpload over httptest, no
// cmdServe anywhere) must sweep the dead-pid orphan exactly the way a CLI
// serve start does, and must leave a live pid's root alone. Red before the
// fix: the sweep was wired only at cmdServe, so every crashed `go test`
// upload cell / QA battery cell leaked its boardctl-serve-* roots forever
// (measured 2026-12-01: 31,824 -> 36,089 roots in ~6h05m, every sampled
// pid-stamped root owned by a dead process).
func TestInProcessServeConstructionSweepsDeadPidRoot(t *testing.T) {
	tempDir := t.TempDir()
	// Isolate the sweep: os.TempDir() is where makeUploadTempRoot creates
	// roots and where the sweep looks, so pointing TMPDIR at this test's
	// own dir keeps the assertion off the host's shared temp dir.
	t.Setenv("TMPDIR", tempDir)
	if got := os.TempDir(); got != tempDir {
		t.Skipf("os.TempDir() = %q on this platform (it does not read TMPDIR); the sweep covers os.TempDir() by construction", got)
	}
	mk := func(name string) string {
		p := filepath.Join(tempDir, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	deadRoot := mk(serveTempPrefix + strconv.Itoa(deadPidForSweep(t)) + "-deadcell")
	liveRoot := mk(serveTempPrefix + strconv.Itoa(os.Getpid()) + "-livecell")

	// This test measures the CONSTRUCTION trigger, and sibling tests in the
	// package construct servers first (consuming the once-per-process gate),
	// so re-arm it.
	resetUploadTempSweepOnce()

	// The in-process cell's shape: construct the server (no cmdServe).
	srv := newServeServer(nil)
	if _, err := os.Stat(deadRoot); !os.IsNotExist(err) {
		t.Fatalf("dead-pid orphan %q survived in-process server construction — the sweep still only covers cmdServe", filepath.Base(deadRoot))
	}
	if _, err := os.Stat(liveRoot); err != nil {
		t.Fatalf("root owned by this live process was reaped: %v", err)
	}

	// And the upload path itself still works past the sweep (the sweep is
	// not a gate on serving), with the served state unchanged after it.
	dirA := seedServeBoard(t, filepath.Join(t.TempDir(), "ok"), "A")
	rec := postFolderUpload(t, srv.routes(), df6FolderParts(t, "board", dirA))
	if rec.Code != 200 {
		t.Fatalf("upload after the construction sweep: status = %d, body: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(deadRoot); !os.IsNotExist(err) {
		t.Fatal("dead-pid orphan reappeared during the upload cell")
	}
	if _, err := os.Stat(liveRoot); err != nil {
		t.Fatalf("live root vanished during the upload cell: %v", err)
	}
}
