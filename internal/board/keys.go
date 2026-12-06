package board

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Task-row key canon.
//
// WHY THIS EXISTS (BT-056): validate checked status/priority vocabularies and
// duplicate ids but never the ROW SHAPE, so the fleet drifted into ~230 distinct
// keys across 8,422 rows — including one-key dialects (`why` on 19 rows, all in
// one project), composite squatters (`lines_added_removed`) and outright typos
// (`review_otes`). Nothing reported it, because "the row parsed" was the only
// shape test. This file DECLARES the canon so validate reports drift against it
// and `update --normalize` can repair an alias.
//
// THE CANON IS DECLARED, NOT INFERRED, and it lives in Go source rather than a
// JSON/TOML manifest: the boards are consumed by this package, so the canon
// belongs with the code that reads them, and a data file would let a board widen
// its own canon.
//
// Tiers:
//   - RequiredTaskRowKeys: keys every task row must carry.
//   - SanctionedTaskRowKeys: every other key boardctl or the fleet may write.
//     This is DefaultTaskRowKeys (the create schema) UNION the measured extras,
//     computed so a change to the create schema can never silently become drift.
//   - the `_note` suffix rule: any `<anything>_note` key is sanctioned, because
//     the fleet annotates rows (`guard_note`, `ci_note`, `rollback_note`,
//     `priority_note`, `stale_note`, `status_note`, ...). Sanctioning the FAMILY
//     rather than listing each name is what keeps the canon from being widened
//     one annotation at a time.
//
// Evidence for the extras: the key census over 57 boards / 8,422 parsed rows
// (2026-09-23). A rare key is listed only when it names a real concept used by
// more than one project family; a rare key that merely respells a canonical one
// belongs in TaskKeyAliases instead — that is the difference between an allowed
// key and drift with a named repair.

// RequiredTaskRowKeys are the keys every task row must carry.
var RequiredTaskRowKeys = []string{"id", "title", "status", "priority"}

