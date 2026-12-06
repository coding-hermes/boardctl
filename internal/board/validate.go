package board

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Finding is one itemized validate result.
type Finding struct {
	Level string // "error" or "warn"
	Class string // stable machine-readable warning/error class
	Msg   string
}

// IsError reports whether a finding blocks (exit non-zero).
func (f Finding) IsError() bool { return f.Level == "error" }

// Report is the full validate output.
type Report struct {
	Dir      string
	Topology string
	Findings []Finding
	Tasks    int
	Events   int
	Fixtures int
	Header   bool
	// Keys is the BT-056 key-uniformity census (see keys.go). It is always
	// populated, so a clean board can QUOTE "N/N rows carry only canon keys"
	// as evidence of zero drift rather than only the absence of a warning.
	Keys KeyDriftSummary
}

// Add appends a finding.
func (r *Report) Add(level, format string, args ...any) {
	r.Findings = append(r.Findings, Finding{Level: level, Class: "general", Msg: fmt.Sprintf(format, args...)})
}

// AddFinding appends a pre-built finding (used when the Class matters —
// BT-099's parent-cycle family is machine-counted by --fail-on).
func (r *Report) AddFinding(f Finding) {
	r.Findings = append(r.Findings, f)
}

// CountFindingsByClass counts findings of one machine-readable class at the
// given level ("error" or "warn"); "" matches any level.
func (r *Report) CountFindingsByClass(class, level string) int {
	n := 0
	for _, f := range r.Findings {
		if f.Class == class && (level == "" || f.Level == level) {
			n++
		}
	}
	return n
}

// Errors returns the count of error-level findings.
func (r *Report) Errors() int {
	n := 0
	for _, f := range r.Findings {
		if f.IsError() {
			n++
		}
	}
	return n
}

// HasErrors reports whether the board failed validation.
func (r *Report) HasErrors() bool { return r.Errors() > 0 }

// Validate checks a board:
//   - every line of tasks.jsonl / events.jsonl / board.jsonl / fixtures.jsonl parses
//   - task ids are unique (error on duplicate); DF-BOARDCTL-31: a LATER
//     duplicate line that the id-dupe repair closed as superseded (non-empty
//     superseded_by — what `dedupe-board --by-id --apply` and
//     `sweep-status --decide --apply` write) is reported as a RESOLVED
//     duplicate WARNING instead, so a repaired board validates clean; a
//     plain duplicate (no superseded_by) still errors
//   - event ids are ascending with tolerated gaps; duplicate and non-numeric
//     ids are itemized warnings (benign legacy rows exist on live boards)
//   - board.jsonl header (topology A) parses with integer counters
//   - task status: canonical vocabulary {pending,in_progress,review,blocked,
//     complete,failed} passes; a known read alias (BT-025: completed, done,
//     closed, todo, open, in-progress/inprogress/in_progress, reopen/
//     reopened) is a WARNING naming the canonical value — writes still
//     reject aliases, and `boardctl update <id> --normalize` is the
//     sanctioned fix; anything else (retired, wip, malformed junk) is an
//     ERROR
//   - BT-007: guard_result/ci_result values on existing rows are itemized
//     warnings when free-form (legacy prose tolerated, not failed)
//   - BT-007: depends_on ids that reference no task row are itemized warnings
//   - BT-055: a depends_on key holding a NON-ARRAY value (legacy
//     hand-written rows; the write path stores []string) is an itemized
//     warning — the cross-check cannot see through the wrong shape, so the
//     warning says the value was treated as no dependencies, and a
//     reference carried as a bare string additionally warns it was not
//     cross-checked
//   - BT-007: negative header counters are errors
//
// Exit non-zero (HasErrors) with the itemized report on any error.
func (b *Board) Validate() (*Report, error) {
	rep := &Report{Dir: b.Dir, Topology: b.Topology}
	b.validateTasks(rep)
	if err := b.validateEvents(rep); err != nil {
		return nil, err
	}
	// BT-010: the header checks run in BOTH topologies — on topology B the
	// header is line 1 of tasks.jsonl (validateHeader reads it via
	// HeaderRow/headerPathFor), so nothing is downgraded to "not checked".
	if err := b.validateHeader(rep); err != nil {
		return nil, err
	}
	if fp := b.FixturesPath(); fp != "" {
		b.validateFixtures(rep, fp)
	}
	return rep, nil
}

