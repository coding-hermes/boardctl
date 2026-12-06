package board

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// BT-056: the key canon. Before this existed, validate's only shape test was
// "the row parsed", so a row could carry any spelling at all.

func TestIsSanctionedTaskKey(t *testing.T) {
	allow := []string{"id", "title", "status", "priority", // required
		"detail", "source", "ts", "acceptance_criteria", "model_used", // declared extras
		"reasoning", "complexity", "guard_result", "review_notes", // create schema
		"guard_note", "ci_note", "stale_note", "complexity_note"} // _note family
	for _, k := range allow {
		if !IsSanctionedTaskKey(k) {
			t.Errorf("key %q should be sanctioned", k)
		}
	}
	deny := []string{"why", "acceptance", "review_otes", "pri", "cpx", "_note",
		"Not a key at all", "why_"}
	for _, k := range deny {
		if IsSanctionedTaskKey(k) {
			t.Errorf("key %q should NOT be sanctioned (it is drift)", k)
		}
	}
	// BT-067: the multi-family evidence keys. Sanctioned on the 2026-09-26
	// census (125 boards / 26,088 rows) — each names a real concept written by
	// more than one project family.
	newKeys := []string{"attributes", "assignee", "judge", "worker", "evidence"}
	for _, k := range newKeys {
		if !IsSanctionedTaskKey(k) {
			t.Errorf("key %q should be sanctioned (BT-067 census evidence)", k)
		}
	}
	// The premise probe (census 2026-11-03: 511 rows across 20 project families).
	// It is an executable assertion on an OPEN row, distinct from `detail` (prose)
	// and `evidence` (what a closed row proved), so it must not warn — the
	// code-factory board alone carried 12 of these and every one was noise.
	if !IsSanctionedTaskKey("probe") {
		t.Error("key \"probe\" should be sanctioned — it is the premise-probe convention, not drift")
	}
	// ...but a timestamped one-off is still a worker writing an ad-hoc key.
	if IsSanctionedTaskKey("probe_2026_10_31_0144") {
		t.Error("timestamped probe_<date> keys should stay drift, not widen the canon")
	}
	// DF-BOARDCTL-061 (BT-093): the singular `initiative` key is the target
	// of `create --initiative` / `update --initiative` and the grouping key
	// behind `ready`/`initiatives`/`direction`. It is canon alongside the
	// plural-locations twin `initiative_refs` (BT-092) — a distinct concept,
	// so neither aliases the other — and must not draw the canon warning.
	for _, k := range []string{"initiative", "initiative_refs"} {
		if !IsSanctionedTaskKey(k) {
			t.Errorf("key %q should be sanctioned (BT-092/BT-093 initiative keys)", k)
		}
	}
	// near-miss spellings stay drift: the canon names exactly these two keys.
	if IsSanctionedTaskKey("initiative_typo") {
		t.Error("key \"initiative_typo\" should NOT be sanctioned (it is drift, not an initiative canon key)")
	}
	// the mutation-detection pair: near-misses that must stay drift, each one
	// respelling (or pluralising) a sanctioned key rather than naming a concept.
	nearMisses := []string{"attribute", "evidences", "judgement", "workers", "asignee"}
	for _, k := range nearMisses {
		if IsSanctionedTaskKey(k) {
			t.Errorf("key %q should NOT be sanctioned (it is drift, not a sanctioned evidence key)", k)
		}
	}
}

