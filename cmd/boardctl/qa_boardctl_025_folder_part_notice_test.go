package main

// QA-BOARDCTL-025: the webkitdirectory FOLDER arm (extractFolder) must
// report its path dispositions in the report-level upload_notice exactly
// like the zip arm has done since QA-BOARDCTL-023. Two contract points:
//
//   - a part whose wire filename tries to ESCAPE the upload root
//     ("../../evil.txt") is neutralized back INTO the root by safeJoin, and
//     the report must say so ("file part neutralized into the upload root")
//     instead of leaving the redirect invisible;
//   - safeJoin refuses only DEGENERATE names (empty, ".", "..", "/" — names
//     that clean to the root itself), so the refusal warning must read
//     "file part rejected (degenerate name)": the old wording ("escapes the
//     upload root") misstated the disposition, because safeJoin never
//     refuses an escaping name.
//
// Drives the real HTTP surface with the same browser-shaped multipart
// helper the DF-BOARDCTL-6 folder-upload tests use (field "files", wire
// filenames carrying directory paths).

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeFolderUploadSlipPartNotices(t *testing.T) {
	outside := t.TempDir()
	canary := filepath.Join(outside, "evil.txt")

	root := t.TempDir()
	dirA := seedServeBoard(t, filepath.Join(root, "solo"), "A")
	parts := df6FolderParts(t, "solo", dirA)
	parts["../../evil.txt"] = []byte("pwned") // escaping: neutralized, not rejected
	parts["a/../.."] = []byte("degenerate")   // cleans to "/": refused by safeJoin

	srv := newServeServer(nil)
	rec := postFolderUpload(t, srv.routes(), parts)
	if rec.Code != http.StatusOK {
		t.Fatalf("folder upload status = %d, want 200 (report must still render); body: %s", rec.Code, rec.Body.String())
	}
	payload := mustIslandPayload(t, rec.Body.String())
	if len(payload.Boards) != 1 || payload.Boards[0].Name != "zipboarda" {
		t.Fatalf("boards = %+v, want zipboarda alone (hostile parts must not break the upload)", payload.Boards)
	}
	if payload.UploadNotice == "" {
		t.Fatal("upload notice empty: folder-arm dispositions never surfaced")
	}
	notice := payload.UploadNotice
	if !strings.Contains(notice, "file part neutralized into the upload root: ../../evil.txt") {
		t.Fatalf("upload notice = %q, want the neutralized escaping part named with its disposition", notice)
	}
	if !strings.Contains(notice, "file part rejected (degenerate name): a/../..") {
		t.Fatalf("upload notice = %q, want the degenerate part rejected by name", notice)
	}
	// QA-BOARDCTL-025: the old wording misstated safeJoin's contract (it
	// never refuses escaping names) — it must be gone from the notice.
	if strings.Contains(notice, "escapes the upload root") {
		t.Fatalf("upload notice = %q, want no stale (escapes the upload root) wording", notice)
	}
	if !strings.Contains(rec.Body.String(), "../../evil.txt") {
		t.Fatal("rendered report does not carry the neutralized part notice")
	}

	// Containment, mirroring the zip arm's test: nothing outside the root,
	// the escaping part anchored INSIDE it, the degenerate part written
	// nowhere (not even its parent directory).
	if _, err := os.Stat(canary); err == nil {
		t.Fatal("folder-slip: evil.txt was created OUTSIDE the upload root")
	}
	srv.lock()
	var sessRoot string
	if len(srv.sessions) == 1 {
		sessRoot = srv.sessions[0].root
	}
	srv.unlock()
	if sessRoot == "" {
		t.Fatal("no live session after upload")
	}
	escapedDest := filepath.Clean(filepath.Join(sessRoot, "../../evil.txt"))
	if _, err := os.Stat(escapedDest); err == nil {
		t.Fatalf("folder-slip: un-neutralized destination %s exists outside the upload root", escapedDest)
	}
	inside := filepath.Join(sessRoot, "evil.txt")
	got, err := os.ReadFile(inside)
	if err != nil {
		t.Fatalf("neutralized part missing at upload root %s: %v", inside, err)
	}
	if string(got) != "pwned" {
		t.Fatalf("neutralized part content = %q, want pwned", got)
	}
	if _, err := os.Stat(filepath.Join(sessRoot, "a")); err == nil {
		t.Fatal("degenerate part (a/../..) still created its parent directory")
	}
}