// sanctionedExtras is the measured, concept-by-concept addition to the create
// schema (DefaultTaskRowKeys). Every entry is justified by the census: it names
// something the create schema has no field for.
var sanctionedExtras = []string{
	// provenance / lifecycle the create schema omits
	"closed_at", "completed_ts", "completed_tick", "claimed_by_tick",
	"created_by", "filed_by", "found_by", "closed_by", "resolved_by", "dispatched_by",
	"base_commit", "merge_commit", "code_commit", "fix_commit_hash", "followup_commit",
	"work_commit", "worker_commit", "red_commit", "superseded_by", "due_date",
	// DF-CRIER-508 census (2026-11-17, 1,082 boards / 484,968 rows): the
	// derived-created_at provenance slot. created_at_source records WHERE a
	// row's created_at came from when the date was derived from history rather
	// than recorded live — crier writes the single canonical value "derived:
	// first board commit whose tasks.jsonl contained this row id (committer
	// date)" on every backfilled row, and its committed audit tool
	// (scripts/board-created-at-census.py, DF-CRIER-451) REQUIRES a non-empty
	// created_at_source on any row whose created_at is null, so the key is
	// enforced convention, not ad-hoc drift: 22,712 rows / 71 boards / 11 crier
	// id families, one uniform value string (100.0%). It was 320 of the 451
	// validate warnings on that board. Sanctioned on the repo/tick precedent
	// (SCHED-GAP-1572: a census of one project's board can establish a real
	// concept) — the create schema records the date but not its provenance,
	// and no canonical key respells it.
	"created_at_source",
	// work description
	"detail", "description", "source", "type", "acceptance_criteria", "scope_files",
	"worktree", "branch", "sessions",
	// model / worker accounting distinct from the row's primary_* assignment:
	// model_used/provider_used record what ACTUALLY ran, which is why they are
	// sanctioned rather than aliased onto primary_model/primary_provider.
	"model_used", "provider_used", "worker_model", "worker_provider",
	"lines_added_removed", // composite "+523/-43 (13 files)" — no canonical equivalent
	// gates / evaluation beyond guard_result + ci_result
	"judge_verdict", "judge_result", "tier2_verdict", "judge_verdict_artifact",
	"verdict_artifact", "verdict_hash",
	// scheduler / bookkeeping keys the fleet writes around waves and repairs
	"ts", "perpetual", "perpetual_reason", "park_reason", "slot_reused", "slot_note",
	"dup_sim", "dup_note", "board_cleanup", "re_id_from", "repaired_escape",
	"reconciliation", "wave", "waves", "phase", "phases",
	// labels: array-valued free tags, carried by 8 project families. Sanctioned
	// on the census rule (a real concept used by more than one family), NOT
	// because it is convenient — `active` (2 families, true/null) is left OUT
	// for the opposite reason: it may be a dialect of `perpetual`, and resolving
	// that is the owning project's decision, not a rename this canon may guess.
	"labels",
	// Evidence envelopes and ownership keys — sanctioned on the 2026-09-26
	// census (125 boards / 26,088 rows). Each names a concept the create schema
	// has no field for and that more than one project family writes:
	//   - attributes: the de facto evidence envelope on the tools + scheduler
	//     families (124 rows / 2 families, incl. the scheduler's HEALTH/CHARTS/
	//     cadence sub-boards): a JSON object mapping aspect names (tick, worker,
	//     red_commit, green_commit, tier2, gitreins, remote, gates, ci,
	//     live_probe, ...) to provenance strings or nested objects. ~70 distinct
	//     subkeys across rows; the subkey vocabulary is board-local and evolves
	//     per row, which is exactly why it sits behind one container key instead
	//     of exploding the canon.
	//   - assignee: the person or lane that owns the row (104 rows / 4 families:
	//     tools, crier, duckbrain, terminal-jail), distinct from worker (who ran
	//     the task) and from the row's primary_* assignment columns.
	//   - judge: the judge outcome or verdict provenance written as one record
	//     (66 rows / ~10 families: 9router, bunker, tools, duckbrain,
	//     hermes-dagger, siblings). Distinct concept from judge_verdict /
	//     judge_result / tier2_verdict — those are canon already, but rows write
	//     the whole outcome line here (e.g. tier1+tier2 PASS with a verdict path).
	//   - worker: the worker session or model@provider that did the work (14
	//     rows / 4 families: tools, crier, duckbrain, auger), distinct from
	//     worker_model/worker_provider (canon already) and from primary_*.
	//   - evidence: a free-form evidence pointer or note on the row (70 rows /
	//     6 families: bunker, tools, h3, heading, hermes-canopy, hermes-dagger).
	"attributes",
	"assignee",
	"judge",
	"worker",
	"evidence",
	// The latest run bound by create or update; detail.evidence retains history.
	"evidence_run_id",
	// SCHED-GAP-1572 census (2026-10-07, crier board 550 rows; each concept
	// written by more than one family):
	//   - repo: the GitHub "owner/name" slug a CI/integration row targets
	//     (46 rows across CI/INT/E2E/RELEASE/CR families on crier alone —
	//     rows filed against more than one repo need the slug on the row).
	//   - tick: the foreman tick NUMBER that closed the row (5 rows: 3
	//     string "425", 2 numeric 423/424). distinct from completed_tick
	//     (canon already) only in spelling; sanctioned as the measured
	//     family spelling, not aliased — renaming would rewrite history
	//     the fleet quotes in events.
	//   - ch:trace: the traceability trailer row
	//     (row=... spec=... evidence=... witness=... commit=...) carried
	//     by 17 boards fleet-wide; the fleet's provenance convention.
	"repo",
	"tick",
	"ch:trace",
	// BT-104: the scheduler project name a row belongs to or targets.
	// Census (digest board /home/kara/get-h3/digest, 2026-11-22, re-censused
	// 2026-11-24): 113 rows carry `project`, every one the single value
	// "digest" (100.0%), and each drew a permanent canon warning; the pulse
	// board (/home/kara/get-h3/pulse) carries 1 more, so the concept is
	// written by more than one project family — the census rule — and it is
	// growing (49 rows on 2026-11-21). Sanctioned on the SCHED-GAP-1572
	// single-board-census precedent. NOT aliased onto `repo`: repo is the
	// "owner/name" slug a row targets, while project is the scheduler
	// project name the row was filed under — distinct concepts, and the
	// value here is a bare project name, not a slug.
	"project",
	// BT-076: the owner-deferral flag. Written by `create --deferred` and
	// `update --deferred true|false`; a deferred row stays searchable and
	// returnable in every result set but must not inflate the pending /
	// actionable tallies (stats counts it separately). Sanctioned here —
	// not aliased onto blocked/complete — because deferral is its own
	// lifecycle state the status vocabulary has no member for.
	"deferred",
	// DEFER-EVIDENCE: the two keys that make a deferral auditable —
	// defer_reason names WHY the row is parked (required whenever
	// deferred:true is written: create/update refuse the write without
	// one, the same refusal discipline as --status complete without
	// --evidence-run-id), and defer_review_by carries the date the
	// deferral should be re-triaged. Deliberate spelling: NOT
	// "deferred_reason" (that stays unsanctioned drift) — the reason
	// describes the DEFER, so the key names the verb, not the flag.
	"defer_reason",
	"defer_review_by",
	// BT-077: plural work-artifact associations — the multi-value twins of
	// the singular worktree/branch fields. pull_requests holds validated
	// association objects ({number}, {url}, or both — GitHub PR identity,
	// normalized from a bare number or a PR URL); branches and worktrees
	// hold plain non-empty strings. All three are arrays, additive
	// (update merges, never overwrites), and independent of the singular
	// fields, which stay on every row that carries them.
	"pull_requests",
	"branches",
	"worktrees",
	// BT-092: cross-repository initiative locations, stored as ordered
	// REPO:PATH#ANCHOR strings.
	"initiative_refs",
	// BT-093: the singular `initiative` key — the target of the
	// `create --initiative SLUG` / `update --initiative` flag and the
	// grouping key behind `ready`/`initiatives`/`direction` (BT-097).
	// Distinct concept from `initiative_refs` (BT-092): a singular work-
	// direction slug on the row, not a cross-repo location list. Both
	// spellings are canon; neither aliases the other.
	"initiative",
	// The premise probe (census 2026-11-03: 511 rows across 20 project families,
	// dominated by code-factory and its work/review boards). A probe is a shell
	// one-liner that PRINTS evidence for the row's own premise — the thing that
	// turns "the task says X is broken" into "run this and see" — so a foreman can
	// re-derive the premise in seconds instead of trusting the title. Sanctioned
	// rather than aliased onto evidence/detail: `detail` is prose about the work and
	// `evidence` is a pointer to what a CLOSED row proved, while `probe` is an
	// executable assertion that belongs to an OPEN row and is meant to be run again.
	// (Timestamped one-offs like probe_2026_10_31_0144 stay drift: 4 rows each in a
	// single project, which is a worker writing an ad-hoc key, not a convention.)
	"probe",
	// BT-099: the singular `parent` key — the subtask link. One value, a task
	// id on the SAME board: the row it names is the row's parent, and every
	// row carrying parent == <id> is one of that row's children (at most one
	// parent per row, unbounded children). CENSUS-STYLE DECLARATION: no live
	// row carries the key today (census 2026-11-24, 0 rows across the fleet
	// boards sampled), so this is the DECLARED START of the concept, not
	// measured drift — sanctioned before first use so the first subtask write
	// lands clean instead of drawing a permanent canon warning. Write-time
	// validated (self-parent, missing parent, complete parent, cycles) and
	// read-time rolled up (CHILDREN / CHILD DEPS on show; ready withholds a
	// parent whose open children are ready); nothing about children is ever
	// stored on the parent row.
	"parent",
}

