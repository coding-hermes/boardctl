package board

// BT-111: the dual-key dead-end. A row carrying BOTH a legacy alias key
// (e.g. `acceptance`) and its canonical key (`acceptance_criteria`) made
// `update <id> --normalize` refuse with "decide which value survives by
// hand" — and no tool path could decide it, so users were pushed to
// hand-edit the canonical JSONL. These tests pin the explicit policy:
//
//   - plain --normalize still refuses, with the refusal core byte-identical
//     to the pre-BT-111 message, and now NAMES the exact remedy command;
//   - --drop-conflicting-alias (NormalizeTaskDropConflictingAlias) resolves
//     the clash by dropping the LEGACY key: the canonical key keeps its
//     value and position, the dropped value leaks nowhere, and the run is
//     idempotent and canon-clean after;
//   - the validate census/warn advertise the drop remedy ONLY for rows it
//     can actually resolve (every offending key a known alias, at least one
//     clash) — a non-alias key still needs a human and gets no hint.

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func seedBT111Board(t *testing.T, tasks string) *Board {
	t.Helper()
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl":  tasks,
		"events.jsonl": `{"id":1,"timestamp":"2026-09-04 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"t","namespace":"t","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func bt111DualKeyRow(aliasVal, canonVal string) string {
	return `{"id":"BT-81","title":"dual key","status":"pending","priority":"P2","acceptance":"` + aliasVal + `","acceptance_criteria":"` + canonVal + `","created_at":"2026-09-01 00:00:00"}` + "\n"
}

// DropKey removes exactly the named key; every other key keeps its position
// and raw value bytes, so the marshalled line differs only by the missing key.
func TestBT111DropKeyPreservesPositionAndValue(t *testing.T) {
	row, err := ParseRow([]byte(`{"id":"A-1","title":"t","acceptance":"gone","acceptance_criteria":"kept","status":"pending"}`))
	if err != nil {
		t.Fatal(err)
	}
	before := append([]string{}, row.Keys...)
	beforeVal := string(row.Get("acceptance_criteria"))
	if err := row.DropKey("acceptance"); err != nil {
		t.Fatal(err)
	}
	want := make([]string, 0, len(before))
	for _, k := range before {
		if k != "acceptance" {
			want = append(want, k)
		}
	}
	if len(row.Keys) != len(want) {
		t.Fatalf("key count changed: %v -> %v", before, row.Keys)
	}
	for i := range want {
		if row.Keys[i] != want[i] {
			t.Fatalf("position %d: got %q want %q (order must be preserved)", i, row.Keys[i], want[i])
		}
	}
	if row.Has("acceptance") {
		t.Fatalf("dropped key still present")
	}
	if got := string(row.Get("acceptance_criteria")); got != beforeVal {
		t.Fatalf("canonical value disturbed: %q -> %q", beforeVal, got)
	}
	out := string(row.Marshal(DetectStyle([]byte(`{"id":"A-1","title":"t","acceptance":"gone","acceptance_criteria":"kept","status":"pending"}`))))
	if out != `{"id":"A-1","title":"t","acceptance_criteria":"kept","status":"pending"}` {
		t.Fatalf("unexpected rewrite: %s", out)
	}
	// refusal discipline mirrors RenameKey: absent key, nothing written
	if err := row.DropKey("acceptance"); err == nil {
		t.Fatalf("must refuse to drop a key that is not on the row")
	} else if !strings.Contains(err.Error(), "not present") {
		t.Fatalf("unhelpful refusal: %v", err)
	}
}

// AC(1)+AC(3): WITHOUT the flag the refusal core is byte-identical to the
// pre-BT-111 message, the row is untouched — and the refusal now NAMES the
// exact remedy command instead of dead-ending.
func TestBT111NormalizeRefusesWithoutFlagAndNamesRemedy(t *testing.T) {
	b := seedBT111Board(t, bt111DualKeyRow("legacy prose", "real criteria"))
	before, err := os.ReadFile(b.tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = b.NormalizeTask("BT-81", false)
	if err == nil {
		t.Fatalf("plain --normalize must keep refusing the dual-key row")
	}
	msg := err.Error()
	const core = `key "acceptance_criteria" already present — refusing to rename "acceptance" over it (decide which value survives by hand)`
	if !strings.Contains(msg, core) {
		t.Fatalf("refusal core is not byte-identical to the pre-BT-111 message: %v", err)
	}
	if !strings.Contains(msg, "boardctl update BT-81 --normalize --drop-conflicting-alias") {
		t.Fatalf("refusal must name the exact remedy command: %v", err)
	}
	after, err := os.ReadFile(b.tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("refused normalize mutated tasks.jsonl")
	}
}

// AC(2): WITH the policy the same row resolves — legacy key removed,
// canonical key/value/position preserved, idempotent, canon-clean after.
func TestBT111DropConflictingAliasResolvesDualKeyRow(t *testing.T) {
	b := seedBT111Board(t, bt111DualKeyRow("legacy prose", "real criteria"))
	changes, err := b.NormalizeTaskDropConflictingAlias("BT-81", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 {
		t.Fatalf("expected exactly 1 change, got %+v", changes)
	}
	ch := changes[0]
	if !ch.KeyRename || ch.Field != "key-drop" || ch.Old != "acceptance" || ch.New != "acceptance_criteria" {
		t.Fatalf("unexpected change: %+v", ch)
	}
	raw, err := os.ReadFile(b.tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	if strings.Contains(out, `"acceptance"`) {
		t.Fatalf("legacy alias key must be gone: %s", out)
	}
	if strings.Contains(out, "legacy prose") {
		t.Fatalf("the dropped legacy value must not leak anywhere: %s", out)
	}
	if !strings.Contains(out, `"acceptance_criteria":"real criteria"`) {
		t.Fatalf("canonical value not preserved: %s", out)
	}
	// the canonical key keeps its position: every other key in row order
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	row, err := ParseRow([]byte(lines[0]))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"id", "title", "status", "priority", "acceptance_criteria", "created_at"}
	if len(row.Keys) != len(want) {
		t.Fatalf("key count = %v, want %v", row.Keys, want)
	}
	for i := range want {
		if row.Keys[i] != want[i] {
			t.Fatalf("position %d: got %q want %q", i, row.Keys[i], want[i])
		}
	}
	// second run is a byte-identical no-op
	before := append([]byte{}, raw...)
	again, err := b.NormalizeTaskDropConflictingAlias("BT-81", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("second normalize must be a no-op, got %+v", again)
	}
	after, err := os.ReadFile(b.tasksPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("second normalize rewrote the file")
	}
	// validate no longer reports the row
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.DriftRows() != 0 || rep.Keys.Clean != rep.Keys.Rows {
		t.Fatalf("board must be canon-clean after the drop: %+v", rep.Keys)
	}
	if got := findWarn(rep, "BT-81"); got != "" {
		t.Fatalf("validate still reports the row: %s", got)
	}
}

// Identical values resolve too — the clash is the KEY, not the value.
func TestBT111DropConflictingAliasIdenticalValuesResolves(t *testing.T) {
	b := seedBT111Board(t, bt111DualKeyRow("same text", "same text"))
	changes, err := b.NormalizeTaskDropConflictingAlias("BT-81", false)
	if err != nil {
		t.Fatalf("identical-value dual-key row must resolve with the policy: %v", err)
	}
	if len(changes) != 1 || changes[0].Field != "key-drop" {
		t.Fatalf("unexpected changes: %+v", changes)
	}
	out := string(mustReadBT111(t, b.tasksPath))
	if strings.Contains(out, `"acceptance"`) || !strings.Contains(out, `"acceptance_criteria":"same text"`) {
		t.Fatalf("unexpected rewrite: %s", out)
	}
}

// A row with a plain alias AND a dual-key clash resolves in ONE run: the
// plain alias is renamed, the clashing legacy key is dropped.
func TestBT111DropResolvesMixedRenameAndClashRow(t *testing.T) {
	b := seedBT111Board(t, `{"id":"MIX-1","title":"mixed","status":"pending","priority":"P2","why":"the reason","acceptance":"old","acceptance_criteria":"new","created_at":"2026-09-01 00:00:00"}`+"\n")
	changes, err := b.NormalizeTaskDropConflictingAlias("MIX-1", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected rename + drop, got %+v", changes)
	}
	if changes[0].Field != "key" || changes[0].Old != "why" || changes[0].New != "reasoning" {
		t.Fatalf("expected the plain alias renamed first: %+v", changes[0])
	}
	if changes[1].Field != "key-drop" || changes[1].Old != "acceptance" || changes[1].New != "acceptance_criteria" {
		t.Fatalf("expected the clashing legacy key dropped: %+v", changes[1])
	}
	out := string(mustReadBT111(t, b.tasksPath))
	for _, forbidden := range []string{`"why"`, `"acceptance"`} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("%s must be gone: %s", forbidden, out)
		}
	}
	for _, want := range []string{`"reasoning":"the reason"`, `"acceptance_criteria":"new"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s: %s", want, out)
		}
	}
}

