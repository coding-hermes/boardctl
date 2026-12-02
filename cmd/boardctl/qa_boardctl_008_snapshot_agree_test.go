package main

// QA-BOARDCTL-008: the list and the detail read surfaces must tell the SAME
// story about a board's task counts. The README documents ONE snapshot model
// ("Everything it shows is a SNAPSHOT ... refresh = re-upload or restart
// serve"), so after a row lands on disk while serve is running, GET
// /api/boards must keep reporting the snapshot's counts — the ones GET
// /api/board/{slug} and the /ui island serve — until the server restarts.
//
// The defect this pins: /api/boards used to re-derive live from disk at
// request time (render.BuildBoards -> loadBoard -> read files), so it
// advertised the new row while the detail payload and the embedded island
// stayed at the startup snapshot. All three now read one snapshot cache.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/coding-hermes/boardctl/internal/board"
	"github.com/coding-hermes/boardctl/internal/render"
)

// qa008BoardEntry is the load-bearing slice of one GET /api/boards entry.
type qa008BoardEntry struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Topology string `json:"topology"`
	Total    int    `json:"task_total"`
	Done     int    `json:"done"`
	Open     int    `json:"open"`
	LoadedAt string `json:"loaded_at"`
}

// qa008Detail is the subset of GET /api/board/{slug} this test compares.
type qa008Detail struct {
	Slug     string         `json:"slug"`
	Derived  render.Derived `json:"derived"`
	LoadedAt string         `json:"loaded_at"`
}

// qa008GetJSON GETs path off the live test server and decodes into v.
func qa008GetJSON(t *testing.T, base, path string, v any) {
	t.Helper()
	resp, err := http.Get(base + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // best-effort: client-side close after ReadAll
	if err != nil {
		t.Fatalf("GET %s: read body: %v", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status = %d (body %q)", path, resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, v); err != nil {
		t.Fatalf("GET %s json: %v (body %q)", path, err, body)
	}
}

// qa008Listed returns the /api/boards entry for slug.
func qa008Listed(t *testing.T, base, slug string) qa008BoardEntry {
	t.Helper()
	var list []qa008BoardEntry
	qa008GetJSON(t, base, "/api/boards", &list)
	for _, e := range list {
		if e.Slug == slug {
			return e
		}
	}
	t.Fatalf("/api/boards carries no entry for slug %q (list %+v)", slug, list)
	return qa008BoardEntry{}
}

func TestQABoardctl008ListAndDetailAgreeOnSnapshot(t *testing.T) {
	dir := t.TempDir()
	if code := run([]string{"-C", dir, "init", "--project", "probe", "--namespace", "qa"}); code != 0 {
		t.Fatalf("init rc = %d, want 0", code)
	}

	// cmdServe's startup sequence: resolve the -C board, construct the
	// server, seed the snapshot read model — then serve.
	cb, err := board.Resolve(dir)
	if err != nil {
		t.Fatalf("resolve %s: %v", dir, err)
	}
	srv := newServeServer([]*board.Board{cb})
	srv.seedSnapshots([]*board.Board{cb})
	h := srv.routes()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	// CONTROL: no edits after start — the two surfaces already agree.
	ctrlList := qa008Listed(t, ts.URL, "probe")
	var ctrlDetail qa008Detail
	qa008GetJSON(t, ts.URL, "/api/board/probe", &ctrlDetail)
	if ctrlList.Total != ctrlDetail.Derived.TotalNonFix || ctrlList.Open != ctrlDetail.Derived.OpenCount || ctrlList.Done != ctrlDetail.Derived.CompleteCount {
		t.Fatalf("control counts disagree: boards %+v vs detail derived %+v", ctrlList, ctrlDetail.Derived)
	}
	if ctrlDetail.Derived.TotalNonFix != 0 {
		t.Fatalf("control non-fixture total = %d, want 0 (only the NEVER-DONE fixture row)", ctrlDetail.Derived.TotalNonFix)
	}

	// EDIT WHILE SERVE RUNS: append a real row through the CLI. The row
	// reaches tasks.jsonl on disk; the running server must NOT re-read it.
	if code := run([]string{"-C", dir, "create", "--id", "QA2-PROBE-1", "--title", "probe row", "--priority", "P2"}); code != 0 {
		t.Fatalf("create rc = %d, want 0", code)
	}

	list := qa008Listed(t, ts.URL, "probe")
	var detail qa008Detail
	qa008GetJSON(t, ts.URL, "/api/board/probe", &detail)
	island := bt072Island(t, bt072UIBody(t, h))

	// The snapshot stays frozen on the detail surface (the row is on disk
	// but not in the read model) ...
	if detail.Derived.TotalNonFix != ctrlDetail.Derived.TotalNonFix || detail.Derived.OpenCount != ctrlDetail.Derived.OpenCount {
		t.Fatalf("detail read model went live: derived %+v, want the frozen snapshot %+v", detail.Derived, ctrlDetail.Derived)
	}
	if detail.LoadedAt != ctrlDetail.LoadedAt {
		t.Fatalf("detail loaded_at moved without a reload: %q -> %q", ctrlDetail.LoadedAt, detail.LoadedAt)
	}

	// ... and the list + island must report the SAME snapshot counts.
	if list.Total != detail.Derived.TotalNonFix || list.Open != detail.Derived.OpenCount || list.Done != detail.Derived.CompleteCount {
		t.Fatalf("GET /api/boards disagrees with GET /api/board/probe: boards {total:%d done:%d open:%d} vs detail {total:%d done:%d open:%d} (loaded_at %q vs %q)",
			list.Total, list.Done, list.Open,
			detail.Derived.TotalNonFix, detail.Derived.CompleteCount, detail.Derived.OpenCount,
			list.LoadedAt, detail.LoadedAt)
	}
	if list.LoadedAt != detail.LoadedAt {
		t.Fatalf("/api/boards loaded_at %q != /api/board/probe loaded_at %q — the two surfaces answer from different loads", list.LoadedAt, detail.LoadedAt)
	}
	var islandBoard *uiBoard
	for i := range island.Boards {
		if island.Boards[i].Slug == "probe" {
			islandBoard = &island.Boards[i]
		}
	}
	if islandBoard == nil {
		t.Fatalf("/ui island carries no board %q", "probe")
	}
	if islandBoard.Derived.TotalNonFix != detail.Derived.TotalNonFix || islandBoard.Derived.OpenCount != detail.Derived.OpenCount {
		t.Fatalf("/ui island disagrees with GET /api/board/probe: island {total:%d open:%d} vs detail {total:%d open:%d}",
			islandBoard.Derived.TotalNonFix, islandBoard.Derived.OpenCount, detail.Derived.TotalNonFix, detail.Derived.OpenCount)
	}
}