// SanctionedTaskRowKeys is the full allowed set: the create schema plus the
// measured extras, deduped and sorted. Computed at init so it cannot drift from
// DefaultTaskRowKeys.
var SanctionedTaskRowKeys = func() []string {
	set := map[string]bool{}
	for _, k := range DefaultTaskRowKeys {
		set[k] = true
	}
	for _, k := range sanctionedExtras {
		set[k] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}()

// TaskKeyAliases maps a non-canonical spelling to its canonical key. These are
// drift the canon does NOT sanction: each respells a key that already exists.
// `boardctl update <id> --normalize` applies them, and REFUSES (never guesses)
// when the canonical key is already present on the row — that would mean
// silently dropping one of two different values.
//
// THE TABLE IS HELD TO EVIDENCE, NOT TO PLAUSIBILITY. Every entry was checked
// against real rows across 57 boards (2026-09-23), and four candidates were
// REMOVED for merging different concepts rather than fixing a spelling:
//   - `commit`: 6 rows carry it, TWO of them also carry `commit_hash` with a
//     DIFFERENT value (commit="afffb64" vs commit_hash="9b4536e") — two
//     different commits, not one misspelled. Renaming it would have rewritten
//     "which commit" on a row that says two things.
//   - `deps`: 7 rows, every value the EMPTY STRING, no `depends_on` anywhere —
//     renaming would put a string where the canon expects a list of ids.
//   - `review_otes`: 2 rows, and it is NOT a typo of `review_notes` — it holds
//     captured cell output as prose while `review_notes` on the same rows holds
//     provenance notes. Different kinds of content behind a similar name.
//   - `review_notes_dupe`: a candidate that turned out to match NO row at all.
//
// They remain reported as drift. A misspelled key that names something the canon
// has no field for needs a human decision, not a rename.
var TaskKeyAliases = map[string]string{
	"why":            "reasoning",
	"acceptance":     "acceptance_criteria",
	"pass_criteria":  "acceptance_criteria",
	"_pass_criteria": "acceptance_criteria", // 222 rows, 0 conflicts, values are pass conditions
	"ac":             "acceptance_criteria",
	"pri":            "priority",
	"cpx":            "complexity",
}

var requiredTaskKeys = func() map[string]bool {
	m := make(map[string]bool, len(RequiredTaskRowKeys))
	for _, k := range RequiredTaskRowKeys {
		m[k] = true
	}
	return m
}()

var sanctionedTaskKeys = func() map[string]bool {
	m := make(map[string]bool, len(SanctionedTaskRowKeys))
	for _, k := range SanctionedTaskRowKeys {
		m[k] = true
	}
	return m
}()

// IsRequiredTaskKey reports whether k is a required task-row key.
func IsRequiredTaskKey(k string) bool { return requiredTaskKeys[k] }

// IsSanctionedTaskKey reports whether k may appear on a task row: a required
// key, a declared optional key, or any `_note` annotation.
func IsSanctionedTaskKey(k string) bool {
	if requiredTaskKeys[k] || sanctionedTaskKeys[k] {
		return true
	}
	return strings.HasSuffix(k, "_note") && len(k) > len("_note")
}

// CanonicalKeyFor returns the canonical spelling for a non-canonical key, or
// ("", false) when the key is not a known alias.
func CanonicalKeyFor(k string) (string, bool) {
	c, ok := TaskKeyAliases[k]
	return c, ok
}

// UnknownTaskKeys returns the row's keys outside the declared canon, sorted.
// A known alias is deliberately still "unknown": it is drift, and it has a
// named repair rather than an exemption.
func UnknownTaskKeys(row *Row) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range row.Keys {
		if seen[k] || IsSanctionedTaskKey(k) {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// KeyDriftSummary aggregates key drift for a board, for the validate summary.
type KeyDriftSummary struct {
	Rows    int            // task rows examined
	Clean   int            // rows whose keys are all canon
	Keys    map[string]int // offending key -> row count
	Fixable int            // rows whose only drift is known aliases
	// FixableWithDrop (BT-111) counts rows plain --normalize REFUSES but
	// `--normalize --drop-conflicting-alias` fully resolves: every offending
	// key is a known alias and at least one alias's canonical target is
	// already present on the row (the dual-key dead-end). Rows plain-fixable
	// are counted in Fixable only — they must not be advertised the stronger
	// remedy, and rows with a non-alias key stay in neither bucket (a human
	// still has to decide what that key is).
	FixableWithDrop int
}

// DriftRows returns the number of rows carrying at least one unknown key.
func (s KeyDriftSummary) DriftRows() int { return s.Rows - s.Clean }

// AddRow folds one row into the summary.
func (s *KeyDriftSummary) AddRow(row *Row) {
	s.Rows++
	unknown := UnknownTaskKeys(row)
	if len(unknown) == 0 {
		s.Clean++
		return
	}
	if s.Keys == nil {
		s.Keys = map[string]int{}
	}
	fixable := true
	// BT-111: a row whose drift includes a dual-key clash (an alias beside
	// its already-present canonical key) is refused by plain --normalize but
	// fully resolved by the --drop-conflicting-alias policy — provided EVERY
	// offending key is a known alias; one non-alias key needs a human and
	// stays out of both buckets.
	dropFixable := true
	for _, k := range unknown {
		s.Keys[k]++
		target, ok := CanonicalKeyFor(k)
		// Not an alias at all, OR the canonical key is already on the row —
		// present even as `null` — in which case RenameKey REFUSES (two values,
		// one slot) and the row needs an explicit update, not a rename. Both
		// cases are excluded here so the summary never advertises a repair that
		// will not happen.
		if !ok {
			fixable = false
			dropFixable = false
			continue
		}
		if row.Has(target) {
			fixable = false
		}
	}
	switch {
	case fixable:
		s.Fixable++
	case dropFixable:
		s.FixableWithDrop++
	}
}

// fixableByAlias reports whether every offending key has a declared canonical
// spelling that --normalize can actually apply: the key must be a known alias
// AND its target must be ABSENT from the row. A target that is present — even as
// `null` — means RenameKey would refuse (two values, one slot), so the row needs
// an explicit update instead and must not be advertised as a mechanical repair.
func fixableByAlias(row *Row, unknown []string) bool {
	for _, k := range unknown {
		target, ok := CanonicalKeyFor(k)
		if !ok || row.Has(target) {
			return false
		}
	}
	return len(unknown) > 0
}

// fixableWithDrop (BT-111) reports whether `--normalize
// --drop-conflicting-alias` fully resolves the row's key drift: every
// offending key must be a known alias (a key with no canonical spelling
// still needs a human decision) and at least one alias's canonical target
// must already be present on the row — otherwise the row is either clean
// drift-free, plain-fixable without the flag, or unfixable by any rename.
func fixableWithDrop(row *Row, unknown []string) bool {
	if len(unknown) == 0 || fixableByAlias(row, unknown) {
		return false
	}
	clash := false
	for _, k := range unknown {
		target, ok := CanonicalKeyFor(k)
		if !ok {
			return false
		}
		if row.Has(target) {
			clash = true
		}
	}
	return clash
}

// RenameKey renames one key IN PLACE, preserving its position in the row so the
// rewritten line differs only in the key spelling (minimal diff, and the value's
// raw bytes are untouched). It refuses on the two cases where a rename would
// destroy information rather than repair drift:
//   - the target key is already present on the row (two values, one slot)
//   - the source key appears more than once (which occurrence moves?)
func (r *Row) RenameKey(oldKey, newKey string) error {
	if oldKey == newKey {
		return nil
	}
	if _, clash := r.Vals[newKey]; clash {
		return fmt.Errorf("key %q already present — refusing to rename %q over it (decide which value survives by hand)", newKey, oldKey)
	}
	idx, count := -1, 0
	for i, k := range r.Keys {
		if k == oldKey {
			count++
			if idx == -1 {
				idx = i
			}
		}
	}
	switch {
	case count == 0:
		return fmt.Errorf("key %q not present on the row", oldKey)
	case count > 1:
		return fmt.Errorf("key %q appears %d times on the row — refusing ambiguous rename", oldKey, count)
	}
	val, ok := r.Vals[oldKey]
	if !ok {
		return fmt.Errorf("key %q is in the row's key order but has no value — refusing to rename a malformed row", oldKey)
	}
	r.Keys[idx] = newKey
	r.Vals[newKey] = val
	delete(r.Vals, oldKey)
	return nil
}

// DropKey (BT-111) removes one key from the row entirely, preserving every
// other key's position and raw value bytes. It is the explicit dual-key
// policy behind `update --normalize --drop-conflicting-alias`: when a row
// carries BOTH a legacy alias and its canonical key, dropping the legacy
// key is the decision a human would otherwise make by hand — the canonical
// key's value is the one that survives. Refusal discipline mirrors
// RenameKey (absent key, duplicated key, malformed row); like RenameKey it
// never mutates on refusal.
func (r *Row) DropKey(key string) error {
	idx, count := -1, 0
	for i, k := range r.Keys {
		if k == key {
			count++
			if idx == -1 {
				idx = i
			}
		}
	}
	switch {
	case count == 0:
		return fmt.Errorf("key %q not present on the row", key)
	case count > 1:
		return fmt.Errorf("key %q appears %d times on the row — refusing ambiguous drop", key, count)
	}
	if _, ok := r.Vals[key]; !ok {
		return fmt.Errorf("key %q is in the row's key order but has no value — refusing to drop from a malformed row", key)
	}
	r.Keys = append(r.Keys[:idx], r.Keys[idx+1:]...)
	delete(r.Vals, key)
	return nil
}

// Summary renders the one-line key-uniformity summary validate prints: the
// number the fleet quotes as proof of zero drift.
func (s KeyDriftSummary) Summary() string {
	head := "key uniformity: " + strconv.Itoa(s.Clean) + "/" + strconv.Itoa(s.Rows) + " rows carry only canon keys"
	if len(s.Keys) == 0 {
		return head + " (0 drift)"
	}
	keys := make([]string, 0, len(s.Keys))
	for k := range s.Keys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"("+strconv.Itoa(s.Keys[k])+")")
	}
	out := head + "; drift " + strconv.Itoa(s.DriftRows()) + " row(s): " + strings.Join(parts, ", ") +
		" — " + strconv.Itoa(s.Fixable) + " fixable by 'boardctl update <id> --normalize'"
	// BT-111: the dual-key dead-end (alias beside its canonical key) is what
	// plain --normalize refuses — the summary must name the exact remedy
	// instead of leaving those rows with none.
	if s.FixableWithDrop > 0 {
		out += "; " + strconv.Itoa(s.FixableWithDrop) + " more by 'boardctl update <id> --normalize --drop-conflicting-alias'" +
			" (drops the legacy alias key; the canonical key's value survives)"
	}
	return out
}