// The census/warn advertise the drop remedy ONLY for dual-key rows it can
// fully resolve — AC(3) for the drift summary.
func TestBT111DriftCensusAdvertisesDropRemedy(t *testing.T) {
	b := seedBT111Board(t,
		bt111DualKeyRow("legacy prose", "real criteria")+
			`{"id":"CLEAN-1","title":"clean","status":"pending","priority":"P2","created_at":"2026-09-01 00:00:00"}`+"\n")
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.DriftRows() != 1 {
		t.Fatalf("expected 1 drift row, got %+v", rep.Keys)
	}
	if rep.Keys.Fixable != 0 {
		t.Fatalf("a dual-key row is NOT plain-fixable; Fixable = %d (%+v)", rep.Keys.Fixable, rep.Keys)
	}
	if rep.Keys.FixableWithDrop != 1 {
		t.Fatalf("expected exactly 1 drop-fixable row, got %+v", rep.Keys)
	}
	summary := rep.Keys.Summary()
	if !strings.Contains(summary, "boardctl update <id> --normalize --drop-conflicting-alias") {
		t.Fatalf("summary must name the exact remedy command: %q", summary)
	}
	warn := findWarn(rep, "BT-81")
	if !strings.Contains(warn, "boardctl update BT-81 --normalize --drop-conflicting-alias") {
		t.Fatalf("per-row warn must name the remedy with the real id: %q", warn)
	}
	// a plain-fixable alias row must NOT be advertised the stronger remedy
	b2 := seedBT111Board(t, `{"id":"ALIAS-1","title":"one-key dialect","status":"pending","priority":"P2","why":"prose","created_at":"2026-09-01 00:00:00"}`+"\n")
	rep2, err := b2.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Keys.Fixable != 1 || rep2.Keys.FixableWithDrop != 0 {
		t.Fatalf("plain alias row buckets wrong: %+v", rep2.Keys)
	}
	if got := rep2.Keys.Summary(); strings.Contains(got, "--drop-conflicting-alias") {
		t.Fatalf("the drop remedy must not be advertised where plain normalize suffices: %q", got)
	}
}

