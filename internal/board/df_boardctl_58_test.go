package board

// DF-BOARDCTL-58 metadata-symmetry family — the untyped-row metadata
// behaviour, asserted against the bytes on disk like the BT-098 falsifiers.
//
// DF-BOARDCTL-064: `create --meta k=v` on an UNTYPED row silently dropped the
// metadata (rc=0, no warning) while `update --meta` refused the same row
// (rc=1, "update refused: row type \"\" is not configured") — asymmetric
// fail-open vs fail-closed. Foreman doctrine (aligned with the parallel
// DF-BOARDCTL-063 decompose arm): untyped rows carry no user metadata
// anywhere, so create now refuses with update's message shape under the
// create verb. Nothing may be written on the refusal.

import (
	"strings"
	"testing"
)

// df58UntypedSeed writes a topology-A board with NO types.jsonl (the
// built-in registry) and one pre-existing untyped row — the same shape
// TestBT098_CreateUndeclaredMetaWarns uses for the typed-undeclared arm.
func df58UntypedSeed(t *testing.T) *Board {
	t.Helper()
	dir := t.TempDir()
	writeBoardFiles(t, dir, map[string]string{
		"tasks.jsonl":  `{"id":"BASE-1","title":"Existing row","status":"pending","priority":"P2","complexity":3,"created_at":"2026-11-01T00:00:00+00:00","updated_at":"2026-11-01T00:00:00+00:00"}` + "\n",
		"events.jsonl": `{"id":1,"timestamp":"2026-11-01 00:00:00","event_type":"audit","task_id":null,"actor":"foreman","detail":null,"tick_number":1}` + "\n",
		"board.jsonl":  `{"project":"df58","namespace":"df58","version":1,"ticks_total":1,"ticks_idle":0,"last_commit":null}` + "\n",
	})
	b, err := Resolve(dir)
	if err != nil {
		t.Fatalf("resolve seeded board: %v", err)
	}
	return b
}

// TestDF58_UntypedCreateMetaRefuses pins DF-BOARDCTL-064 AC1 arm (a): create
// --meta on a row with no configured type refuses with update's message shape
// (under the create verb) and writes NOTHING — tasks.jsonl and events.jsonl
// are byte-identical before/after.
func TestDF58_UntypedCreateMetaRefuses(t *testing.T) {
	b := df58UntypedSeed(t)
	tasks, events := bt098Snapshot(t, b)

	_, err := b.Create(TaskRowSpec{
		ID:       "DF58-1",
		Title:    "t",
		Metadata: map[string]string{"foo": "bar"},
		Status:   "pending",
	})
	if err == nil {
		t.Fatal("untyped create with metadata was accepted (silent drop)")
	}
	if !strings.Contains(err.Error(), "create refused: row type") ||
		!strings.Contains(err.Error(), "is not configured") {
		t.Fatalf("refusal does not carry update's message shape under the create verb: %v", err)
	}
	if want := `create refused: row type "" is not configured`; err.Error() != want {
		t.Fatalf("refusal text = %q\nwant %q", err.Error(), want)
	}
	bt098AssertUnchanged(t, b, tasks, events)
}

// TestDF58_UntypedCreateEmptyMetaMapDoesNotTrip pins the guard's boundary: the
// CLI create path always passes a (possibly empty) --meta map, so an
// EMPTY/nil map on an untyped create must still succeed — only a non-empty
// map trips the refusal.
func TestDF58_UntypedCreateEmptyMetaMapDoesNotTrip(t *testing.T) {
	b := df58UntypedSeed(t)

	if _, err := b.Create(TaskRowSpec{
		ID:       "DF58-EMPTY",
		Title:    "t",
		Metadata: map[string]string{},
		Status:   "pending",
	}); err != nil {
		t.Fatalf("empty --meta map on an untyped create must succeed: %v", err)
	}
	if _, err := b.Create(TaskRowSpec{
		ID:     "DF58-NIL",
		Title:  "t2",
		Status: "pending",
	}); err != nil {
		t.Fatalf("nil metadata on an untyped create must succeed: %v", err)
	}
	if got := b.MetadataWarnings(); len(got) != 0 {
		t.Fatalf("empty-map create leaked warnings: %q", got)
	}
}

// TestDF58_UntypedUpdateMetaStillRefuses is the symmetry pin: update --meta on
// an untyped row STILL refuses with its existing message, so the agreed
// behaviour cannot drift in either direction.
func TestDF58_UntypedUpdateMetaStillRefuses(t *testing.T) {
	b := df58UntypedSeed(t)
	tasks, events := bt098Snapshot(t, b)

	meta := map[string]string{"foo": "bar"}
	_, err := b.UpdateTask("BASE-1", UpdateSpec{Metadata: &meta})
	if err == nil {
		t.Fatal("untyped update with metadata was accepted")
	}
	if want := `update refused: row type "" is not configured`; err.Error() != want {
		t.Fatalf("update refusal = %q\nwant %q", err.Error(), want)
	}
	bt098AssertUnchanged(t, b, tasks, events)
}

// TestDF58_TypedCreateDeclaredAndUndeclaredUnchanged is AC3's regression arm:
// on a TYPED row, create with declared keys (and with an undeclared key)
// still writes + warns — never refuses. Pre-existing DF-BOARDCTL-58
// create-side behaviour is unchanged by the new untyped gate.
func TestDF58_TypedCreateDeclaredAndUndeclaredUnchanged(t *testing.T) {
	b := bt098Seed(t)

	// Declared keys: write succeeds, no warnings.
	if _, err := b.Create(TaskRowSpec{
		ID:       "REL-TEST-2",
		Title:    "R2",
		Type:     "release",
		HasType:  true,
		Metadata: map[string]string{"channel": "beta", "source_commit": "abc1234"},
		Status:   "pending",
	}); err != nil {
		t.Fatalf("declared metadata on a typed create must still write: %v", err)
	}
	if warnings := b.MetadataWarnings(); len(warnings) != 0 {
		t.Fatalf("declared keys must not warn: %q", warnings)
	}
	if row := bt098RowByID(t, b, "REL-TEST-2"); !strings.Contains(row, `"channel":"beta"`) {
		t.Fatalf("declared metadata missing from the row:\n%s", row)
	}

	// Undeclared key alongside declared ones: still writes + warns.
	if _, err := b.Create(TaskRowSpec{
		ID:       "REL-TEST-3",
		Title:    "R3",
		Type:     "release",
		HasType:  true,
		Metadata: map[string]string{"channel": "stable", "source_commit": "def5678", "weirdkey": "v"},
		Status:   "pending",
	}); err != nil {
		t.Fatalf("undeclared key on a typed create must warn-and-write, never refuse: %v", err)
	}
	warnings := b.MetadataWarnings()
	want := `metadata key "weirdkey" is not declared by type "release" — it was written, but 'boardctl validate' will report it`
	if len(warnings) != 1 || warnings[0] != want {
		t.Fatalf("metadata warnings = %q, want [%q]", warnings, want)
	}
	if row := bt098RowByID(t, b, "REL-TEST-3"); !strings.Contains(row, `"weirdkey":"v"`) {
		t.Fatalf("the undeclared key was not written:\n%s", row)
	}
}
