package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QA-BOARDCTL-007 regression tests: validate --skip-bad-lines must degrade a
// torn events.jsonl with evidence (per-line SKIPPED error finding naming
// events.jsonl and the 1-based line, SKIPPED-LINES block on the board's
// evidence list, RESULT: FAIL — never silent, never clean) while the plain
// fail-closed scan (no flag) stays byte-identical to before.

const qa007EventLine1 = `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}`
const qa007EventLine2 = `{"id":2,"timestamp":"2026-09-04 00:00:01","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":2}`

func qa007EventBoard(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl":  `{"id":"Q7-1","title":"t","status":"pending","priority":"P1","created_at":"2026-09-01 00:00:00"}` + "\n",
		"events.jsonl": qa007EventLine1 + "\n" + qa007EventLine2 + "\n",
		"board.jsonl":  `{"project":"qa007","namespace":"qa007","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	return dir
}

// qa007TearEvents truncates the LAST bytes of events.jsonl so line 2 (and
// only line 2) ends mid-JSON — the torn-write corruption class.
func qa007TearEvents(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "events.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data[:len(data)-60], 0o644); err != nil {
		t.Fatal(err)
	}
}

// AC 1: with --skip-bad-lines, a torn events.jsonl yields the per-line
// SKIPPED error finding naming events.jsonl + the 1-based line, the board
// carries skipped-line evidence (RenderSkippedLines renders the SKIPPED-LINES
// block naming the file), the salvageable event rows are still counted, and
// the report FAILs.
func TestQA007ValidateEventsSkipBadDegradesTornEvents(t *testing.T) {
	dir := qa007EventBoard(t)
	qa007TearEvents(t, dir)
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	b.SkipBad = true
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Events != 1 {
		t.Fatalf("tolerant scan must count the salvageable event row; got count %d, findings: %+v", rep.Events, rep.Findings)
	}
	// per-line SKIPPED finding naming events.jsonl + 1-based line 2
	var skipped *Finding
	var errs []string
	for _, f := range rep.Findings {
		if f.Level == "error" && strings.Contains(f.Msg, "SKIPPED unparseable event") {
			copyF := f
			skipped = &copyF
		}
		if f.IsError() {
			errs = append(errs, f.Msg)
		}
	}
	if skipped == nil {
		t.Fatalf("no SKIPPED unparseable event finding on a torn events.jsonl with SkipBad; findings: %+v", rep.Findings)
	}
	if !strings.Contains(skipped.Msg, "events.jsonl line 2") {
		t.Fatalf("SKIPPED finding must name events.jsonl line 2: %q", skipped.Msg)
	}
	if !strings.Contains(strings.Join(errs, "\n"), "unexpected EOF") {
		t.Fatalf("the parse diagnosis must ride the error findings: %+v", rep.Findings)
	}
	if !rep.HasErrors() {
		t.Fatalf("degraded validate must still FAIL; findings: %+v", rep.Findings)
	}
	if !b.HasSkipped() {
		t.Fatal("SkipBad tolerant validation must record skipped-line evidence")
	}
	block := b.RenderSkippedLines()
	if !strings.Contains(block, "SKIPPED-LINES: 1") || !strings.Contains(block, "events.jsonl line 2") {
		t.Fatalf("SKIPPED-LINES block must name events.jsonl line 2:\n%s", block)
	}
	// the tasks.jsonl degradation path must stay untouched: an intact
	// tasks.jsonl produces no tasks SKIPPED finding in the same report
	for _, e := range errs {
		if strings.Contains(e, "tasks.jsonl line") && strings.Contains(e, "SKIPPED unparseable row") {
			t.Fatalf("intact tasks.jsonl must not emit a SKIPPED finding: %q", e)
		}
	}
}

// AC 2: WITHOUT --skip-bad-lines, a torn events.jsonl still fails closed
// exactly as before: the single aggregate parse error naming file + line, no
// SKIPPED finding, no skipped-line evidence, fail closed.
func TestQA007ValidateEventsFailClosedWithoutFlag(t *testing.T) {
	dir := qa007EventBoard(t)
	qa007TearEvents(t, dir)
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasErrors() {
		t.Fatalf("torn events.jsonl without SkipBad must FAIL; findings: %+v", rep.Findings)
	}
	errs := errorMsgs(rep)
	want := "events.jsonl: line 2: unexpected EOF"
	found := false
	for _, e := range errs {
		if strings.Contains(e, "SKIPPED unparseable") {
			t.Fatalf("fail-closed scan must not emit SKIPPED findings: %q", e)
		}
		if strings.Contains(e, want) {
			found = true
		}
	}
	if !found {
		t.Fatalf("fail-closed scan must keep the aggregate error %q; errors: %v", want, errs)
	}
	// Pre-existing behavior (QA-BOARDCTL-007 did not change it): the
	// fail-closed scan counts the rows it visited before the aborting
	// line, so exactly line 1 was counted.
	if rep.Events != 1 {
		t.Fatalf("fail-closed scan visits line 1 before aborting: count %d != 1", rep.Events)
	}
	if b.HasSkipped() {
		t.Fatal("fail-closed scan must not record skipped-line evidence")
	}
}

// AC 4 (positive control): an INTACT events.jsonl with the flag stays exit-0
// clean — degraded mode must never invent findings on a healthy board.
func TestQA007ValidateEventsSkipBadCleanBoardStaysOK(t *testing.T) {
	dir := qa007EventBoard(t)
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	b.SkipBad = true
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.HasErrors() {
		t.Fatalf("intact board with SkipBad must stay clean; findings: %+v", rep.Findings)
	}
	if rep.Events != 2 {
		t.Fatalf("intact board must count both events; got %d", rep.Events)
	}
	if b.HasSkipped() {
		t.Fatalf("intact board must produce no skipped-line evidence:\n%s", b.RenderSkippedLines())
	}
}