// One non-alias key means a human still has to decide — no remedy is
// advertised, and the drop policy must not claim the row either.
func TestBT111DropRemedyNotAdvertisedWithNonAliasDrift(t *testing.T) {
	b := seedBT111Board(t, `{"id":"WEIRD-1","title":"unfixable","status":"pending","priority":"P2","mystery_field":"x","acceptance":"old","acceptance_criteria":"new","created_at":"2026-09-01 00:00:00"}`+"\n")
	rep, err := b.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys.Fixable != 0 || rep.Keys.FixableWithDrop != 0 {
		t.Fatalf("a non-alias key must stay in BOTH exclusion buckets: %+v", rep.Keys)
	}
	warn := findWarn(rep, "WEIRD-1")
	if warn == "" || !strings.Contains(warn, "mystery_field") {
		t.Fatalf("the row must still be reported: %q", warn)
	}
	if strings.Contains(warn, "--drop-conflicting-alias") || strings.Contains(warn, "--normalize") {
		t.Fatalf("a key with no canonical spelling must NOT advertise any normalize remedy: %q", warn)
	}
}

func mustReadBT111(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// the dropped value is really discarded, not merged into the canonical value
func TestBT111DropDiscardsLegacyValueOnly(t *testing.T) {
	b := seedBT111Board(t, bt111DualKeyRow("legacy prose", "real criteria"))
	if _, err := b.NormalizeTaskDropConflictingAlias("BT-81", false); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(mustReadBT111(t, b.tasksPath)), "\n"), "\n")
	row, err := ParseRow([]byte(lines[0]))
	if err != nil {
		t.Fatal(err)
	}
	var canon string
	if err := json.Unmarshal(row.Get("acceptance_criteria"), &canon); err != nil {
		t.Fatal(err)
	}
	if canon != "real criteria" {
		t.Fatalf("canonical value must survive verbatim, got %q", canon)
	}
}