// A clean board must REPORT zero drift explicitly, not merely stay silent —
// the summary line is what a reviewer quotes as evidence.
func TestValidateCleanBoardReportsZeroDrift(t *testing.T) {
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl": `{"id":"OK-1","title":"clean","status":"pending","priority":"P2","detail":"d","capture_note":"n","created_at":"2026-09-01 00:00:00"}` + "\n" +
			`{"id":"OK-2","title":"clean too","status":"complete","priority":"P3","created_at":"2026-09-01 00:00:00"}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.Rows != 2 || rep.Keys.Clean != 2 {
		t.Fatalf("census wrong: %+v", rep.Keys)
	}
	summary := rep.Keys.Summary()
	if !strings.Contains(summary, "2/2") || !strings.Contains(summary, "0 drift") {
		t.Fatalf("clean summary must quote 2/2 and 0 drift, got %q", summary)
	}
	if !strings.Contains(rep.RenderText(), "key uniformity:") {
		t.Fatalf("summary missing from the rendered report:\n%s", rep.RenderText())
	}
}

// Drift is reported per row, names the offending keys, and distinguishes the
// repairable kind (a known alias) from the kind that needs a human.
func TestValidateReportsKeyDrift(t *testing.T) {
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl": `{"id":"ALIAS-1","title":"one-key dialect","status":"pending","priority":"P2","why":"prose","created_at":"2026-09-01 00:00:00"}` + "\n" +
			`{"id":"WEIRD-1","title":"unfixable","status":"pending","priority":"P2","mystery_field":"x","created_at":"2026-09-01 00:00:00"}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.DriftRows() != 2 {
		t.Fatalf("expected 2 drift rows, got %d (%+v)", rep.Keys.DriftRows(), rep.Keys)
	}
	// the alias row is fixable, the mystery-key row is not
	if rep.Keys.Fixable != 1 {
		t.Fatalf("expected exactly 1 fixable row (the alias one), got %d", rep.Keys.Fixable)
	}
	aliasFinding := findWarn(rep, "ALIAS-1")
	if !strings.Contains(aliasFinding, "why") || !strings.Contains(aliasFinding, "--normalize") {
		t.Fatalf("alias row finding must name the key and the fix path, got %q", aliasFinding)
	}
	weirdFinding := findWarn(rep, "WEIRD-1")
	if !strings.Contains(weirdFinding, "mystery_field") {
		t.Fatalf("unfixable row finding must name the key, got %q", weirdFinding)
	}
	if strings.Contains(weirdFinding, "--normalize") {
		t.Fatalf("a key with no canonical spelling must NOT advertise --normalize: %q", weirdFinding)
	}
	// shape drift warns — a legacy board must still validate OK
	if rep.HasErrors() {
		t.Fatalf("key drift must warn by default, not error: %+v", rep.Findings)
	}
}