func (b *Board) validateTasks(rep *Report) {
	lines, err := ReadJSONLLines(b.tasksPath)
	if err != nil {
		rep.Add("error", "tasks.jsonl: %v", err)
		return
	}
	seen := map[string]int{}
	depends := map[string][]depRef{} // dependency id -> rows that reference it
	// BT-099: parent-link census for the read-time parent checks below.
	var allRows []*Row
	parentRefs := map[string][]depRef{} // parent id -> rows that reference it
	rows := 0
	// validateTaskRow itemizes one salvageable row (shared by the default
	// and the DF-BOARDCTL-9 tolerant scan).
	validateTaskRow := func(row *Row, idx int) {
		if b.skipTaskLine(lines, idx) {
			return // topology B: line 1 is the header, not a task row
		}
		rows++
		id := row.String("id")
		if id == "" {
			rep.Add("warn", "tasks.jsonl line %d: row has no id", idx+1)
		} else if prev, dup := seen[id]; dup {
			// DF-BOARDCTL-31: a LATER duplicate line that the id-dupe
			// repair closed as superseded (superseded_by naming the kept
			// id — what `dedupe-board --by-id --apply` and
			// `sweep-status --decide --apply` write) is the repair's own
			// OUTPUT, so re-erroring on it makes the repair permanent:
			// every later line it closes still fails validate. The
			// resolved duplicate downgrades to a WARNING that names the
			// kept line; a PLAIN duplicate (no superseded_by) stays an
			// error exactly as before.
			if sup := strings.TrimSpace(row.String("superseded_by")); sup != "" {
				rep.Add("warn", "tasks.jsonl line %d: duplicate task id %q (also line %d) RESOLVED — later line closed as superseded (superseded_by=%q); remove the closed line once its audit event is no longer needed",
					idx+1, id, prev, sup)
			} else {
				rep.Add("error", "tasks.jsonl line %d: duplicate task id %q (also line %d)", idx+1, id, prev)
			}
		} else {
			seen[id] = idx + 1
		}
		st := row.String("status")
		if st == "" {
			rep.Add("warn", "tasks.jsonl line %d (task %s): missing status", idx+1, id)
		} else if canonical, ok, alias := ResolveStatus(st); !ok {
			// BT-025: not canonical and not a known read alias — stay an
			// ERROR. Ambiguous spellings (retired, wip, junk) need a human
			// decision; they are never silently coerced. (closed joined the
			// alias table per DF-BOARDCTL-41.)
			rep.Add("error", "tasks.jsonl line %d (task %s): status %q not in vocabulary {%s} (accepted read aliases: %s)",
				idx+1, id, st, strings.Join(sortedVocab(), ","), strings.Join(sortedAliases(), ", "))
		} else if alias {
			// BT-025: known read alias — downgrade to a WARNING naming the
			// canonical value and the sanctioned fix path. Writes still
			// reject the alias spelling; nothing is auto-fixed on read.
			rep.Add("warn", "tasks.jsonl line %d (task %s): status %q is a read alias for %q — canonicalize with 'boardctl update %s --normalize'",
				idx+1, id, st, canonical, id)
		}
		// BT-007: guard_result/ci_result values already on boards must be
		// in the write vocabulary. The canonical form is upper-cased
		// (PASS/FAIL/SKIP and GREEN/RED/SKIP); case is tolerated on read
		// so a lowercase spelling does not flag. Empty/null (never run)
		// rows are skipped; free-form prose values ARE flagged (warn) —
		// legacy boards carry prose in these columns that predates the
		// vocabulary, and flagging (not failing) is the point.
		//
		// BT-049: the message names the FIELD and that field's OWN
		// vocabulary — a single value sits in exactly one column, so the
		// BT-007 union string made a guard-vocab value in ci_result ("PASS")
		// read as if it were rejected everywhere.
		// SCHED-GAP-1572: the result columns accept a PLAIN vocabulary
		// string ({PASS,FAIL,SKIP} / {GREEN,RED,SKIP}, case-tolerant on
		// read — BT-007/BT-049 semantics, unchanged) OR the structured
		// form {"status":"pass|fail|skip|pending","details":"<prose>"}
		// that legacy free-form values migrate into. Anything else warns
		// with a schema-specific diagnosis. The old code read the value
		// through Row.String, which returns "" for any non-string JSON
		// value — an object silently SKIPPED the check — so the check now
		// reads the raw bytes and classifies the actual stored shape.
		for _, key := range []string{"guard_result", "ci_result"} {
			raw := row.Get(key)
			diag := ClassifyResultValue(key, raw)
			if diag == "absent" || diag == "ok" {
				continue // never-run, canonical string, or valid structured form
			}
			if diag == "free-form string" {
				// Legacy prose: BT-049's per-field message, with the
				// structured form named as the second valid shape.
				rep.Add("warn", "tasks.jsonl line %d (task %s): %s %q is free-form — not in the %s vocabulary %s (valid: that vocabulary or the structured form {\"status\":\"pass|fail|skip|pending\",\"details\":\"<prose>\"}; writes now enforce this; hand-edit the row or rewrite via boardctl update)",
					idx+1, id, key, decodeJSONStringOrEmpty(raw), key, ResultFieldVocabString[key])
				continue
			}
			rep.Add("warn", "tasks.jsonl line %d (task %s): %s fails the result-value schema: %s — valid forms: a plain {PASS,FAIL,SKIP}/{GREEN,RED,SKIP} string or {\"status\":\"pass|fail|skip|pending\",\"details\":\"<prose>\"}",
				idx+1, id, key, diag)
		}
		// BT-048: the priority column has a canonical on-disk vocabulary
		// {P0,P1,P2,P3,P4,P5} (the write path normalizes bare digits and case
		// variants, rejecting the rest, since BT-007), but hand-edited or
		// legacy rows carry other spellings (28 live rows measured
		// 2026-09-22: bare digits, P9, lowercase p2, prose). Unlike the
		// guard/ci checks above, membership is tested on the RAW stored
		// value with NO case/digit tolerance: those spellings are exactly
		// the drift class this warning exists to catch. Empty/absent
		// priority stays silent (no new missing-field class);
		// NormalizePriority only names the canonical form when one exists.
		p := row.String("priority")
		if p != "" && !PriorityVocabulary[p] {
			if canon := NormalizePriority(p); PriorityVocabulary[canon] {
				rep.Add("warn", "tasks.jsonl line %d (task %s): priority %q is not in vocabulary {P0,P1,P2,P3,P4,P5} — canonical form is %q (writes normalize bare 0-5 and case variants; hand-edit the row or rewrite via boardctl update)",
					idx+1, id, p, canon)
			} else {
				rep.Add("warn", "tasks.jsonl line %d (task %s): priority %q is not in vocabulary {P0,P1,P2,P3,P4,P5} (writes reject this value; hand-edit the row or rewrite via boardctl update)",
					idx+1, id, p)
			}
		}
		// BT-060: a title carrying a Pn token that DISAGREES with the row's
		// priority field is a drift tell — the fleet titles rows "[P1] ..."
		// by hand and then re-priorities the row, so the token goes stale.
		// The priority FIELD wins for what the row means (BT-048: it is the
		// machine-read value); the warning only points at the stale token.
		// Rules: exactly one P0-P5 token is searched (the same regex used in
		// the warning text); out-of-vocabulary spellings (P9) are NOT
		// this class — the BT-048 priority check already owns the row's
		// priority drift, and guessing what P9 "should" be would invent a
		// decision. Multiple tokens each get their own warning (a title like
		// "[P2] fix P1 regression" carries two independent tells). No token,
		// no finding; exit stays 0 (warn severity, like every cross-check).
		for _, tok := range TitlePriorityTokens(row.String("title")) {
			if PriorityVocabulary[tok] && tok != p {
				// DF-BOARDCTL-13: update now carries --priority, so the
				// FIELD is the first repair path (no re-file needed);
				// create --force stays as the escape hatch when the row
				// should be re-filed wholesale.
				rep.Add("warn", "tasks.jsonl line %d (task %s): title carries %q but priority is %q — the priority field wins; rewrite the title with 'boardctl update %s --title', or fix the field with 'boardctl update %s --priority <Pn>', or re-file the row with 'boardctl create --id %s --force --priority <Pn>' if it should be re-filed",
					idx+1, id, tok, p, id, id, id)
			}
		}
		// BT-055: the depends_on shape is checked before the cross-check
		// below. rowStringSlice deliberately returns nil for any non-array
		// value, which made a malformed shape (legacy/hand-written rows:
		// the write path stores []string, so boardctl itself can never
		// emit one) read as "no dependencies" — and a real reference in
		// the wrong shape then escaped the dangling-id warning entirely.
		// The shape problem is itemized here (WARN: existing boards with
		// legacy rows must stay exit-0), and a non-empty string value
		// additionally warns that the reference it may carry was NOT
		// cross-checked. Absent keys and null stay silent (no-dependencies
		// is the write path's own neutral spelling for unset).
		if raw := row.Get("depends_on"); raw != nil {
			if kind := jsonKindName(raw); kind != "" && kind != "array" {
				rep.Add("warn", "tasks.jsonl line %d (task %s): depends_on is not an array (%s) — treated as no dependencies",
					idx+1, id, kind)
				if kind == "string" {
					if s, ok := decodeJSONString(raw); ok && strings.TrimSpace(s) != "" {
						rep.Add("warn", "tasks.jsonl line %d (task %s): depends_on value %q looks like a reference but is not an array element — it was not cross-checked against task ids",
							idx+1, id, s)
					}
				}
			}
		}
		// BT-007: collect depends_on for the existence cross-check below.
		for _, dep := range rowStringSlice(row, "depends_on") {
			depends[dep] = append(depends[dep], depRef{line: idx + 1, id: id})
		}
		// BT-099: collect the parent link for the existence / completeness /
		// cycle cross-checks below (single-valued; a malformed shape reads
		// as no parent, exactly like a malformed depends_on above).
		allRows = append(allRows, row)
		if pid := RowParentID(row); pid != "" {
			parentRefs[pid] = append(parentRefs[pid], depRef{line: idx + 1, id: id})
		}
		// BT-076: the deferred flag is boolean on every row boardctl
		// writes (create --deferred / update --deferred). Hand-edited or
		// legacy rows may carry another shape; like the priority and
		// depends_on checks above this is an itemized WARNING, not a
		// failure — the row's meaning is unaffected (RowIsDeferred reads
		// any non-true value as NOT deferred), so flagging (not failing)
		// keeps live boards at exit 0 while the drift stays visible.
		// Absent stays silent: rows without the key are not deferred by
		// definition.
		if raw := row.Get("deferred"); raw != nil {
			trimmed := bytes.TrimSpace(raw)
			if !bytes.Equal(trimmed, []byte("true")) && !bytes.Equal(trimmed, []byte("false")) &&
				!bytes.Equal(trimmed, []byte("null")) {
				rep.Add("warn", "tasks.jsonl line %d (task %s): deferred is not a boolean (%s) — treated as not deferred (writes store true/false; hand-edit the row or rewrite via boardctl update)",
					idx+1, id, jsonKindName(raw))
			}
			// DEFER-EVIDENCE: a deferred row with no defer_reason is an
			// unauditable deferral — the next tick can only re-derive why it
			// was parked. Writes refuse this shape; a hand-edited or legacy
			// row gets the itemized WARNING (same policy as the boolean check
			// above) so live boards stay exit-0 while the debt stays visible.
			if raw != nil && RowIsDeferred(row) &&
				(row.Get("defer_reason") == nil || len(bytes.TrimSpace(row.Get("defer_reason"))) == 0) {
				rep.Add("warn", "tasks.jsonl line %d (task %s): deferred row carries no defer_reason — re-point it via boardctl update <id> --defer-reason R (or un-defer with --deferred false)",
					idx+1, id)
			}
		}
		// DEFER-EVIDENCE: legacy audit fields on an actionable row are
		// misleading; warn without making old boards fail validation.
		if !RowIsDeferred(row) && (row.Has("defer_reason") || row.Has("defer_review_by")) {
			rep.Add("warn", "tasks.jsonl line %d (task %s): non-deferred row carries defer_reason or defer_review_by — defer the row or remove the stale fields", idx+1, id)
		}
		// BT-077: the plural association dimensions. The write paths
		// (create/update) validate every element before anything lands,
		// so a malformed element on a row is hand-edited or legacy drift
		// — an itemized WARNING per offending element, not a failure,
		// for the same reason the deferred/depends_on/priority checks
		// above warn: live boards must stay exit-0 while the drift is
		// visible and repairable. The row reads malformed elements as
		// "not present in that dimension" (AssociationElems skips them);
		// a NON-ARRAY dimension value warns it was treated as no
		// associations. Canonical rows (all elements validate, correct
		// array shape) stay silent.
		for _, dim := range AssociationKeys {
			raw := row.Get(dim)
			if raw == nil {
				continue
			}
			if kind := jsonKindName(raw); kind != "array" {
				rep.Add("warn", "tasks.jsonl line %d (task %s): %s is not an array (%s) — treated as no associations (writes store an array of validated elements)",
					idx+1, id, dim, kind)
				continue
			}
			if _, ok := AssociationElems(row, dim); !ok {
				bad := AssociationBadIndex(row, dim)
				rep.Add("warn", "tasks.jsonl line %d (task %s): %s element [%d] fails the association schema — pull_requests elements must be a GitHub PR URL or a bare PR number (normalized to {\"number\"[,\"url\"]}); branches/worktrees elements must be non-empty strings; the malformed element is treated as absent (hand-edit the row or rewrite via boardctl update)",
					idx+1, id, dim, bad)
			}
		}
		if reg, err := LoadTicketTypes(b.Dir); err == nil && reg.Present {
			ids := map[string]bool{}
			for known := range seen {
				ids[known] = true
			}
			rep.Findings = append(rep.Findings, reg.ValidateRow(row, ids)...)
			for _, warning := range reg.Warnings {
				rep.Add("warn", "%s", warning)
			}
		}
		// BT-092: hand-edited initiative refs are warnings, not validation errors;
		// legacy boards remain readable while malformed locations are visible.
		if raw := row.Get(InitiativeRefsKey); raw != nil {
			if jsonKindName(raw) != "array" {
				rep.Add("warn", "tasks.jsonl line %d (task %s): %s is not an array of REPO:PATH#ANCHOR refs", idx+1, id, InitiativeRefsKey)
			} else {
				var refs []string
				if err := json.Unmarshal(raw, &refs); err != nil {
					rep.Add("warn", "tasks.jsonl line %d (task %s): %s is not an array of strings: %v", idx+1, id, InitiativeRefsKey, err)
				} else {
					for _, ref := range refs {
						if err := ValidateInitiativeRef(ref); err != nil {
							rep.Add("warn", "tasks.jsonl line %d (task %s): %s ref %q is invalid: %v", idx+1, id, InitiativeRefsKey, ref, err)
						}
					}
				}
			}
		}
		// DF-BOARDCTL-27: the report parser (internal/render load.go buildTaskRec)
		// excludes rows from time-based metrics when created_at/completed_at (and
		// the other task timestamp fields) are absent, null, non-string, empty,
		// or unparseable under its grammar — the repo's own board carried a
		// double-dash created_at dialect and rows with no created_at that validate
		// passed silently while the report flagged them. TimestampFieldFindings
		// applies the SAME grammar AND the same exclusion rules here (one
		// warning per field that excludes the row) so the integrity surfaces
		// agree; exit stays 0 (warn, like every cross-check).
		for _, tf := range TimestampFieldFindings(row) {
			rep.Add("warn", "tasks.jsonl line %d (task %s): %s %s — the report parser excludes this row from time-based metrics; %s",
				idx+1, id, tf.Field, tf.Detail, TimestampFieldFixHint(id, tf.Field))
		}
		// BT-056: the row's KEY SET must stay inside the declared canon
		// (keys.go). Until this check existed, "the row parsed" was the only
		// shape test, so the fleet drifted to ~230 distinct keys — one-key
		// dialects, composite squatters and typos — with nothing reporting
		// it. A known alias still counts as drift here: it has a named
		// repair (`update --normalize`), not an exemption.
		rep.Keys.AddRow(row)
		if unknown := UnknownTaskKeys(row); len(unknown) > 0 {
			who := "task " + id
			if id == "" {
				who = "row"
			}
			fix := ""
			if fixableByAlias(row, unknown) {
				fix = " — fixable with 'boardctl update " + id + " --normalize'"
			} else if fixableWithDrop(row, unknown) {
				// BT-111: the dual-key dead-end — plain --normalize refuses
				// this row (alias beside its canonical key), so the warn
				// must name the remedy that actually works instead of none.
				fix = " — fixable with 'boardctl update " + id + " --normalize --drop-conflicting-alias'" +
					" (drops the legacy alias key; the canonical key's value survives)"
			}
			rep.Add("warn", "tasks.jsonl line %d (%s): key(s) {%s} outside the declared canon%s",
				idx+1, who, strings.Join(unknown, ", "), fix)
		}
	}
	if b.SkipBad {
		// DF-BOARDCTL-9: the tolerant pass keeps validating the salvageable
		// rows; every skipped line rides the board's evidence list and is
		// itemized below as an error finding, so a degraded board still
		// reports FAIL with the evidence of WHAT is broken — while the
		// surviving rows are listed and counted.
		b.iterParsedTolerant(lines, b.tasksPath, func(row *Row, idx int, _ []byte) error {
			validateTaskRow(row, idx)
			return nil
		})
	} else {
		ierr := IterParsed(lines, func(row *Row, idx int, _ []byte) error {
			validateTaskRow(row, idx)
			return nil
		})
		if ierr != nil {
			rep.Add("error", "tasks.jsonl: %v", ierr)
		}
	}
	for _, s := range b.SkippedLines() {
		if s.Path == b.tasksPath {
			rep.Add("error", "tasks.jsonl line %d: SKIPPED unparseable row — %s (salvage with 'boardctl validate --repair'; reads need --skip-bad-lines)", s.Line, s.Err)
		}
	}
	// BT-007: dependency ids must exist in tasks.jsonl (WARN, per the board
	// wording "validate depends_on ids exist (warn)") — legacy boards carry
	// dangling refs that a read-only check must surface but not fail on.
	for _, dep := range SortedKeys(depends) {
		if _, ok := seen[dep]; !ok {
			for _, ref := range depends[dep] {
				rep.Add("warn", "tasks.jsonl line %d (task %s): depends_on references nonexistent task id %q",
					ref.line, ref.id, dep)
			}
		}
	}
	// BT-099: the parent-link family — dangling parent, complete-parent
	// violation, and parent cycles are ERRORS naming the ids (a row can only
	// get here by hand-editing: the write paths refuse every one of these
	// shapes). Findings carry Class "parent-cycle" / "dangling-parent" /
	// "complete-parent" so `--fail-on parent-cycle` can promote the cycle
	// class the way --fail-on dangling-dep promotes its family.
	statusBy := map[string]string{}
	for _, row := range allRows {
		statusBy[row.String("id")] = NormalizeStatus(row.String("status"))
	}
	for _, pid := range SortedKeys(parentRefs) {
		if _, ok := seen[pid]; !ok {
			for _, ref := range parentRefs[pid] {
				rep.AddFinding(Finding{Level: "error", Class: "dangling-parent",
					Msg: fmt.Sprintf("tasks.jsonl line %d (task %s): parent references nonexistent task id %q", ref.line, ref.id, pid)})
			}
			continue
		}
		if st := statusBy[pid]; st == "complete" || st == "failed" {
			for _, ref := range parentRefs[pid] {
				rep.AddFinding(Finding{Level: "error", Class: "complete-parent",
					Msg: fmt.Sprintf("tasks.jsonl line %d (task %s): parent %q is %s — open rows only", ref.line, ref.id, pid, st)})
			}
		}
	}
	for _, cycle := range ParentCycles(allRows) {
		rep.AddFinding(Finding{Level: "error", Class: "parent-cycle",
			Msg: fmt.Sprintf("parent cycle detected: %s — every row in the cycle is unresolvable (fix by clearing one parent with 'boardctl update <id> --parent \"\"')", strings.Join(cycle, " -> "))})
	}
	rep.Tasks = rows
}

