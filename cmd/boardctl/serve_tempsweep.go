package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// QA-BOARDCTL-020 — upload temp-root lifecycle on ungraceful termination.
//
// Every upload's extraction tree is created under the system temp dir with
// the PID-STAMPED pattern below (makeUploadTempRoot). During the process's
// life the roots behave exactly as before (7.2.8: kept for the server's
// lifetime, all removed by removeAllTemps on the graceful SIGINT/SIGTERM
// path, which stays unchanged). The leak this file answers: an ungraceful
// death (SIGKILL, crash, power loss) skips every cleanup path, so each hard
// killed serve leaked ALL of its roots forever (measured 2026-11-29: 23,673
// leaked boardctl-serve-* trees / 1.6 GB accumulated on one host, growing
// 30-90/day from the QA lanes that run serve daily).
//
// The chosen shape, of the two the board row offered:
//   - PID stamping at creation + a STARTUP ORPHAN SWEEP that runs once per
//     serve start (cmdServe) and removes every root whose owning pid is no
//     longer alive.
//   - (REJECTED) a janitor that deletes roots older than a documented age
//     threshold: an age cutoff cannot tell a dead process's root from a
//     long-running LIVE serve's still-open session (legitimately older than
//     any threshold), so it either re-leaks or eats live trees. The pid
//     stamp is exact: no root of a live process is ever swept, and every
//     root of a dead one goes on the next serve start.
//
// Known limits, accepted and pinned here:
//   - pid RECYCLING: if a dead serve's pid was meanwhile recycled to an
//     unrelated live process, its root is kept until that pid too dies
//     (conservative: never delete a tree a live process may own).
//   - LEGACY roots (created before this stamp, pattern
//     boardctl-serve-<random> with NO pid segment) cannot be attributed;
//     pre-stamp binaries only ever released them on the graceful path. The
//     sweep therefore treats every pid-less root as an orphan so the
//     measured backlog is reaped by the next serve start. If a legacy
//     suffix happens to be all digits it parses conservatively AS a pid
//     (kept while that pid is alive) — a random suffix can only ever
//     over-keep, never over-delete.
const (
	// serveTempPrefix is the boardctl-serve temp-root prefix. serve.go's
	// handleUpload is the ONLY site that creates these roots; keep the
	// prefix and the pid stamp in sync with serveUploadTempOwner.
	serveTempPrefix = "boardctl-serve-"
)

// makeUploadTempRoot creates a fresh per-upload extraction root, stamped
// with the owning process's pid (QA-BOARDCTL-020):
// boardctl-serve-<pid>-<random> under os.TempDir(). The pid stamp is what
// sweepOrphanUploadTemps reads to attribute roots at the next serve start.
func makeUploadTempRoot() (string, error) {
	return os.MkdirTemp("", serveTempPrefix+strconv.Itoa(os.Getpid())+"-")
}

// serveUploadTempOwner parses the owning pid out of a boardctl-serve-* temp
// root name. ok=false means the name carries no pid segment — a legacy root
// from before the stamp existed (always an orphan, above) or a foreign name.
func serveUploadTempOwner(name string) (pid int, ok bool) {
	rest, isRoot := strings.CutPrefix(name, serveTempPrefix)
	if !isRoot || rest == "" {
		return 0, false
	}
	// The pid is the first dash-separated segment after the prefix;
	// os.MkdirTemp's random suffix never contains a dash, so in a stamped
	// name the first segment is exactly that pid.
	head, _, _ := strings.Cut(rest, "-")
	n, err := strconv.Atoi(head)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// sweepOrphanUploadTemps removes every boardctl-serve-* recovery candidate in
// the system temp dir (os.TempDir() — the same directory makeUploadTempRoot
// creates under) that is not owned by a live process, and returns how many
// trees were removed. Best-effort by design: a removal that fails (permission,
// vanished mid-sweep) is skipped, never fatal — the sweep never blocks serve
// startup and is retried by the next start.
func sweepOrphanUploadTemps() int {
	return sweepOrphanUploadTempsIn(os.TempDir(), processAlive)
}

// sweepOrphanUploadTempsIn is sweepOrphanUploadTemps with the temp dir and
// the liveness probe injected (tests stub both).
func sweepOrphanUploadTempsIn(tempDir string, alive func(int) bool) int {
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		return 0 // unreadable temp dir: nothing we can sweep
	}
	removed := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, serveTempPrefix) || !e.IsDir() {
			continue
		}
		if pid, ok := serveUploadTempOwner(name); ok && alive(pid) {
			continue // owned by a live process: keep it
		}
		if err := os.RemoveAll(filepath.Join(tempDir, name)); err != nil {
			continue // best-effort: leave it for the next start
		}
		removed++
	}
	return removed
}

// BT-106 — the IN-PROCESS arm of the same sweep.
//
// QA-BOARDCTL-020 wired the orphan sweep into cmdServe's startup only. Upload
// roots are also created in-process, though: newServeServer + handleUpload is
// reached without any CLI serve by the go test upload cells and by QA battery
// cells that drive the server through httptest. Those processes die
// ungracefully too (a killed test binary, a cell torn down mid-run) and no
// cmdServe ever starts for them, so their roots were never revisited
// (measured 2026-12-01: 31,824 -> 36,089 boardctl-serve-<pid>-* roots in
// ~6h05m; every sampled pid-stamped root had a dead owner).
//
// Shape chosen: the SAME dead-pid-only sweep, triggered once per process at
// server construction (newServeServer) — the moment an in-process
// upload-root creator is born. The rule is unchanged: sweepOrphanUploadTemps
// skips every root whose owning pid is alive, so no live process's tree can
// ever be reaped; only the trigger site is shared with cmdServe.
//
// ONCE per process, not per construction or per upload, because a sweep costs
// one readdir of os.TempDir() plus a liveness probe per candidate root; on the
// host that motivated this row the temp dir held ~310k entries, so a
// per-upload sweep would add hundreds of milliseconds and tens of thousands
// of kill(2) probes to every upload. cmdServe and newServeServer share this
// SAME once, so a CLI serve still sweeps exactly once, at startup, and still
// prints its sweep notice (cmdServe runs before newServeServer and wins it).
var uploadTempSweepOnce = &sync.Once{}

// sweepOrphanUploadTempsOncePerProcess runs the orphan sweep at most once per
// process and returns how many trees THIS process's sweep removed (0 for every
// call after the first). Both trigger sites — cmdServe's startup sweep and
// newServeServer's in-process construction sweep — go through here, so the
// cost is paid once however many servers a process builds.
func sweepOrphanUploadTempsOncePerProcess() (removed int) {
	uploadTempSweepOnce.Do(func() { removed = sweepOrphanUploadTemps() })
	return removed
}

// resetUploadTempSweepOnce is a TEST SEAM: it re-arms the once-per-process
// sweep so a test can observe the construction trigger deterministically
// (the rest of this package's tests construct servers first and would
// otherwise have consumed it). Production code never calls it.
func resetUploadTempSweepOnce() {
	uploadTempSweepOnce = &sync.Once{}
}