// An alias whose canonical target is ALREADY on the row is not a mechanical
// repair: RenameKey refuses it (two values, one slot), so neither the census nor
// the per-row finding may advertise --normalize. This was found by auditing the
// alias table against 57 boards — the `pri` rows carry `priority: null` beside
// them, so the "N fixable" count was over-reporting.
func TestAliasWithPresentTargetIsNotAdvertisedAsFixable(t *testing.T) {
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl": `{"id":"NULLPRI-1","title":"t","status":"pending","priority":null,"pri":"P0","created_at":"2026-09-01 00:00:00"}` + "\n" +
			`{"id":"CLEANPRI-1","title":"t","status":"pending","pri":"P1","created_at":"2026-09-01 00:00:00"}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.DriftRows() != 2 {
		t.Fatalf("both rows carry a non-canon key; got %d drift rows (%+v)", rep.Keys.DriftRows(), rep.Keys)
	}
	// only the row WITHOUT the canonical key is mechanically repairable
	if rep.Keys.Fixable != 1 {
		t.Fatalf("expected exactly 1 fixable row (the one with no priority key), got %d", rep.Keys.Fixable)
	}
	// BT-111: the NULLPRI-1 row (pri beside priority:null) is exactly the
	// dual-key dead-end — it used to be advertised NOTHING ("0 fixable" with
	// no remedy); now it is advertised the truthful drop remedy, while the
	// plain --normalize (which still refuses it) is advertised to NOBODY.
	if got := findWarn(rep, "NULLPRI-1"); !strings.Contains(got, "--drop-conflicting-alias") {
		t.Fatalf("a dual-key row must be advertised the drop remedy: %q", got)
	}
	if got := findWarn(rep, "NULLPRI-1"); strings.Contains(got, " --normalize'") {
		t.Fatalf("plain --normalize (which refuses this row) must NOT be advertised: %q", got)
	}
	if got := findWarn(rep, "CLEANPRI-1"); !strings.Contains(got, " --normalize'") {
		t.Fatalf("a repairable alias row SHOULD advertise plain --normalize: %q", got)
	}
	// and the plain repair genuinely refuses rather than half-applying
	if _, err := b.NormalizeTask("NULLPRI-1", false); err == nil {
		t.Fatalf("NormalizeTask must refuse to rename over an existing canonical key")
	}
	// BT-111: with the explicit policy the same row resolves — the legacy
	// `pri` key is dropped, the canonical `priority` key (null) survives.
	if _, err := b.NormalizeTaskDropConflictingAlias("NULLPRI-1", false); err != nil {
		t.Fatalf("the drop policy must resolve the dual-key row: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(mustReadBT111(t, b.tasksPath)), "\n"), "\n")
	var fixed *Row
	for _, line := range lines {
		row, err := ParseRow([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		if row.String("id") == "NULLPRI-1" {
			fixed = row
			break
		}
	}
	if fixed == nil {
		t.Fatalf("NULLPRI-1 lost from the board")
	}
	if fixed.Has("pri") {
		t.Fatalf("legacy pri key must be dropped: %v", fixed.Keys)
	}
	if !fixed.Has("priority") {
		t.Fatalf("canonical priority key must survive")
	}
}

func TestRenameKeyPreservesPositionAndValue(t *testing.T) {
	row, err := ParseRow([]byte(`{"id":"A-1","title":"t","why":"because","status":"pending","priority":"P2","created_at":"2026-09-01 00:00:00"}`))
	if err != nil {
		t.Fatal(err)
	}
	before := append([]string{}, row.Keys...)
	beforeVal := string(row.Get("why"))
	if err := row.RenameKey("why", "reasoning"); err != nil {
		t.Fatal(err)
	}
	if len(row.Keys) != len(before) {
		t.Fatalf("key count changed: %v -> %v", before, row.Keys)
	}
	for i := range before {
		want := before[i]
		if want == "why" {
			want = "reasoning"
		}
		if row.Keys[i] != want {
			t.Fatalf("position %d: got %q want %q (order must be preserved)", i, row.Keys[i], want)
		}
	}
	if row.Keys[2] != "reasoning" {
		t.Fatalf("the renamed key must stay at index 2, got %v", row.Keys)
	}
	if got := string(row.Get("reasoning")); got != beforeVal {
		t.Fatalf("value changed on rename: %q -> %q", beforeVal, got)
	}
	if row.Has("why") {
		t.Fatalf("old key still present after rename")
	}
	// the marshalled line differs ONLY in the key spelling
	out := string(row.Marshal(DetectStyle([]byte(`{"id":"A-1","title":"t","why":"because","status":"pending","priority":"P2","created_at":"2026-09-01 00:00:00"}`))))
	if out != `{"id":"A-1","title":"t","reasoning":"because","status":"pending","priority":"P2","created_at":"2026-09-01 00:00:00"}` {
		t.Fatalf("unexpected rewrite: %s", out)
	}
}

// A rename that would destroy one of two values must refuse, not pick.
func TestRenameKeyRefusals(t *testing.T) {
	// canonical key already present
	row, err := ParseRow([]byte(`{"id":"A-1","why":"one","reasoning":"two"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := row.RenameKey("why", "reasoning"); err == nil {
		t.Fatalf("must refuse when the canonical key is already present")
	} else if !strings.Contains(err.Error(), "already present") {
		t.Fatalf("unhelpful refusal: %v", err)
	}
	// source key duplicated. ParseRow already refuses duplicate keys, so this
	// contract can only be exercised by building the Row directly — the guard
	// stays because RenameKey is a public method on a mutable struct.
	dup := &Row{Keys: []string{"id", "why", "why"}, Vals: map[string]json.RawMessage{
		"id":  json.RawMessage(`"A-1"`),
		"why": json.RawMessage(`"two"`),
	}}
	if err := dup.RenameKey("why", "reasoning"); err == nil {
		t.Fatalf("must refuse an ambiguous duplicate source key")
	} else if !strings.Contains(err.Error(), "appears 2 times") {
		t.Fatalf("unhelpful refusal: %v", err)
	}
	// absent key
	ok, err := ParseRow([]byte(`{"id":"A-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := ok.RenameKey("why", "reasoning"); err == nil {
		t.Fatalf("must refuse a key that is not on the row")
	}
}

// The end-to-end repair: --normalize renames the alias, rewrites ONLY that row,
// and is idempotent on the second run.
func TestNormalizeTaskRenamesKeyAlias(t *testing.T) {
	dir := t.TempDir()
	other := `{"id":"OTHER-1","title":"untouched","status":"pending","priority":"P2","why":"also prose","created_at":"2026-09-01 00:00:00"}` + "\n"
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl": other +
			`{"id":"ALIAS-1","title":"drift","status":"pending","priority":"P2","why":"the reason","created_at":"2026-09-01 00:00:00"}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := b.NormalizeTask("ALIAS-1", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || !changes[0].KeyRename || changes[0].Old != "why" || changes[0].New != "reasoning" {
		t.Fatalf("unexpected changes: %+v", changes)
	}
	raw := mustRead(t, b.tasksPath)
	if !strings.Contains(string(raw), `"reasoning":"the reason"`) {
		t.Fatalf("alias not renamed:\n%s", raw)
	}
	if !strings.Contains(string(raw), `"why":"also prose"`) {
		t.Fatalf("an UNTOUCHED row must round-trip byte-identical:\n%s", raw)
	}
	// second run is a byte-identical no-op
	before := append([]byte{}, raw...)
	again, err := b.NormalizeTask("ALIAS-1", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("second normalize must be a no-op, got %+v", again)
	}
	if !bytes.Equal(before, mustRead(t, b.tasksPath)) {
		t.Fatalf("second normalize rewrote the file")
	}
	// and the board is now clean of that drift
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rep.Keys.Keys["why"]; !ok {
		t.Fatalf("the untouched OTHER-1 row should still carry why: %+v", rep.Keys)
	}
	if rep.Keys.Keys["why"] != 1 {
		t.Fatalf("expected exactly 1 remaining why row, got %+v", rep.Keys)
	}
}

// BT-067: a task row carrying the multi-family evidence keys is CANON, not
// drift — validate must stop warning for exactly these keys. attributes carries
// a JSON object value here because that is how the fleet writes it (the de
// facto evidence envelope), so this also proves the value kind round-trips.
func TestValidateEvidenceKeysAreNotDrift(t *testing.T) {
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl": `{"id":"EV-1","title":"evidence-bearing row","status":"complete","priority":"P1",` +
			`"assignee":"foreman","worker":"glm-5.3-flash@xkiro s-1234","judge":"tier1+tier2 PASS (verdict: .gitreins/history/BT-067/verdict.json)",` +
			`"evidence":"red 3192119 / green e91f3a2","attributes":{"tick":95,"red_commit":"3192119","green_commit":"e91f3a2","tier2":{"verdict":"PASS"}}}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.Rows != 1 {
		t.Fatalf("expected 1 row examined, got %d", rep.Keys.Rows)
	}
	if rep.Keys.Clean != 1 {
		t.Fatalf("expected 1 clean row, got %d (%+v)", rep.Keys.Clean, rep.Keys)
	}
	if len(rep.Keys.Keys) != 0 {
		t.Fatalf("expected zero drift rows, got %+v", rep.Keys.Keys)
	}
	if !strings.Contains(rep.Keys.Summary(), "1/1") || !strings.Contains(rep.Keys.Summary(), "0 drift") {
		t.Fatalf("summary must quote 1/1 and 0 drift, got %q", rep.Keys.Summary())
	}
	rendered := rep.RenderText()
	if strings.Contains(rendered, "outside the declared canon") {
		t.Fatalf("the evidence keys must not trigger the canon warning:\n%s", rendered)
	}
}

// DF-CRIER-508: created_at_source — the derived-created_at provenance key.
// The crier board (and every one of its worktree clones) backfills created_at
// from board git history and records HOW the date was derived on the row; the
// project's committed audit tool (scripts/board-created-at-census.py,
// DF-CRIER-451) REQUIRES a non-empty created_at_source on any row whose
// created_at is null, so removing the key would break that tool and delete
// real provenance. Census 2026-11-17 (1,082 boards / 484,968 rows): 22,712
// rows / 71 boards / 11 crier id families, one uniform value string (100.0%).
// Sanctioned on the repo/tick precedent (SCHED-GAP-1572: one project's board
// can establish a real concept).
func TestCreatedAtSourceKeyIsSanctioned(t *testing.T) {
	if !IsSanctionedTaskKey("created_at_source") {
		t.Fatal("key \"created_at_source\" should be sanctioned — it is the derived-created_at provenance convention (DF-CRIER-508 census), not drift")
	}
	// near-misses stay drift: the sanctioned name is the exact provenance
	// slot the crier tooling writes, not a family suffix to generalize.
	for _, k := range []string{"created_at_sources", "createdatsource", "source_created_at"} {
		if IsSanctionedTaskKey(k) {
			t.Errorf("key %q should NOT be sanctioned (near-miss of created_at_source)", k)
		}
	}
}

// DF-CRIER-508 wiring: a row carrying created_at_source must validate with
// zero key drift — on the live crier board this key alone produced 320 of the
// 451 validate warnings.
func TestValidateCreatedAtSourceIsNotDrift(t *testing.T) {
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl": `{"id":"DF-CRIER-508","title":"derived-date row","status":"complete","priority":"P1",` +
			`"created_at":"2026-11-17 00:00:00","created_at_source":"derived: first board commit whose tasks.jsonl contained this row id (committer date)"}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.Clean != 1 {
		t.Fatalf("expected 1 clean row, got %d (%+v)", rep.Keys.Clean, rep.Keys)
	}
	rendered := rep.RenderText()
	if strings.Contains(rendered, "outside the declared canon") {
		t.Fatalf("created_at_source must not trigger the canon warning (DF-CRIER-508):\n%s", rendered)
	}
}

// BT-104: `project` is the scheduler project name a digest/backfill row
// belongs to or targets. Sanctioned on the digest-board census (113 rows,
// 2026-11-22, re-censused 2026-11-24) — it names a real concept written by
// more than one project family (digest 113, pulse 1), so it must not draw
// the canon warning.
func TestProjectKeyIsSanctioned(t *testing.T) {
	if !IsSanctionedTaskKey("project") {
		t.Fatal("key \"project\" should be sanctioned — it is the scheduler-project concept (BT-104 digest census), not drift")
	}
	// near-misses stay drift: the canon names the exact key the writers use.
	for _, k := range []string{"projects", "proj", "scheduler_project"} {
		if IsSanctionedTaskKey(k) {
			t.Errorf("key %q should NOT be sanctioned (near-miss of project)", k)
		}
	}
}

// BT-104 wiring: a row carrying `project` must validate with zero key drift —
// on the digest board this key alone produced 113 of the validate warnings.
func TestValidateProjectKeyIsNotDrift(t *testing.T) {
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl":  `{"id":"BT-104","title":"digest row","status":"pending","priority":"P3","project":"digest"}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.Clean != 1 {
		t.Fatalf("expected 1 clean row, got %d (%+v)", rep.Keys.Clean, rep.Keys)
	}
	rendered := rep.RenderText()
	if strings.Contains(rendered, "outside the declared canon") {
		t.Fatalf("project must not trigger the canon warning (BT-104):\n%s", rendered)
	}
}

// BT-104 mirror-skip regression (the DF-BOARDCTL-061 trap): create mirrors the
// last row's key set filtered to sanctioned keys, so sanctioning `project`
// would start neutral-mirroring the key onto rows created WITHOUT it. There
// is no --project create flag, so a create on a project-carrying board must
// write NO project key — the key stays wherever a writer explicitly put it.
func TestCreateWithoutProjectWritesNoKeyOnMirroredBoard(t *testing.T) {
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl":  `{"id":"SEED-1","title":"digest row","status":"pending","priority":"P2","project":"digest"}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Create(TaskRowSpec{ID: "PLAIN-1", Title: "no project"}); err != nil {
		t.Fatalf("create without project: %v", err)
	}
	row, _, err := b.ShowTask("PLAIN-1")
	if err != nil {
		t.Fatalf("get row: %v", err)
	}
	if row == nil {
		t.Fatal("row PLAIN-1 not found")
	}
	if row.Has("project") {
		t.Fatalf("create on a project-carrying board wrote project=%q; the key must be absent", row.Get("project"))
	}
}