// DanglingDepMsg is the exact substring of the dangling-depends_on warning
// class. BT-054-R: the pre-commit hook needs a stable text anchor to promote
// this one warning class to a blocker (via `boardctl validate --fail-on
// dangling-dep`) without re-parsing the report; the wording above stays
// byte-identical so existing tests pinning the message keep passing.
const DanglingDepMsg = "depends_on references nonexistent task id"

// CountDanglingDepWarns returns the number of dangling depends_on warnings in
// a validate report — the exact class --fail-on dangling-dep promotes.
func (r *Report) CountDanglingDepWarns() int {
	n := 0
	for _, f := range r.Findings {
		if f.Level == "warn" && strings.Contains(f.Msg, DanglingDepMsg) {
			n++
		}
	}
	return n
}

// depRef records which row references a depends_on id (for itemized findings).
type depRef struct {
	line int
	id   string
}

// rowStringSlice returns the string elements of an array-valued key (e.g.
// depends_on). Non-array / malformed values yield nil.
func rowStringSlice(row *Row, key string) []string {
	raw := row.Get(key)
	if raw == nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, e := range arr {
		if s, ok := e.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// jsonKindName names the JSON kind of a stored field value — "array",
// "string", "number", "boolean", "object", "null", or "" when the bytes are
// not a complete JSON value (the field never parsed cleanly). Used by the
// BT-055 depends_on shape warning to describe what is actually stored.
func jsonKindName(raw []byte) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return ""
	}
	switch v.(type) {
	case []any:
		return "array"
	case string:
		return "string"
	case json.Number:
		return "number"
	case bool:
		return "boolean"
	case map[string]any:
		return "object"
	case nil:
		return "null"
	default:
		return ""
	}
}

// decodeJSONString decodes a stored field value as a JSON string, reporting
// ok=false for anything else (BT-055: only the string kind needs its content
// named in the not-cross-checked warning).
func decodeJSONString(raw []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var s string
	if err := dec.Decode(&s); err != nil {
		return "", false
	}
	return s, true
}

// titlePriorityToken matches a P0-P5 token standing ALONE in a title: the
// letter P (any case — the drift class includes hand-typed "[p1]") preceded
// by the start of the string or a non-alphanumeric character, followed by a
// single digit 0-5, followed by the end of the string or a non-alphanumeric
// character. "P1" inside "P10" or "API2" does not match (the digit and the
// leading letter are part of a larger token); "[P1]" and "P1:" and "p1 " do.
var titlePriorityToken = regexp.MustCompile(`(^|[^A-Za-z0-9])([Pp][0-5])([^A-Za-z0-9]|$)`)

// TitlePriorityTokens returns the priority tokens a title carries, in
// order of appearance (BT-060's title-priority cross-check). Multiple
// tokens each yield an entry — "[P1] a (P2) b" and the adjacent form
// "P1 P2" both yield two tokens, each an independent drift tell when it
// disagrees with the row's priority field. The scan restarts at the end
// of the TOKEN, not the end of the whole match: RE2 has no lookahead, so
// the boundary character after a token must stay consumable as the START
// boundary of the next one.
func TitlePriorityTokens(title string) []string {
	var out []string
	pos := 0
	for pos <= len(title) {
		loc := titlePriorityToken.FindStringSubmatchIndex(title[pos:])
		if loc == nil {
			break
		}
		tokStart, tokEnd := pos+loc[4], pos+loc[5]
		out = append(out, strings.ToUpper(title[tokStart:tokEnd]))
		if tokEnd <= pos { // cannot happen ([Pp][0-3] is 2 bytes); guard anyway
			break
		}
		pos = tokEnd
	}
	return out
}

// validateEvents parses events.jsonl: parse errors are errors; numeric ids
// must ascend with tolerated gaps (duplicates and non-numeric/missing ids are
// itemized warnings — live boards carry benign legacy rows of both kinds).
//
// QA-BOARDCTL-007: --skip-bad-lines now covers events.jsonl the way it covers
// tasks.jsonl (DF-BOARDCTL-9) and the way `show --events --skip-bad-lines`
// already degraded events: the tolerant pass keeps validating every event
// line that parses, and each unparseable line is itemized as an error finding
// naming events.jsonl and its 1-based line. The command still fails (the
// skipped line is an error finding) and the SKIPPED-LINES evidence block
// still rides stderr — degraded with evidence, never silent, never clean.
// Without the flag the fail-closed scan is byte-identical to before.
func (b *Board) validateEvents(rep *Report) error {
	lines, err := ReadJSONLLines(b.eventsPath)
	if err != nil {
		rep.Add("error", "events.jsonl: %v", err)
		return nil
	}
	var lastID int64
	haveLast := false
	seen := map[int64]int{}
	count := 0
	// validateEventRow itemizes one salvageable event row (shared by the
	// default and the QA-BOARDCTL-007 tolerant scan).
	validateEventRow := func(row *Row, idx int) {
		count++
		id, isInt := row.Int("id")
		switch {
		case !row.Has("id"):
			rep.Add("warn", "events.jsonl line %d: event has no id field (legacy shape tolerated)", idx+1)
		case !isInt:
			rep.Add("warn", "events.jsonl line %d: event id %q is not a JSON number (legacy shape tolerated)", idx+1, row.String("id"))
		default:
			if prev, dup := seen[id]; dup {
				rep.Add("warn", "events.jsonl line %d: duplicate event id %d (also line %d) — benign legacy duplicates exist on live boards", idx+1, id, prev)
				return // duplicates are warned, not ordering errors
			}
			seen[id] = idx + 1
			if haveLast && id < lastID {
				rep.Add("error", "events.jsonl line %d: event id %d descends below earlier id %d (ids must ascend; gaps tolerated)", idx+1, id, lastID)
			}
			if id > lastID {
				lastID = id
				haveLast = true
			}
		}
	}
	if b.SkipBad {
		// QA-BOARDCTL-007: the tolerant scan keeps validating every event
		// row that parses; each unparseable line rides the board's
		// skipped-line evidence and is itemized below as an error finding,
		// matching the tasks.jsonl path (DF-BOARDCTL-9).
		b.iterParsedTolerant(lines, b.eventsPath, func(row *Row, idx int, _ []byte) error {
			validateEventRow(row, idx)
			return nil
		})
	} else {
		ierr := IterParsed(lines, func(row *Row, idx int, _ []byte) error {
			validateEventRow(row, idx)
			return nil
		})
		if ierr != nil {
			rep.Add("error", "events.jsonl: %v", ierr)
		}
	}
	for _, s := range b.SkippedLines() {
		if s.Path == b.eventsPath {
			rep.Add("error", "events.jsonl line %d: SKIPPED unparseable event — %s (reads need --skip-bad-lines)", s.Line, s.Err)
		}
	}
	rep.Events = count
	return nil
}

// validateHeader checks the board header: integer, non-negative tick
// counters, an integer-or-null cooldown_s, and project/namespace identity.
// Works in BOTH topologies (BT-010): the header is read via headerPathFor —
// board.jsonl line 1 on topology A, tasks.jsonl line 1 on topology B — with
// findings worded for whichever file carries it.
//
// BT-037: a HEADERLESS board (no board.jsonl, tasks.jsonl line 1 is an
// ordinary task row) has no header to check. Reading that task row as if it
// were a header invented three false "not an integer counter" errors on a
// clean board, so the counter checks are skipped with ONE informational line
// instead.
func (b *Board) validateHeader(rep *Report) error {
	if !b.HasHeader() {
		rep.Add("warn", "headerless board (no board.jsonl): tasks.jsonl line 1 is a task row, not board metadata — no header to validate; header counter checks skipped")
		return nil
	}
	headerPath := b.headerPathFor()
	name := filepath.Base(headerPath)
	lines, err := ReadJSONLLines(headerPath)
	if err != nil {
		rep.Add("error", "%s: %v", name, err)
		return nil
	}
	rep.Header = true
	if len(lines) == 0 || len(bytes.TrimSpace(lines[0])) == 0 {
		rep.Add("error", "%s: empty — a header row is required on line 1", name)
		return nil
	}
	row, err := ParseRow(bytes.TrimSpace(lines[0]))
	if err != nil {
		rep.Add("error", "%s line 1: %v", name, err)
		return nil
	}
	for _, k := range []string{"version", "ticks_total", "ticks_idle"} {
		if v, ok := row.Int(k); !ok {
			rep.Add("error", "%s header: %s is not an integer counter", name, k)
		} else if v < 0 {
			// BT-007: counters are non-negative by definition — a
			// negative header counter is junk, not a tick count.
			rep.Add("error", "%s header: %s is negative (%d) — counters must be >= 0", name, k, v)
		}
	}
	if _, ok := row.Int("cooldown_s"); !ok {
		if raw := row.Get("cooldown_s"); raw != nil && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			rep.Add("error", "%s header: cooldown_s is not an integer (or null)", name)
		}
	}
	for _, k := range []string{"project", "namespace"} {
		if row.String(k) == "" {
			rep.Add("warn", "%s header: missing %s", name, k)
		}
	}
	// Topology A pins the header to board.jsonl line 1: extra content after
	// it is a shape violation. On topology B the header lives on line 1 of
	// tasks.jsonl (task rows legitimately follow it) and board.jsonl does
	// not exist, so there is nothing extra to flag.
	if b.IsTopologyA() && len(lines) > 1 {
		n := 0
		for _, l := range lines[1:] {
			if len(bytes.TrimSpace(l)) > 0 {
				n++
			}
		}
		if n > 0 {
			rep.Add("warn", "board.jsonl: %d extra non-empty line(s) after line 1 (header must be line 1)", n)
		}
	}
	return nil
}

func (b *Board) validateFixtures(rep *Report, path string) {
	lines, err := ReadJSONLLines(path)
	if err != nil {
		rep.Add("error", "fixtures.jsonl: %v", err)
		return
	}
	seen := map[string]int{}
	count := 0
	ierr := IterParsed(lines, func(row *Row, idx int, _ []byte) error {
		count++
		id := row.String("id")
		if id == "" {
			rep.Add("warn", "fixtures.jsonl line %d: fixture row has no id", idx+1)
			return nil
		}
		if prev, dup := seen[id]; dup {
			rep.Add("error", "fixtures.jsonl line %d: duplicate fixture id %q (also line %d)", idx+1, id, prev)
		} else {
			seen[id] = idx + 1
		}
		return nil
	})
	if ierr != nil {
		rep.Add("error", "fixtures.jsonl: %v", ierr)
	}
	rep.Fixtures = count
}

func sortedVocab() []string {
	out := make([]string, 0, len(StatusVocabulary))
	for k := range StatusVocabulary {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sortedAliases renders the read-alias table deterministically (as
// "alias->canonical" pairs) for validate's unknown-status error message.
func sortedAliases() []string {
	out := make([]string, 0, len(StatusAliases))
	for alias, canonical := range StatusAliases {
		out = append(out, alias+"->"+canonical)
	}
	sort.Strings(out)
	return out
}

// RenderText renders the itemized report.
func (r *Report) RenderText() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "board: %s (topology %s)\n", r.Dir, r.Topology)
	fmt.Fprintf(&sb, "rows: %d tasks, %d events, %d fixtures%s\n", r.Tasks, r.Events, r.Fixtures, headerNote(r.Header))
	fmt.Fprintf(&sb, "%s\n", r.Keys.Summary())
	for _, f := range r.Findings {
		fmt.Fprintf(&sb, "[%s] %s\n", f.Level, f.Msg)
	}
	if r.HasErrors() {
		fmt.Fprintf(&sb, "RESULT: FAIL (%d error(s), %d warning(s))\n", r.Errors(), len(r.Findings)-r.Errors())
	} else {
		fmt.Fprintf(&sb, "RESULT: OK (%d warning(s))\n", len(r.Findings))
	}
	return sb.String()
}

func headerNote(has bool) string {
	if has {
		return ", header parsed"
	}
	return ""
}
