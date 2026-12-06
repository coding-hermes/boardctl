package board

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

// ErrDuplicateTaskID is returned by Create when the id already exists.
type ErrDuplicateTaskID struct{ ID string }

func (e *ErrDuplicateTaskID) Error() string {
	return fmt.Sprintf("task id %q already exists in tasks.jsonl — create aborted", e.ID)
}

// ErrDuplicateFinding is returned by Create when the incoming row is the same
// FINDING as an already-open row (SG-126). The id is fresh and the title may be
// a recycled or suffix-variant spelling, which is exactly how QA/dogfood lanes
// used to grow the board 3-8x; the normalized fingerprint (title + reasoning)
// is what decides. Callers distinguish it from ErrDuplicateTaskID: a duplicate
// id is a key clash, a duplicate finding is a re-detection that belongs on the
// existing row as evidence. --force files the variant deliberately.
type ErrDuplicateFinding struct {
	ID          string // id the caller attempted to create
	ExistingID  string // open row that already carries this fingerprint
	Fingerprint string
}

func (e *ErrDuplicateFinding) Error() string {
	return fmt.Sprintf("DUPLICATE-SUPPRESSED: %s matches fingerprint %s — the finding is already open (normalized title+reasoning match); evidence the existing row instead of refiling it, or pass --force to file it as a variant", e.ExistingID, e.Fingerprint)
}

// duplicateEvidenceDetail is the payload of the task_evidence event a
// suppressed create writes. It is the durable record of the suppression: the
// board gains an audit line, never another row.
type duplicateEvidenceDetail struct {
	ExistingTaskID string         `json:"existing_task_id"`
	NewIDAttempted string         `json:"new_id_attempted"`
	Fingerprint    string         `json:"fingerprint"`
	Evidence       *EvidenceEntry `json:"evidence,omitempty"`
}

func vocabList() string {
	var ks []string
	for k := range StatusVocabulary {
		ks = append(ks, k)
	}
	return strings.Join(ks, ",")
}

// sortedEventVocab renders EventTypeVocabulary deterministically for error
// messages.
func sortedEventVocab() string {
	out := make([]string, 0, len(EventTypeVocabulary))
	for k := range EventTypeVocabulary {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// DefaultTaskRowKeys is the built-in default task schema used when creating
// a task on an EMPTY tasks.jsonl (the freshly initialized state `init`
// produces): the standard fields the fleet's own board writes, in fleet
// order. Values come from neutralValue + the create overrides; every key is
// present so the first row doubles as the mirror template for the second.
var DefaultTaskRowKeys = []string{
	"id", "title", "status", "priority", "complexity",
	"depends_on", "blocks",
	"primary_model", "primary_provider", "fallback_model", "fallback_provider",
	"reasoning", "capability_tags",
	"worker_status", "dispatched_at", "completed_at",
	"attempts", "exit_code", "commit_hash",
	"files_changed", "lines_added", "lines_removed",
	"guard_result", "ci_result",
	"worker_summary", "foreman_note", "blocked_reason", "review_notes",
	"created_at", "updated_at", "blocked_since",
}

// rawLastLine returns the last non-empty line of a JSONL file ("" if none).
func rawLastLine(path string) []byte {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := bytes.Split(content, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if len(bytes.TrimSpace(lines[i])) > 0 {
			return lines[i]
		}
	}
	return nil
}

// ensureTrailingNewline guarantees the file ends with '\n' before an append.
//
// Without it, appending onto a file whose last line has no newline GLUES the new row
// onto the previous one: both rows then live on one line, every line-based reader sees
// a single malformed row ("Extra data" from any JSON parser), and both ids disappear.
// Observed live on a real board whose last row was the only line lacking a terminator.
func ensureTrailingNewline(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // O_CREATE handles it; an absent file has no last line
		}
		return err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return nil
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, st.Size()-1); err != nil {
		return err
	}
	if last[0] == '\n' {
		return nil
	}
	af, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	// Write side: the Close flushes any residual buffering — surface it.
	_, err = af.Write([]byte("\n"))
	if cerr := af.Close(); err == nil {
		err = cerr
	}
	return err
}

// appendBytes appends with O_APPEND semantics — never rewrites the file.
//
// GR-150: the payload is checked BEFORE anything is written, so the append
// primitives cannot be the way a fused record enters the board. The payload
// must be exactly one JSON object terminated by exactly one newline: a payload
// carrying two objects, a missing terminator (which would glue this record
// onto the previous line), a double terminator (a stray blank line), or
// non-JSON bytes is refused loudly.
func appendBytes(path string, data []byte) error {
	if err := checkAppendPayload(data); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if err := ensureTrailingNewline(path); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	// Write side: the Close flushes any residual buffering — surface it.
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// checkAppendPayload enforces the one-object-per-line + single-final-newline
// shape on a payload about to be appended to a board file.
func checkAppendPayload(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("refusing to append an empty payload")
	}
	if !bytes.HasSuffix(data, []byte("\n")) {
		return fmt.Errorf("refusing to append %d byte(s) with no newline terminator — the record would fuse onto the previous line (%s)",
			len(data), oneObjectPerLineHint)
	}
	body := data[:len(data)-1]
	if bytes.HasSuffix(body, []byte("\n")) {
		return fmt.Errorf("refusing to append a payload with more than one trailing newline (%s)", oneObjectPerLineHint)
	}
	if bytes.ContainsAny(body, "\n\r") {
		return fmt.Errorf("refusing to append a payload spanning more than one physical line (%s)", oneObjectPerLineHint)
	}
	if bytes.TrimSpace(body) == nil {
		return fmt.Errorf("refusing to append a blank line (%s)", oneObjectPerLineHint)
	}
	if _, err := ParseRow(body); err != nil {
		return fmt.Errorf("refusing to append a malformed row (%s): %v", oneObjectPerLineHint, err)
	}
	return nil
}

// atomicRewrite replaces file content via a same-directory temp file + rename.
// Callers must verify untouched content beforehand.
func atomicRewrite(path string, content []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".boardctl-rewrite-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// TaskRowSpec carries the user-supplied create fields.
type TaskRowSpec struct {
	ID             string
	Title          string
	Type           string
	Metadata       map[string]string
	HasType        bool
	Status         string
	Priority       string
	Complexity     *int64
	DependsOn      []string
	HasDependsOn   bool
	Reasoning      string
	CapabilityTags []string
	HasTags        bool
	Force          bool // BT-023: bypass the fleet task-id format check
	// SG-126/BT-82: evidence identity. tree_fp is a GitReins tree digest,
	// distinct from the finding fingerprint used by dedupe.
	EvidenceRunID        string
	EvidenceFingerprint  string
	EvidenceArtifacts    []string
	HasEvidenceArtifacts bool

	// BT-037: first-class build-location + session audit fields.
	//
	//   worktree — absolute path of the git worktree the task was built in
	//   branch   — that worktree's git branch (e.g. wt/cht-031)
	//   sessions — JSON ARRAY of Hermes session ids that worked this row
	//
	// nil means "the caller did not supply this" and NO key is written: a row
	// built in the main checkout carries no worktree/branch at all, and a row
	// whose runs were never recorded carries no sessions array. A non-nil
	// pointer is authoritative and IS written (appended at the end of the
	// row's key order when the mirrored schema lacks the key, which is what
	// Row.SetRaw already does), even when it holds an empty string — the CLI
	// never produces such a pointer, since an unset flag yields nil.
	Worktree *string
	Branch   *string
	Sessions *[]string

	// BT-076: owner-deferral flag, same nil-untouched discipline as the
	// fields above. nil (flag omitted) writes NO deferred key at all — a
	// row without the key is not deferred by definition. On create a
	// non-nil pointer is authoritative and IS written, including false
	// (a fresh row may name its own not-deferred state); on update an
	// explicit false REMOVES the key entirely (DF-BOARDCTL-29), so the
	// un-deferred row is byte-identical to a never-deferred one apart
	// apart from updated_at.
	Deferred *bool

	// DEFER-EVIDENCE (create-path): the deferral's audit keys, same
	// nil-untouched discipline — nil (flag omitted) writes NO key. A
	// create that defers the row WITHOUT a reason is REFUSED with nothing
	// written, the same refusal shape as --status complete without
	// --evidence-run-id. defer_review_by is optional (an ISO date by
	// convention).
	DeferReason   *string
	DeferReviewBy *string

	// INITIATIVE — the grouping key that makes "scoop the work for one
	// initiative" a query instead of a title grep.
	//
	// A board is already a PROJECT (its tasks.jsonl lives in that repo);
	// an initiative is the sub-program INSIDE it that several rows belong
	// to ("lane-hooks", "xml-spec-graph", "remote-dispatch"). Without this
	// key the only grouping a caller can express is the id prefix, which is
	// a naming convention rather than data — SCHED-GAP-16964 and
	// SCHED-GAP-1718 are the same initiative and nothing on either row
	// says so.
	//
	// Same nil discipline as Deferred/Worktree: nil (flag omitted) writes
	// NO key, so existing rows and existing callers are untouched. On
	// update an explicit empty string removes the key, returning the row to
	// the exact key shape it had before it was ever scoped.
	Initiative *string

	// CF-530: delivery routing hints — where closeout evidence for this row
	// should be delivered in chat (e.g. "telegram:-1003310984808:196286") and
	// how (link = report URL only, full = full report body). Same
	// nil-untouched discipline as AcceptanceCriteria/Initiative: nil (flag
	// omitted) writes NO key at all and the keys are NEVER neutral-mirrored
	// from the preceding row, so a board whose rows carry delivery targets
	// cannot stamp a placeholder onto a row created without them. The board
	// stays platform-agnostic — these are routing hints, not a delivery
	// engine; boardctl never sends chat messages itself.
	Deliver     *string
	DeliverMode *string

	// DF-BOARDCTL-50: the row's acceptance criteria — the field every fleet
	// foreman requires before it will dispatch a row, which until now had NO
	// sanctioned write path (create could not author it at all, so every lane
	// hand-edited tasks.jsonl line-wise in raw JSON — the exact bypass that
	// produces duplicate-id corruption). Same nil-untouched discipline as the
	// fields above: nil (flag omitted) writes NO acceptance_criteria key at
	// all, and — like Deferred — the key is NEVER neutral-mirrored from the
	// preceding row, so a board whose rows carry criteria cannot stamp a
	// null placeholder onto a row that was created without them. A non-nil
	// pointer is authoritative and IS written; the value is free text and
	// rides the row's own serializer, so multi-line criteria (one string,
	// embedded newlines) land as ONE physical JSONL line with the newlines
	// JSON-escaped, byte-exact as value content.
	AcceptanceCriteria *string

	// BT-077: plural work-artifact associations — the raw CLI string for
	// ONE element of ONE dimension (nil = flag absent, nothing written;
	// the singular worktree/branch fields and sessions above are never
	// touched by these). The value is validated at the create call site
	// via ValidateAssociationValue before Create runs, so a malformed
	// element (a non-GitHub PR URL, "bad id!", an empty branch) aborts
	// the whole create with nothing written. A dimension may be named
	// several times (--pull-request 21 --pull-request 22): every flag
	// occurrence appends one element to that dimension's array in CLI
	// order. AssocDim names the dimension; AssocValues carries ONE OR
	// MORE raw CLI strings (one per repeated flag occurrence) that are
	// each validated and merged onto the row in CLI order.
	AssocDim    string
	AssocValues []string
	// BT-092: ordered cross-repository initiative locations. nil means the
	// flag was omitted; a non-nil empty slice is the explicit clear form.
	InitiativeRefs *[]string

	// BT-099: the subtask link — the row's parent id. nil (flag omitted)
	// writes NO parent key at all (a row without the key is a standalone
	// row by definition); a non-nil pointer is authoritative and IS written
	// after the write-time gate (self-parent, missing parent, complete
	// parent, cycles — ValidateParentLink) has passed. On create an empty
	// pointer value is the caller's explicit no-op and is not written.
	Parent *string

	// BT-099 (panel amendment 1): decomposition metadata living INSIDE the
	// typed detail.metadata object, not as top-level canon keys. nil (flag
	// omitted) writes nothing; a non-nil slice REPLACES that metadata key's
	// array wholesale. They ride the same detail.metadata container the
	// BT-098 template fields use, so boards without types.jsonl still carry
	// them (the container is sanctioned detail state, not a typed field).
	ExpectedFiles []string
	VerifySteps   []string

	// BT-022: prevalidated raw row for the import path. When Raw is set,
	// Create still performs every check below (id format, duplicate id,
	// status/priority vocabulary, depends_on existence) but appends these
	// EXACT bytes instead of building a row from the spec fields — import
	// must preserve the exported row's key set, key order, and verbatim
	// values while still speaking create's whole write contract. The raw
	// line always lands as its own '\n'-terminated line, append-only.
	Raw []byte
}

// Create appends a new task row, deep-copying the CANON-SANCTIONED part of
// the LAST tasks.jsonl row's schema (key set, key order, serialization style,
// timestamp dialect) and overriding values: id/title are required, status
// defaults to "pending", priority "P2", complexity 3. Values the user did not
// supply are reset to pending-neutral defaults rather than inheriting the
// mirrored row's values, so a fresh row is always a clean pending task no
// matter what the mirrored row held. Append-only; fails when the parsed id
// already exists.
// Works on BOTH topologies (BT-010): on topology B the header is line 1 of
// tasks.jsonl and is neither mirrored, dup-checked, nor overwritten — the
// append lands after the last task row.
//
// On an EMPTY tasks.jsonl (the freshly initialized state `init` produces)
// there is no row to mirror; Create then builds the row from the BUILT-IN
// DEFAULT TASK SCHEMA (DefaultTaskRow: the standard fields the fleet's own
// board writes — id, title, status, priority, complexity, depends_on, blocks,
// primary/fallback model+provider, reasoning, capability_tags, worker_status,
// dispatch/completion timestamps, counters, guard/ci results, summaries,
// created_at/updated_at) instead of failing.
func (b *Board) Create(spec TaskRowSpec) (string, error) {
	if spec.ID == "" {
		return "", fmt.Errorf("create requires --id")
	}
	if spec.EvidenceFingerprint != "" {
		if err := ValidateEvidenceFingerprint(spec.EvidenceFingerprint); err != nil {
			return "", err
		}
	}
	if spec.HasEvidenceArtifacts && spec.EvidenceFingerprint == "" {
		return "", fmt.Errorf("--evidence-artifact requires --evidence-fingerprint")
	}
	if spec.EvidenceRunID == "" && spec.EvidenceFingerprint != "" {
		return "", fmt.Errorf("--evidence-fingerprint requires --evidence-run-id")
	}
	// BT-050: the whole check-then-act window — duplicate-id scan through
	// final append (and the audit event) — runs under the exclusive write
	// guard, so two concurrent creates of the same id cannot both pass the
	// scan and both append. The lock is re-entrant on this Board value: the
	// internal AppendEvent calls below re-enter without self-deadlocking.
	var created string
	var createErr error
	lockErr := b.withWriteLock(b.tasksPath, func() error {
		created, createErr = b.createLocked(spec)
		return nil // the guard must drop even when create fails; err rides createErr
	})
	if lockErr != nil {
		return "", lockErr
	}
	return created, createErr
}

// createLocked is Create's body, running under the write guard.
func (b *Board) createLocked(spec TaskRowSpec) (string, error) {
	b.metadataWarnings = nil // per-write state, never sticky (same discipline as update)
	// DF-BOARDCTL-064: create --meta on an untyped row used to DROP the
	// metadata silently (rc=0, no warning) while update --meta refused the
	// same row (rc=1) — asymmetric fail-open vs fail-closed. Foreman doctrine
	// (aligned with DF-BOARDCTL-063): untyped rows carry no user metadata
	// anywhere; the tool refuses loudly instead of dropping silently. The
	// message mirrors update's gate (write.go:1430) under the create verb.
	// An empty --meta map (the CLI always passes one) must not trip this:
	// only a non-empty map is user-supplied metadata.
	if len(spec.Metadata) > 0 && !spec.HasType {
		return "", fmt.Errorf("create refused: row type %q is not configured", spec.Type)
	}
	if spec.HasType {
		reg, err := LoadTicketTypes(b.Dir)
		if err != nil {
			return "", err
		}
		typ, ok := reg.Types[spec.Type]
		if !ok {
			return "", fmt.Errorf("create refused: unknown ticket type %q — configured types: %s (run 'boardctl types' to list them)", spec.Type, reg.Names())
		}
		if typ.Retired {
			return "", fmt.Errorf("create refused: ticket type %q is retired in types.jsonl — pick an active type", spec.Type)
		}
		rows, _, err := b.lastTaskRow()
		if err != nil {
			return "", err
		}
		ids := map[string]bool{}
		for _, row := range rows {
			ids[row.String("id")] = true
		}
		missing, invalid := reg.ValidateMetadata(spec.Type, spec.Metadata, ids)
		if len(missing) > 0 {
			return "", fmt.Errorf("create refused: type %q requires metadata fields that are missing:\n  - %s\nsupply each with --meta field=value (repeat the flag per field); nothing was written", spec.Type, strings.Join(missing, "\n  - "))
		}
		if len(invalid) > 0 {
			return "", fmt.Errorf("create refused: type %q metadata values are invalid:\n  - %s\nnothing was written", spec.Type, strings.Join(invalid, "\n  - "))
		}
		// DF-BOARDCTL-58: an undeclared --meta key warns at WRITE time on
		// create too, symmetric with update (BT-098 AC-7) — a type whose
		// metadata list is empty (the built-ins) used to absorb the key
		// silently. Advisory: the key is still written; validate's BT-098
		// warning for the same row still fires.
		for key := range spec.Metadata {
			if _, declared := typ.Field(key); !declared && !decompositionMetadataKeys[key] {
				b.metadataWarnings = append(b.metadataWarnings, fmt.Sprintf("metadata key %q is not declared by type %q — it was written, but 'boardctl validate' will report it", key, spec.Type))
			}
		}
		if typ.Template != nil {
			if typ.Template.TitlePrefix != "" && !strings.HasPrefix(spec.Title, typ.Template.TitlePrefix) {
				spec.Title = typ.Template.TitlePrefix + spec.Title
			}
			if typ.Template.ACSkeleton != "" && spec.AcceptanceCriteria == nil {
				ac := typ.Template.ACSkeleton
				spec.AcceptanceCriteria = &ac
			}
			if spec.Priority == "" && typ.Template.DefaultPriority != "" {
				spec.Priority = typ.Template.DefaultPriority
			}
		}
	}
	// BT-023: ids are machine keys — task-router chains and board-scan
	// dedupe (keep-LAST by id) parse them, so a junk id ("bad id!")
	// wedges downstream parsers. Enforce the fleet format at write time;
	// --force is the escape hatch for legacy-style ids.
	if !spec.Force {
		if err := ValidateFleetTaskID(spec.ID); err != nil {
			return "", err
		}
	}
	if spec.Title == "" {
		return "", fmt.Errorf("create requires --title")
	}
	status := spec.Status
	if status == "" {
		status = "pending"
	}
	if status == "completed" {
		return "", fmt.Errorf("write status %q is not allowed — the vocabulary writes 'complete' (singular); 'completed' is a read-side alias only", status)
	}
	if !StatusVocabulary[status] {
		return "", fmt.Errorf("status %q not in write vocabulary {%s}", status, vocabList())
	}
	// BT-007: priority is normalized-or-rejected at write time — bare
	// digits ("1") and case variants ("p2") map onto the canonical
	// P0-P5 set every fleet board uses, so stats never splits groups.
	// BT-071: when the caller supplies NO priority, a paperwork lane
	// (-review → P4, -docs/-readme → P5) defaults BELOW the operational
	// satellites — reports never outrank fixes (see PaperworkLaneDefault);
	// every other lane keeps the historical P2. An explicit --priority
	// always wins, and this is a create-side default only: update never
	// invents a priority, so existing rows are untouched.
	priority := NormalizePriority(spec.Priority)
	if priority == "" {
		priority = PaperworkLaneDefault(b.LaneName())
	}
	if priority == "" {
		priority = "P2"
	}
	if !PriorityVocabulary[priority] {
		return "", fmt.Errorf("priority %q not in vocabulary {P0,P1,P2,P3,P4,P5} (bare 0-5 are normalized; use e.g. --priority P1)", spec.Priority)
	}
	spec.Priority = priority

	rows, last, err := b.lastTaskRow()
	if err != nil {
		return "", err
	}
	for _, r := range rows { // duplicate check on PARSED ids, never substrings
		if r.String("id") == spec.ID {
			return "", &ErrDuplicateTaskID{ID: spec.ID}
		}
	}

	// BT-007: dependency ids must exist in tasks.jsonl. REJECTED at create
	// (not merely warned): the create is a no-op abort — nothing is written
	// — and the append-only store otherwise bakes a dangling reference into
	// board history that no later edit can repair.
	if spec.HasDependsOn {
		known := make(map[string]bool, len(rows))
		for _, r := range rows {
			if id := r.String("id"); id != "" {
				known[id] = true
			}
		}
		var missing []string
		for _, dep := range spec.DependsOn {
			if !known[dep] {
				missing = append(missing, dep)
			}
		}
		if len(missing) > 0 {
			return "", fmt.Errorf("depends_on references nonexistent task id(s): %s — create aborted (create the dependency task first)", strings.Join(missing, ", "))
		}
	}

	// BT-099: the subtask link is write-time validated — a refused link
	// aborts the create with NOTHING written (same discipline as the
	// depends_on gate above).
	if spec.Parent != nil && strings.TrimSpace(*spec.Parent) != "" {
		if err := b.ValidateParentLink(spec.ID, strings.TrimSpace(*spec.Parent)); err != nil {
			return "", fmt.Errorf("create refused: %v", err)
		}
	}

	// SG-126 finding-fingerprint dedupe gate. Deliberately on the BUILT-row
	// path only: the raw path (import) rehydrates exported rows verbatim and
	// keeps its byte-for-byte round-trip contract, so it neither fingerprints
	// nor suppresses. --force is the deliberate variant escape hatch (a foreman
	// filing a genuinely different row that happens to share a title).
	if spec.Raw == nil && !spec.Force {
		fp := FindingFingerprint(spec.Title, spec.Reasoning)
		if existing := openFingerprintIndex(rows)[fp]; existing != "" {
			// The suppression is a durable fact: the task_evidence event is
			// written BEFORE the error is returned, because the event is the
			// only artifact proving the lane re-detected the finding (the board
			// itself must not grow a row). An event-append failure surfaces
			// alongside the duplicate rather than hiding it.
			evErr := b.appendEvidenceEvent(existing, spec, fp, last)
			dup := &ErrDuplicateFinding{ID: spec.ID, ExistingID: existing, Fingerprint: fp}
			if evErr != nil {
				return "", fmt.Errorf("%w (task_evidence audit event failed: %v)", dup, evErr)
			}
			return "", dup
		}
	}

	// BT-022 raw-row path (import): every create check above has passed
	// (id format, required fields, status/priority vocabulary, duplicate id,
	// depends_on existence). Append the caller's EXACT bytes — key set, key
	// order, and values preserved verbatim — instead of building a mirrored
	// row, then emit the same task_created event every create writes. The
	// bytes are sanity-checked (parseable object, matching id) before the
	// append so a mismatched line can never land behind this row's checks.
	//
	// TR-251 AC1 scope note: the completion gate deliberately does NOT run
	// on this path. Import REHYDRATES historic rows verbatim (round-trip
	// contract) — gating them would refuse a board migration for debt the
	// gate did not create; the boundary gate (task-router) and the census
	// grade imported history instead. The BUILT-row path below IS gated.
	if spec.Raw == nil {
		if err := gateCompletionEvidence(nil, status, spec.EvidenceRunID != ""); err != nil {
			return "", err
		}
	}
	if spec.Raw != nil {
		raw := bytes.TrimSpace(spec.Raw)
		if len(raw) == 0 {
			return "", fmt.Errorf("raw task row is empty — create aborted")
		}
		rawRow, err := ParseRow(raw)
		if err != nil {
			return "", fmt.Errorf("raw task row is not a parseable JSON object: %w", err)
		}
		if rawRow.String("id") != spec.ID {
			return "", fmt.Errorf("raw task row id %q does not match spec id %q — create aborted", rawRow.String("id"), spec.ID)
		}
		if err := appendBytes(b.tasksPath, append(raw, '\n')); err != nil {
			return "", err
		}
		// Same audit-trail contract as the built-row path below: the
		// task_created event is written only after the row is durably
		// appended; the row is kept even if the event append fails, but
		// the error surfaces.
		if _, err := b.AppendEvent(EventSpec{
			Type:   "task_created",
			TaskID: spec.ID,
			Detail: []byte(fmt.Sprintf(`{"id":%q,"status":%q}`, spec.ID, status)),
		}); err != nil {
			return "", fmt.Errorf("task row appended but task_created event failed: %w", err)
		}
		return spec.ID, nil
	}

	var style Style
	var nowStr string
	var neutral func(key string) json.RawMessage
	row := &Row{Keys: nil, Vals: map[string]json.RawMessage{}}
	if last != nil {
		// Mirror key order, neutralize values, then apply spec overrides.
		style = DetectStyle(rawLastLine(b.tasksPath))
		nowStr = b.tasksTSFormat(last).Now()
		neutral = neutralValue
		// BT-059: the create schema is CANONICAL, not inherited from the
		// board's drift. Mirror the last row's key set FILTERED to the
		// declared canon (IsSanctionedTaskKey): census-dirty keys a legacy
		// row carries — `repo` on GAP-145-era boards, typos, one-project
		// dialects — never reach a new row, so repairing old rows can
		// actually bring the board to zero drift. What survives the filter
		// stays in the row's own order: sanctioned board extras (the init
		// fixture's `perpetual`, `labels`) still flow to keep fresh boards
		// self-similar, and a board extra that is deliberate belongs in the
		// canon declared in keys.go — add it THERE, not by letting create
		// copy it. The guarantee step below still enforces the required
		// core keys on any row, so filtering can never under-fill a row.
		for _, k := range last.Keys {
			if !IsSanctionedTaskKey(k) {
				continue
			}
			// Do not mirror an evidence binding onto an unrelated row.
			if k == "evidence_run_id" && spec.EvidenceRunID == "" {
				continue
			}
			// BT-076: the deferred flag is NEVER neutral-mirrored — a null
			// placeholder would create the key on rows the flag was omitted
			// for, and "rows without the key are not deferred" is the
			// contract. When the caller names the flag it is appended via the
			// user-keys path below; when they omit it the new row carries no
			// deferred key at all, no matter what the mirrored row held.
			if k == "deferred" && spec.Deferred == nil {
				continue
			}
			// DEFER-EVIDENCE: the deferral's audit keys are NEVER
			// neutral-mirrored either — a null defer_reason placeholder on
			// a row that was never deferred is exactly the phantom shape
			// the flag's absence must not produce. Skipped per key, so a
			// row that names only one of the two still skips the other.
			if k == "defer_reason" && spec.DeferReason == nil {
				continue
			}
			if k == "defer_review_by" && spec.DeferReviewBy == nil {
				continue
			}
			// DF-BOARDCTL-50: acceptance_criteria follows the same rule —
			// never neutral-mirrored. A null placeholder would mean every
			// create on a board whose rows carry criteria writes the key
			// (with a null value) even when the caller never asked for it,
			// which is exactly the "empty key on a row that has none"
			// shape the flag's absence must not produce. Named explicitly?
			// It is appended through the user-keys path below.
			if k == "acceptance_criteria" && spec.AcceptanceCriteria == nil {
				continue
			}
			// CF-530: delivery routing hints follow the same rule — never
			// neutral-mirrored. A placeholder would put deliver:"" on every
			// create reusing a delivery-bearing board's key order; the keys
			// are appended only through the user-keys path when named.
			if k == "deliver" && spec.Deliver == nil {
				continue
			}
			if k == "deliver_mode" && spec.DeliverMode == nil {
				continue
			}
			// BT-092: initiative_refs follows the same rule. A null (or empty
			// array) placeholder would put the key on every create that reuses
			// a ref-bearing board's key order, breaking the contract that an
			// omitted --initiative-ref writes NO key at all. The key is
			// appended only through the user-keys path when refs were given.
			if k == InitiativeRefsKey && (spec.InitiativeRefs == nil || len(*spec.InitiativeRefs) == 0) {
				continue
			}
			// BT-093: the singular `initiative` key follows the same rule — a
			// neutral-mirrored placeholder would put the key on every create
			// reusing a scoped board's key order, and initiative:"" is a second,
			// invisible initiative (the update path's contract: empty means
			// "unscoped", never "the empty initiative"). The key is appended
			// only through the user-keys path when the flag was named.
			if k == "initiative" && spec.Initiative == nil {
				continue
			}
			// BT-104: `project` follows the DF-BOARDCTL-061 mirror-skip
			// rule. The create path mirrors the last row's key set filtered
			// to sanctioned keys, so sanctioning `project` would otherwise
			// start neutral-mirroring it onto every row created on a board
			// whose rows carry the key. There is no --project create flag,
			// so the key is NEVER appended through this path: it stays
			// wherever a writer explicitly put it.
			if k == "project" {
				continue
			}
			// BT-099: `parent` follows the same mirror-skip rule — a null
			// placeholder would make every create on a subtask-bearing
			// board inherit a parent link nobody asked for. The key is
			// appended only through the user-keys path when the caller
			// named --parent.
			if k == parentKey && spec.Parent == nil {
				continue
			}
			row.Keys = append(row.Keys, k)
			row.Vals[k] = neutral(k)
		}
	} else {
		// Empty tasks.jsonl: fresh schema, fleet default serialization.
		style = DefaultStyle()
		nowStr = TSFormat{Layout: DefaultTSLayout}.Now()
		neutral = neutralValue // same pending-neutral semantics as mirroring
		row.Keys = append(row.Keys, DefaultTaskRowKeys...)
		for _, k := range DefaultTaskRowKeys {
			row.Vals[k] = neutral(k)
		}
	}
	set := func(key string, v any) error { return row.SetGoValue(key, v, style) }

	// spec.Priority is already normalized (P0-P5, default P2) and validated
	// above; complexity defaults to 3.
	complexity := int64(3)
	if spec.Complexity != nil {
		complexity = *spec.Complexity
	}
	overrides := map[string]any{
		"id":         spec.ID,
		"title":      spec.Title,
		"status":     status,
		"priority":   spec.Priority,
		"complexity": complexity,
	}
	if spec.EvidenceRunID != "" {
		overrides["evidence_run_id"] = spec.EvidenceRunID
	}
	if spec.HasDependsOn {
		overrides["depends_on"] = spec.DependsOn
	}
	if spec.HasTags {
		overrides["capability_tags"] = spec.CapabilityTags
	}
	if spec.Reasoning != "" {
		overrides["reasoning"] = spec.Reasoning
	}
	if spec.HasType {
		overrides["type"] = spec.Type
		if typ, ok := func() (TicketType, bool) {
			reg, err := LoadTicketTypes(b.Dir)
			if err != nil {
				return TicketType{}, false
			}
			t, ok := reg.Types[spec.Type]
			return t, ok
		}(); ok {
			metadata, err := encodeMetadata(spec.Metadata, typ, style)
			if err != nil {
				return "", err
			}
			pd := ParseFindingDetail(row.Get("detail"))
			pd.Object = true
			if pd.Extra == nil {
				pd.Extra = map[string]json.RawMessage{}
			}
			pd.Extra["metadata"] = metadata
			enc, err := EncodeFindingDetail(pd, style)
			if err != nil {
				return "", err
			}
			overrides["detail"] = json.RawMessage(enc)
		}
	}
	// BT-037: build-location + session fields ride the same table — set in
	// place when the mirrored schema already carries the key, appended at the
	// end of the row when it does not (see the append list below).
	if spec.Worktree != nil {
		overrides["worktree"] = *spec.Worktree
	}
	if spec.Branch != nil {
		overrides["branch"] = *spec.Branch
	}
	if spec.Sessions != nil {
		overrides["sessions"] = *spec.Sessions
	}
	// BT-077: the create-path association element. The CLI validated the
	// value and named its dimension; the canonical element merges onto the
	// fresh row as an appended key (Create builds a fresh row, so there is
	// nothing to preserve, but the same merge machinery runs for
	// uniformity with update).
	for _, av := range spec.AssocValues {
		elem, verr := ValidateAssociationValue(spec.AssocDim, av)
		if verr != nil {
			return "", verr
		}
		if _, aerr := MergeAssociation(row, spec.AssocDim, elem, style); aerr != nil {
			return "", aerr
		}
	}
	if spec.Deferred != nil {
		overrides["deferred"] = *spec.Deferred
	}
	// DEFER-EVIDENCE: a deferral with no reason is refused at create time —
	// nothing is written — exactly like a complete with no evidence run.
	// The reason rides the row, so the NEXT tick can act on (or re-triage)
	// the deferral instead of re-deriving why it exists.
	if spec.Deferred != nil && *spec.Deferred &&
		(spec.DeferReason == nil || strings.TrimSpace(*spec.DeferReason) == "") {
		return "", fmt.Errorf("create: --deferred requires --defer-reason (a deferral without a named blocker is a phantom row; nothing written)")
	}
	// DEFER-EVIDENCE invariant: audit fields belong only to deferred rows.
	if (spec.DeferReason != nil || spec.DeferReviewBy != nil) && (spec.Deferred == nil || !*spec.Deferred) {
		return "", fmt.Errorf("create: --defer-reason and --defer-review-by require --deferred (nothing written)")
	}
	if spec.DeferReason != nil {
		overrides["defer_reason"] = *spec.DeferReason
	}
	if spec.DeferReviewBy != nil {
		overrides["defer_review_by"] = *spec.DeferReviewBy
	}
	if spec.Initiative != nil {
		overrides["initiative"] = *spec.Initiative
	}
	if spec.InitiativeRefs != nil && len(*spec.InitiativeRefs) > 0 {
		overrides[InitiativeRefsKey] = *spec.InitiativeRefs
	}
	// DF-BOARDCTL-50: free-text criteria, written verbatim through the row's
	// own serializer (encodeValue's string branch JSON-escapes embedded
	// newlines, so the whole value stays on one physical JSONL line).
	if spec.AcceptanceCriteria != nil {
		overrides["acceptance_criteria"] = *spec.AcceptanceCriteria
	}
	// CF-530: delivery routing hints ride the overrides table like any other
	// spec field; the append list below carries the keys when the mirrored
	// schema lacks them. --deliver-mode is validated at the CLI call site
	// (link|full only); write accepts whatever the validated value is.
	if spec.Deliver != nil && strings.TrimSpace(*spec.Deliver) != "" {
		overrides["deliver"] = strings.TrimSpace(*spec.Deliver)
	}
	if spec.DeliverMode != nil && strings.TrimSpace(*spec.DeliverMode) != "" {
		overrides["deliver_mode"] = strings.TrimSpace(*spec.DeliverMode)
	}
	// BT-099: the subtask link rides the overrides table like any other
	// spec field; the append list below carries the key when the mirrored
	// schema lacks it.
	if spec.Parent != nil && strings.TrimSpace(*spec.Parent) != "" {
		overrides[parentKey] = strings.TrimSpace(*spec.Parent)
	}
	overrides["created_at"] = nowStr
	overrides["updated_at"] = nowStr
	for k, v := range overrides {
		if row.Has(k) {
			if err := set(k, v); err != nil {
				return "", err
			}
		}
	}
	// Keys the user asked for but the mirrored schema lacks: append at end.
	for _, k := range []string{"depends_on", "capability_tags", "reasoning", "type", "worktree", "branch", "sessions", "deferred", "defer_reason", "defer_review_by", "initiative", InitiativeRefsKey, "acceptance_criteria", "deliver", "deliver_mode", parentKey, "evidence_run_id"} {
		if v, ok := overrides[k]; ok && !row.Has(k) {
			if err := set(k, v); err != nil {
				return "", err
			}
		}
	}
	// Guarantee the core schema even for degenerate mirrored rows.
	for _, k := range []string{"priority", "complexity", "created_at", "updated_at", "id", "title", "status"} {
		if !row.Has(k) {
			if err := set(k, overrides[k]); err != nil {
				return "", err
			}
		}
	}

	// SG-126: stamp the new row with its finding fingerprint (plus run evidence
	// when the caller named a run) so the NEXT re-detection of this finding is
	// suppressed instead of refiled. An object-form detail keeps every unknown
	// key verbatim; a prose detail is carried under "text" so nothing is lost.
	pd := ParseFindingDetail(row.Get("detail"))
	if spec.HasType {
		if pd.Extra == nil {
			pd.Extra = map[string]json.RawMessage{}
		}
		reg, _ := LoadTicketTypes(b.Dir)
		if typ, ok := reg.Types[spec.Type]; ok {
			metadata, err := encodeMetadata(spec.Metadata, typ, style)
			if err != nil {
				return "", err
			}
			pd.Object = true
			pd.Extra["metadata"] = metadata
		}
	}
	pd = pd.withFingerprint(FindingFingerprint(spec.Title, spec.Reasoning))
	if spec.EvidenceRunID != "" {
		pd = pd.withEvidence([]EvidenceEntry{{RunID: spec.EvidenceRunID, TS: nowStr, TreeFP: spec.EvidenceFingerprint, Artifacts: spec.EvidenceArtifacts}})
	}
	enc, encErr := EncodeFindingDetail(pd, style)
	if encErr != nil {
		return "", encErr
	}
	row.SetRaw("detail", enc)

	// BT-099 (panel amendment 1): decomposition metadata lives INSIDE the
	// detail.metadata object. Merged last so the type-template metadata
	// written above survives (this merge only touches the two named keys).
	if len(spec.ExpectedFiles) > 0 || len(spec.VerifySteps) > 0 {
		merged, err := mergeDecompositionMetadata(row.Get("detail"), spec.ExpectedFiles, spec.VerifySteps, style)
		if err != nil {
			return "", err
		}
		row.SetRaw("detail", merged)
	}

	line := append(row.Marshal(style), '\n')
	if err := appendBytes(b.tasksPath, line); err != nil {
		return "", err
	}
	// README-promised audit trail: every successful create appends a
	// task_created event. Runs only after the task row is durably appended;
	// the task row is kept even if the event append fails (the row IS the
	// board state; the event is the trail), but the error surfaces.
	if _, err := b.AppendEvent(EventSpec{
		Type:   "task_created",
		TaskID: spec.ID,
		Detail: []byte(fmt.Sprintf(`{"id":%q,"status":%q}`, spec.ID, status)),
	}); err != nil {
		return "", fmt.Errorf("task row appended but task_created event failed: %w", err)
	}
	return spec.ID, nil
}

// appendEvidenceEvent records a suppressed duplicate create as a task_evidence
// event on the EXISTING row, so `boardctl show <id> --events` lists every
// re-detection of that finding. This is the durable artifact of the SG-126
// gate: the row count does not grow, the evidence does.
func (b *Board) appendEvidenceEvent(existing string, spec TaskRowSpec, fingerprint string, last *Row) error {
	ts := b.tasksTSFormat(last).Now()
	payload := duplicateEvidenceDetail{
		ExistingTaskID: existing,
		NewIDAttempted: spec.ID,
		Fingerprint:    fingerprint,
		Evidence:       &EvidenceEntry{RunID: spec.EvidenceRunID, TS: ts},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return err
	}
	_, err := b.AppendEvent(EventSpec{
		Type:   "task_evidence",
		TaskID: existing,
		Actor:  "boardctl",
		Detail: bytes.TrimSpace(buf.Bytes()),
	})
	return err
}

// lastTaskRow parses tasks.jsonl, returning all task rows and the last one.
// Topology B: line 1 is the board header (metadata, no task id) and is
// skipped — it must never become the mirror template nor part of the
// duplicate-id scan.
func (b *Board) lastTaskRow() (rows []*Row, last *Row, err error) {
	lines, err := ReadJSONLLines(b.tasksPath)
	if err != nil {
		return nil, nil, err
	}
	err = IterParsed(lines, func(row *Row, idx int, _ []byte) error {
		if b.skipTaskLine(lines, idx) {
			return nil
		}
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", b.tasksPath, err)
	}
	if len(rows) > 0 {
		last = rows[len(rows)-1]
	}
	return rows, last, nil
}

// tasksTSFormat samples the timestamp dialect of tasks.jsonl from the last
// row's updated_at (fallback created_at), else the spec default.
func (b *Board) tasksTSFormat(last *Row) TSFormat {
	if last == nil {
		lastRows, _, err := b.lastTaskRow()
		if err == nil && len(lastRows) > 0 {
			last = lastRows[len(lastRows)-1]
		}
	}
	sample := ""
	if last != nil {
		sample = last.String("updated_at")
		if sample == "" {
			sample = last.String("created_at")
		}
	}
	if sample == "" {
		return TSFormat{Layout: DefaultTSLayout}
	}
	return DetectTSLayout(sample)
}

// headerTSFormat samples the timestamp dialect of the board header: the
// updated_at field when present, else any other timestamp-bearing header
// field (last_tick, created_at, started_at, generated_at), else the spec
// default. Used by SetHeader to stamp updated_at in the dialect the header
// already speaks (BT-024).
func (b *Board) headerTSFormat(header *Row) TSFormat {
	sample := header.String("updated_at")
	if sample == "" {
		for _, f := range []string{"last_tick", "created_at", "started_at", "generated_at"} {
			if v := header.String(f); v != "" {
				sample = v
				break
			}
		}
	}
	if sample == "" {
		return TSFormat{Layout: DefaultTSLayout}
	}
	return DetectTSLayout(sample)
}

// neutralValue returns a pending-neutral value for a freshly created task
// row key. depends_on/blocks/capability_tags-style keys keep an array shape;
// counters zero; everything else nulls.
func neutralValue(key string) json.RawMessage {
	switch key {
	case "depends_on", "blocks", "capability_tags", "files_changed":
		return json.RawMessage("[]")
	case "attempts", "lines_added", "lines_removed":
		return json.RawMessage("0")
	case "status":
		return json.RawMessage(`"pending"`)
	case "worker_status":
		return json.RawMessage(`"pending"`)
	default:
		return json.RawMessage("null")
	}
}

// UpdateSpec carries the user-supplied update fields (nil pointer = untouched).
type UpdateSpec struct {
	Status *string
	// BT-060: title is updatable like any other field — create has always
	// accepted --title, update could only rewrite it by hand-editing the
	// row. nil leaves the title (and its byte position) untouched.
	Title        *string
	WorkerStatus *string
	CommitHash   *string
	Guard        *string // stored upper-cased (PASS|FAIL|SKIP)
	CI           *string // stored upper-cased (GREEN|RED|SKIP)
	Summary      *string // worker_summary
	Note         *string // foreman_note
	// BT-68: append-vs-replace selector for Note. false (the CLI default)
	// makes a --note update APPEND to a non-empty existing foreman_note
	// (existing + "\n\n" + new) — the old REPLACE let a second --note
	// silently destroy the first with exit 0. --replace opts back into the
	// overwrite, which stays the behaviour for a first write too (an
	// absent, null or empty existing note takes the new value verbatim
	// either way). Only consulted when Note != nil.
	NoteReplace   bool
	BlockedReason *string
	CompletedAt   *string
	Force         bool // BT-023: bypass the fleet task-id format check on the target id
	// BT-037: build-location + session audit fields, same nil-untouched
	// discipline as every field above:
	//
	//   worktree — absolute path of the git worktree the task is built in
	//   branch   — that worktree's git branch (e.g. wt/cht-031)
	//   sessions — JSON ARRAY of Hermes session ids that worked the row
	//
	// nil leaves the key alone (never creating it, and never clearing a value
	// already on the row); a non-nil pointer sets it, APPENDING the key at the
	// end of the row's key order when the row does not already carry it.
	// Sessions REPLACES the whole list — the array is never merged
	// element-wise, so the row always reflects the run(s) recorded last
	// instead of accumulating stale ids.
	Worktree *string
	Branch   *string
	Sessions *[]string
	// BT-076: owner-deferral flag, same nil-untouched discipline. nil
	// leaves the key alone (never creating it, never clearing a value
	// already on the row); a non-nil pointer to true defers the row,
	// and an explicit false UN-defers it by REMOVING the key entirely
	// (DF-BOARDCTL-29) — after the write the row carries no deferred
	// key at all, byte-identical to a never-deferred row apart from
	// updated_at.
	Deferred *bool
	// DEFER-EVIDENCE (update-path): the deferral's audit keys, same
	// nil-untouched discipline. A non-nil pointer sets the key (appending
	// at the end of the row's order when absent). An update that DEFERS
	// the row without supplying a reason — here or already on the row —
	// is REFUSED with nothing written.
	DeferReason   *string
	DeferReviewBy *string
	// --initiative: nil leaves the key alone; a non-nil pointer sets it
	// (appending the key at the end of the row's order when absent). An
	// explicit EMPTY string removes the key, so un-scoping a row is the
	// mirror of scoping it and leaves no empty-string residue to filter on.
	Initiative *string
	// DF-BOARDCTL-50: the row's acceptance criteria, same nil-untouched
	// discipline. nil leaves the key alone; a non-nil pointer REPLACES the
	// value (the field is one prose blob, never merged) and APPENDS the key
	// at the end of the row's key order when the row does not carry it yet.
	// Multi-line text is written through the row's own serializer, so it
	// stays one physical JSONL line with the newlines JSON-escaped.
	AcceptanceCriteria *string
	Type               *string
	Metadata           *map[string]string
	// BT-077: the update-path association elements, same nil-untouched
	// discipline. AssocDim names the dimension (pull_requests, branches,
	// worktrees); AssocValues carries ONE OR MORE raw CLI strings (one
	// per repeated flag occurrence). Empty = flag absent, every dimension
	// untouched. Each value is validated and MERGED into its dimension in
	// order: existing elements and all other keys survive (never a
	// sibling overwrite), an already-present element is an idempotent
	// no-op reporting no change.
	AssocDim    string
	AssocValues []string
	// BT-092: ordered cross-repository initiative locations. A non-nil empty
	// slice is the explicit clear form.
	InitiativeRefs *[]string
	// BT-099: the subtask link, same nil-untouched discipline. nil leaves
	// the key alone; a non-nil EMPTY string removes the key (the child
	// becomes a standalone row and the rollups recompute); a non-nil
	// non-empty value sets it AFTER the write-time gate (self-parent,
	// missing parent, complete parent, cycles — ValidateParentLink) has
	// passed, so a refused re-parent writes NOTHING.
	Parent *string
	// BT-099 (panel amendment 1): decomposition metadata inside
	// detail.metadata. nil leaves the key untouched; a non-nil pointer
	// REPLACES that metadata key's array wholesale (the create path's
	// value semantics — never merged element-wise).
	ExpectedFiles *[]string
	VerifySteps   *[]string
	// DF-BOARDCTL-13: priority + SG-126 run evidence, same nil-untouched
	// discipline. Priority rides create's BT-007 write-time gate verbatim
	// (normalize bare digits/case variants, reject the rest) — BT-060 left
	// the priority FIELD unrepairable through the CLI, so the contradiction
	// class kept its other half. EvidenceRunID merges one {run_id, ts} entry
	// into the row's detail envelope (SG-126), so run evidence can be
	// recorded on a row that ALREADY exists — create never had the only
	// door. An omitted flag leaves the key (and the detail bytes) untouched.
	Priority             *string
	EvidenceRunID        string
	EvidenceFingerprint  string
	EvidenceArtifacts    []string
	HasEvidenceArtifacts bool
	// BT-025: normalize mode — rewrite ONLY the row's status (via the
	// read-alias table) and guard_result/ci_result (via NormalizeResultValue)
	// to their canonical forms. Any present field whose value cannot be
	// resolved fails the whole normalize with nothing written; an
	// already-canonical row is a no-op (reporting "already canonical" at the
	// caller). --normalize alone satisfies the change-flag gate and never
	// requires --force.
	Normalize  bool
	RecordDebt bool
	// DF-DIGEST-068: the re-judge re-point door for COMPLETED rows. A
	// closed row (status complete + a task_completed event on the row)
	// whose commit_hash no longer matches the tip a Tier-2 judge would
	// grade (a follow-up commit landed on main after the close) can never
	// be re-judged: gitreins task complete demands row commit_hash ==
	// graded tip, and the plain update paths refuse to touch a completed
	// row's completion. --repoint-commit replaces the row's commit_hash
	// with a resolvable commit and appends a foreman_note disclosure
	// recording old -> new (the original product sha stays visible in the
	// row), emitting NO event — history is never re-judged here, the
	// re-judge itself happens in gitreins against the re-pointed tree.
	// Refused on any row that is not a completed row (status complete AND
	// a task_completed event), on a sha that fails the completion path's
	// format/resolvability validation, and in combination with --status
	// or --commit-hash (same-field/event-bearing conflicts). Empty =
	// flag absent, the field is untouched.
	RepointCommit string
}

// UpdateResult describes an update and whether its completion was already recorded.
type UpdateResult struct {
	Changed                   []string
	CompletionAlreadyRecorded bool
}

// UpdateTask surgically updates ONE task row. Every untouched line of
// tasks.jsonl — and every untouched field byte of the target row (kept as
// verbatim RawMessage) — round-trips byte-identical. Implemented as
// read-lines -> replace exactly one line -> rejoin -> assert untouched lines
// identical -> atomic rewrite. updated_at is refreshed (when the row carries
// the key) in the row's own timestamp dialect. Fields the flag sets but the
// row lacks are appended at the end of the row.
// Works on topology B too (BT-010): the header is line 1 of tasks.jsonl and
// is never an update target. The header's last_commit is the board-edit
// drift pointer (BT-024) — a task fix commit must NOT overwrite it; the
// explicit way to move the pointer is `header --set-last-commit` (SetHeader).
func (b *Board) UpdateTask(id string, spec UpdateSpec) ([]string, error) {
	result, err := b.UpdateTaskDetailed(id, spec)
	return result.Changed, err
}

// UpdateTaskDetailed returns the duplicate-completion disposition alongside changes.
func (b *Board) UpdateTaskDetailed(id string, spec UpdateSpec) (UpdateResult, error) {
	var result UpdateResult
	if spec.EvidenceFingerprint != "" {
		if err := ValidateEvidenceFingerprint(spec.EvidenceFingerprint); err != nil {
			return result, err
		}
	}
	if spec.HasEvidenceArtifacts && spec.EvidenceFingerprint == "" {
		return result, fmt.Errorf("--evidence-artifact requires --evidence-fingerprint")
	}
	if spec.EvidenceFingerprint != "" && spec.EvidenceRunID == "" {
		return result, fmt.Errorf("--evidence-fingerprint requires --evidence-run-id")
	}
	// BT-050: the read-modify-write — file snapshot through atomic rewrite
	// (and the audit event) — runs under the exclusive write guard, so two
	// concurrent updates rebase on DIFFERENT snapshots instead of the same
	// one (the second would otherwise silently drop the first's change: a
	// lost update that no byte-equality assert can catch).
	var changed []string
	var updateErr error
	lockErr := b.withWriteLock(b.tasksPath, func() error {
		changed, updateErr = b.updateTaskLocked(id, spec, &result.CompletionAlreadyRecorded)
		return nil // err rides updateErr; the guard must drop regardless
	})
	if lockErr != nil {
		return result, lockErr
	}
	result.Changed = changed
	return result, updateErr
}

// metadataValidationValues adapts stored JSON to the registry's string-based
// validator without converting the values that will actually be written.
func metadataValidationValues(stored map[string]json.RawMessage, typ TicketType) (map[string]string, error) {
	values := make(map[string]string, len(stored))
	for key, raw := range stored {
		field, declared := typ.Field(key)
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			continue
		}
		if declared {
			if field.Type == "list" {
				var list []string
				if err := json.Unmarshal(raw, &list); err != nil {
					return nil, fmt.Errorf("update refused: metadata field %q: %w", key, err)
				}
				values[key] = strings.Join(list, ",")
				continue
			}
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return nil, fmt.Errorf("update refused: metadata field %q: %w", key, err)
			}
			values[key] = value
			continue
		}
		if !json.Valid(raw) {
			return nil, fmt.Errorf("update refused: invalid metadata field %q", key)
		}
		values[key] = string(raw)
	}
	return values, nil
}

// updateTaskLocked is UpdateTask's body, running under the write guard.
func (b *Board) updateTaskLocked(id string, spec UpdateSpec, duplicate *bool) ([]string, error) {
	b.metadataWarnings = nil
	lines, err := ReadJSONLLines(b.tasksPath)
	if err != nil {
		return nil, err
	}
	targetIdx := -1
	var target *Row
	if err := IterParsed(lines, func(row *Row, idx int, _ []byte) error {
		if b.skipTaskLine(lines, idx) {
			return nil // topology B: the header is not a task row
		}
		if row.String("id") != id {
			return nil
		}
		if targetIdx != -1 {
			return fmt.Errorf("task id %q appears on multiple lines (%d and %d) — refusing ambiguous update", id, targetIdx+1, idx+1)
		}
		targetIdx = idx
		target = row
		return nil
	}); err != nil {
		return nil, err
	}
	if targetIdx == -1 {
		return nil, fmt.Errorf("task %q not found in tasks.jsonl", id)
	}
	// BT-023: update targets an EXISTING row by id, so the format check
	// only gates rows that are themselves non-conforming (legacy junk ids
	// already on a board). With --force those rows remain updatable —
	// that is the escape hatch's purpose; conforming ids never hit this.
	if !spec.Force {
		if err := ValidateFleetTaskID(id); err != nil {
			return nil, err
		}
	}

	style := DetectStyle(lines[targetIdx])
	now := DetectTSLayout(target.String("updated_at")).Now()

	// DF-DIGEST-068: --repoint-commit validation runs BEFORE any set(), so
	// a refused re-point writes NOTHING (same discipline as the TR-251
	// completion gate). The write half lives among the field arms below;
	// repointOldHash carries the pre-write value for the disclosure note.
	repointOldHash := ""
	if spec.RepointCommit != "" {
		if spec.Status != nil {
			return nil, fmt.Errorf("--repoint-commit cannot be combined with --status (a repoint never emits an event; a status transition would) — run the repoint on its own")
		}
		if spec.CommitHash != nil {
			return nil, fmt.Errorf("--repoint-commit and --commit-hash target the same field (commit_hash) — use --repoint-commit alone")
		}
		if !RowIsCompleteCanonical(target) {
			return nil, fmt.Errorf("completion REFUSED for %q: --repoint-commit requires a COMPLETED row (status complete); the row's status is %q — nothing written", id, target.String("status"))
		}
		completed, err := b.hasCompletionEvent(id)
		if err != nil {
			return nil, err
		}
		if !completed {
			return nil, fmt.Errorf("completion REFUSED for %q: --repoint-commit requires a task_completed event for the row (the completion this re-point amends); none found in events.jsonl — nothing written", id)
		}
		// Same validation the completion --commit-hash path enforces:
		// full 40/64-hex (unconditional) then resolvability via
		// resolveCompletionCommit (its refusal already speaks the
		// "completion REFUSED:" shape). The completion DEBT gate
		// (gateCompletionCommit) deliberately does NOT run here: a
		// re-judge re-point targets the tree the judge will grade — on
		// board-driven repos that tip is routinely a board-only commit —
		// and the original completion already passed its own gate.
		if !commitObjectID.MatchString(spec.RepointCommit) {
			return nil, fmt.Errorf("completion REFUSED: --repoint-commit %q must be a full 40- or 64-hex commit id", spec.RepointCommit)
		}
		if err := b.resolveCompletionCommit(spec.RepointCommit, false); err != nil {
			return nil, err
		}
		repointOldHash = strings.TrimSpace(target.String("commit_hash"))
		if repointOldHash == spec.RepointCommit {
			return nil, fmt.Errorf("completion REFUSED for %q: --repoint-commit %s is already the row's commit_hash — nothing to re-point", id, spec.RepointCommit)
		}
	}

	var changed []string
	set := func(key string, v any) error {
		if *duplicate && target.Has(key) {
			encoded, err := encodeValue(v, style)
			if err != nil {
				return err
			}
			var oldValue, newValue any
			if json.Unmarshal(target.Get(key), &oldValue) == nil && json.Unmarshal(encoded, &newValue) == nil && reflect.DeepEqual(oldValue, newValue) {
				return nil
			}
		}
		if err := target.SetGoValue(key, v, style); err != nil {
			return err
		}
		changed = append(changed, key)
		return nil
	}
	if spec.Status != nil {
		s := *spec.Status
		if s == "completed" {
			return nil, fmt.Errorf("write status %q is not allowed — the vocabulary writes 'complete' (singular); 'completed' is a read-side alias only", s)
		}
		if !StatusVocabulary[s] {
			return nil, fmt.Errorf("status %q not in write vocabulary {%s}", s, vocabList())
		}
		// TR-251 AC1: a completion transition requires an evidence run.
		// Checked BEFORE any set() runs, so a refused update writes nothing
		// and the changed list stays empty. target is still the pre-write
		// row here (set() has not run for status yet).
		if s == "complete" {
			// BOARD-GUARD-003: collapse an already-recorded completion, while
			// retaining all field updates and their ordinary validation.
			if RowIsCompleteCanonical(target) {
				alreadyCompleted, err := b.hasCompletionEvent(id)
				if err != nil {
					return nil, err
				}
				*duplicate = alreadyCompleted
			}
			if !*duplicate {
				// BOARD-GUARD-003: validate commit_hash and evidence-run-id provenance
				commitHash := ""
				if spec.CommitHash != nil {
					commitHash = *spec.CommitHash
				}
				if err := b.validateCompletionProvenance(id, commitHash, spec.EvidenceRunID, spec.Force); err != nil {
					return nil, err
				}
				if err := b.gateCompletionCommit(id, commitHash, spec.RecordDebt); err != nil {
					return nil, err
				}
			}
		}
		if !*duplicate {
			if err := gateCompletionEvidence(target, s, spec.EvidenceRunID != ""); err != nil {
				return nil, err
			}
			if err := set("status", s); err != nil {
				return nil, err
			}
		}
	}
	// BT-060: --title rewrites the row's title. Like every other update
	// field the value is written verbatim (no vocabulary, no trimming) —
	// the title is free text, and validate's BT-060 title-priority
	// cross-check is where a drift tell gets surfaced, not here.
	if spec.Title != nil {
		if err := set("title", *spec.Title); err != nil {
			return nil, err
		}
	}
	// Validate and merge metadata before emitting the type-change event.
	var typeChangeDetail []byte
	if spec.Type != nil {
		reg, err := LoadTicketTypes(b.Dir)
		if err != nil {
			return nil, err
		}
		oldType := target.String("type")
		nextType := *spec.Type
		if nextType == "" {
			return nil, fmt.Errorf("update refused: --type must not be empty")
		}
		if _, ok := reg.Types[nextType]; !ok {
			return nil, fmt.Errorf("update refused: unknown ticket type %q — configured types: %s", nextType, reg.Names())
		}
		if err := set("type", nextType); err != nil {
			return nil, err
		}
		typeChangeDetail = []byte(fmt.Sprintf(`{"old_type":%q,"new_type":%q}`, oldType, nextType))
	}
	if spec.Metadata != nil || spec.Type != nil {
		reg, err := LoadTicketTypes(b.Dir)
		if err != nil {
			return nil, err
		}
		typeName := target.String("type")
		typ, ok := reg.Types[typeName]
		if !ok {
			return nil, fmt.Errorf("update refused: row type %q is not configured", typeName)
		}
		stored := map[string]json.RawMessage{}
		pd := ParseFindingDetail(target.Get("detail"))
		if raw := pd.Extra["metadata"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &stored); err != nil || stored == nil {
				return nil, fmt.Errorf("update refused: invalid stored metadata object")
			}
		}
		incoming := map[string]string{}
		if spec.Metadata != nil {
			incoming = *spec.Metadata
		}
		for key, value := range incoming {
			if value == "" {
				if f, declared := typ.Field(key); declared && f.Required {
					return nil, fmt.Errorf("update refused: %q is REQUIRED by type %q (%s) — supply a value or change the row's type first", key, typeName, metadataFieldSpec(f))
				}
				delete(stored, key)
				continue
			}
			if _, declared := typ.Field(key); !declared {
				// BT-099: expected_files/verify_steps are boardctl-authored
				// canonical metadata (decomposition metadata inside
				// detail.metadata) — never "undeclared" drift, the same
				// carve-out the row-canon _note family gets.
				if !decompositionMetadataKeys[key] {
					b.metadataWarnings = append(b.metadataWarnings, fmt.Sprintf("metadata key %q is not declared by type %q — it was written, but 'boardctl validate' will report it", key, typeName))
				}
			}
			encoded, err := encodeMetadata(map[string]string{key: value}, typ, style)
			if err != nil {
				return nil, fmt.Errorf("update refused: metadata field %q: %w", key, err)
			}
			var entry map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &entry); err != nil {
				return nil, fmt.Errorf("update refused: metadata field %q: %w", key, err)
			}
			stored[key] = entry[key]
		}
		values, err := metadataValidationValues(stored, typ)
		if err != nil {
			return nil, err
		}
		ids := map[string]bool{}
		if err := IterParsed(lines, func(row *Row, idx int, _ []byte) error {
			if !b.skipTaskLine(lines, idx) {
				ids[row.String("id")] = true
			}
			return nil
		}); err != nil {
			return nil, err
		}
		missing, invalid := reg.ValidateMetadata(typeName, values, ids)
		if len(missing) > 0 || len(invalid) > 0 {
			return nil, fmt.Errorf("update refused: type %q is not conformant; missing=%s invalid=%s", typeName, strings.Join(missing, ", "), strings.Join(invalid, ", "))
		}
		if spec.Metadata != nil {
			enc, err := encodeValue(stored, style)
			if err != nil {
				return nil, fmt.Errorf("update refused: encode metadata: %w", err)
			}
			pd.Object = true
			if pd.Extra == nil {
				pd.Extra = map[string]json.RawMessage{}
			}
			pd.Extra["metadata"] = enc
			detail, err := EncodeFindingDetail(pd, style)
			if err != nil {
				return nil, err
			}
			if err := set("detail", json.RawMessage(detail)); err != nil {
				return nil, err
			}
		}
	}
	if typeChangeDetail != nil {
		if _, err := b.AppendEvent(EventSpec{Type: "task_type_changed", TaskID: id, Detail: typeChangeDetail}); err != nil {
			return nil, err
		}
	}
	if spec.WorkerStatus != nil {
		if err := set("worker_status", *spec.WorkerStatus); err != nil {
			return nil, err
		}
	}
	if spec.CommitHash != nil {
		if err := set("commit_hash", *spec.CommitHash); err != nil {
			return nil, err
		}
	}
	// DF-DIGEST-068: the --repoint-commit write half (validated above).
	// commit_hash is replaced and a disclosure note is APPENDED to
	// foreman_note (never replaced — the original product sha must stay
	// visible in the row even after later re-points, and each note records
	// its own old -> new so the chain survives). No event is appended:
	// flag-only updates keep their historical no-event behavior, and this
	// one must never duplicate the completion event it amends.
	if spec.RepointCommit != "" {
		if err := set("commit_hash", spec.RepointCommit); err != nil {
			return nil, err
		}
		oldShown := repointOldHash
		if oldShown == "" {
			oldShown = "(empty)"
		}
		noteVal := fmt.Sprintf("re-judge re-point (--repoint-commit): commit_hash %s -> %s; no new task_completed event emitted; the original completion sha (%s) stays visible in this note.", oldShown, spec.RepointCommit, oldShown)
		if existing := target.String("foreman_note"); existing != "" {
			noteVal = existing + "\n\n" + noteVal
		}
		if err := set("foreman_note", noteVal); err != nil {
			return nil, err
		}
	}
	if spec.Guard != nil {
		// BT-007: guard_result is vocabulary-checked at write time (the
		// update --guard flag's documented PASS|FAIL|SKIP set), stored
		// upper-cased like the existing write path.
		g := NormalizeResultValue(*spec.Guard)
		if !GuardResultVocabulary[g] {
			return nil, fmt.Errorf("guard %q not in vocabulary {PASS,FAIL,SKIP}", *spec.Guard)
		}
		if err := set("guard_result", g); err != nil {
			return nil, err
		}
	}
	if spec.CI != nil {
		// BT-007: ci_result is vocabulary-checked at write time (the
		// update --ci flag's documented GREEN|RED|SKIP set), stored
		// upper-cased like the existing write path.
		c := NormalizeResultValue(*spec.CI)
		if !CIResultVocabulary[c] {
			return nil, fmt.Errorf("ci %q not in vocabulary {GREEN,RED,SKIP}", *spec.CI)
		}
		if err := set("ci_result", c); err != nil {
			return nil, err
		}
	}
	if spec.Summary != nil {
		if err := set("worker_summary", *spec.Summary); err != nil {
			return nil, err
		}
	}
	if spec.Note != nil {
		// BT-68: --note APPENDS to a non-empty existing foreman_note
		// (existing + "\n\n" + new) so a second note can never silently
		// destroy the first — the old REPLACE dropped it with exit 0 and
		// no warning. --replace restores the overwrite; an absent, null
		// or empty existing note takes the new value verbatim either way
		// (no leading separator). The existing value is read through the
		// raw-row accessor (Row.String), which maps absent and null to ""
		// — foreman_note has no typed field on the row and can be any of
		// the three shapes on a seeded board.
		noteVal := *spec.Note
		if !spec.NoteReplace {
			if existing := target.String("foreman_note"); existing != "" {
				noteVal = existing + "\n\n" + noteVal
			}
		}
		if err := set("foreman_note", noteVal); err != nil {
			return nil, err
		}
	}
	if spec.BlockedReason != nil {
		if err := set("blocked_reason", *spec.BlockedReason); err != nil {
			return nil, err
		}
	}
	if spec.CompletedAt != nil {
		if err := set("completed_at", *spec.CompletedAt); err != nil {
			return nil, err
		}
	}
	// BT-037: build-location + session audit fields. set() appends the key at
	// the end of the row when it is absent (Row.SetRaw semantics) and encodes
	// the sessions list through encodeValue's []string branch, so the array
	// is written in the row's own style (compact/spaced, ASCII escapes) —
	// never hand-rolled json.Marshal output.
	if spec.Worktree != nil {
		if err := set("worktree", *spec.Worktree); err != nil {
			return nil, err
		}
	}
	if spec.Branch != nil {
		if err := set("branch", *spec.Branch); err != nil {
			return nil, err
		}
	}
	if spec.Sessions != nil {
		if err := set("sessions", *spec.Sessions); err != nil {
			return nil, err
		}
	}
	// BT-076: --deferred true|false. true writes the boolean verbatim;
	// an explicit false REMOVES the key entirely (DF-BOARDCTL-29) —
	// deleteKey reorders nothing, so the rest of the row keeps its
	// exact key order, and the surviving keys re-serialize in the row's
	// own style. A false on a row without the key is an idempotent
	// no-op (nothing reported, nothing rewritten). Unlike the string
	// flags the CLI resolves omission to nil itself (an empty flag
	// value is a parse error), so nil here really means "flag absent".
	if spec.Deferred != nil {
		if *spec.Deferred {
			if err := set("deferred", true); err != nil {
				return nil, err
			}
		} else if target.Has("deferred") {
			target.DeleteKey("deferred")
			changed = append(changed, "deferred")
			// DEFER-EVIDENCE: un-deferring removes the deferral's audit
			// keys too — the row returns to the exact shape it had before
			// it was ever deferred (the DF-BOARDCTL-29 mirror rule).
			if target.Has("defer_reason") {
				target.DeleteKey("defer_reason")
				changed = append(changed, "defer_reason")
			}
			if target.Has("defer_review_by") {
				target.DeleteKey("defer_review_by")
				changed = append(changed, "defer_review_by")
			}
		}
	}
	// DEFER-EVIDENCE invariant: audit fields belong only to deferred rows.
	if (spec.DeferReason != nil || spec.DeferReviewBy != nil) && !RowIsDeferred(target) {
		return nil, fmt.Errorf("update: --defer-reason and --defer-review-by require --deferred (nothing written)")
	}
	// DEFER-EVIDENCE: --defer-reason sets (or re-points) the deferral's
	// named blocker; --defer-review-by sets the re-triage date. set()
	// appends the key at the end of the row's order when absent, in the
	// row's own style.
	if spec.DeferReason != nil {
		if err := set("defer_reason", *spec.DeferReason); err != nil {
			return nil, err
		}
	}
	if spec.DeferReviewBy != nil {
		if err := set("defer_review_by", *spec.DeferReviewBy); err != nil {
			return nil, err
		}
	}
	// DEFER-EVIDENCE refusal: an update that DEFERS the row without a
	// reason — supplied here, or already carried by the row — is refused
	// outright with nothing written, the same discipline as --status
	// complete without --evidence-run-id.
	if spec.Deferred != nil && *spec.Deferred &&
		(spec.DeferReason == nil || strings.TrimSpace(*spec.DeferReason) == "") &&
		!target.Has("defer_reason") {
		return nil, fmt.Errorf("update: --deferred true requires --defer-reason (a deferral without a named blocker is a phantom row; nothing written)")
	}
	// --initiative: set, replace, or (with an explicit empty string) remove
	// the grouping key. Empty means "unscoped", never "the empty initiative",
	// so no row can end up carrying initiative:"" and confusing a filter.
	if spec.Initiative != nil {
		if *spec.Initiative == "" {
			if target.Has("initiative") {
				target.DeleteKey("initiative")
				changed = append(changed, "initiative")
			}
		} else if err := set("initiative", *spec.Initiative); err != nil {
			return nil, err
		}
	}
	if spec.InitiativeRefs != nil {
		if len(*spec.InitiativeRefs) == 0 {
			if target.Has(InitiativeRefsKey) {
				target.DeleteKey(InitiativeRefsKey)
				changed = append(changed, InitiativeRefsKey)
			}
		} else if err := set(InitiativeRefsKey, *spec.InitiativeRefs); err != nil {
			return nil, err
		} else {
			changed = append(changed, InitiativeRefsKey)
		}
	}
	// BT-099: --parent sets, re-points, or (with an explicit empty string)
	// removes the subtask link. The write-time gate runs BEFORE any set(),
	// so a refused link (self-parent, missing parent, complete parent,
	// cycle) writes NOTHING — the row is still the pre-write state here.
	if spec.Parent != nil {
		p := strings.TrimSpace(*spec.Parent)
		if p == "" {
			if target.Has(parentKey) {
				target.DeleteKey(parentKey)
				changed = append(changed, parentKey)
			}
		} else {
			if err := b.ValidateParentLink(id, p); err != nil {
				return nil, fmt.Errorf("update refused: %v", err)
			}
			if err := set(parentKey, p); err != nil {
				return nil, err
			}
		}
	}
	// BT-099 (panel amendment 1): --expected-files / --verify-steps REPLACE
	// their arrays inside detail.metadata. Only set("detail") after the full
	// merge succeeds, so a refused merge writes nothing (same discipline as
	// the evidence merge below).
	if spec.ExpectedFiles != nil || spec.VerifySteps != nil {
		var expected, verify []string
		if spec.ExpectedFiles != nil {
			expected = *spec.ExpectedFiles
		}
		if spec.VerifySteps != nil {
			verify = *spec.VerifySteps
		}
		merged, err := mergeDecompositionMetadata(target.Get("detail"), expected, verify, style)
		if err != nil {
			return nil, err
		}
		if err := set("detail", json.RawMessage(merged)); err != nil {
			return nil, err
		}
	}
	// DF-BOARDCTL-50: --acceptance-criteria replaces the row's criteria —
	// the missing sanctioned door this field never had (foremen refuse to
	// dispatch a row without it, so lanes hand-edited tasks.jsonl instead).
	// set() appends the key at the end of the row's order when absent and
	// encodes the free text through the row's own style, so a multi-line
	// value stays ONE physical line with \n escapes inside the string.
	if spec.AcceptanceCriteria != nil {
		if err := set("acceptance_criteria", *spec.AcceptanceCriteria); err != nil {
			return nil, err
		}
	}
	// BT-077: --pull-request/--branch-assoc/--worktree-assoc MERGE one
	// element into its dimension. Every other key on the row — including
	// the other association dimensions and the other elements of this one —
	// is preserved byte-verbatim (MergeAssociation only rewrites this
	// dimension's array); an already-present element is a no-op that
	// reports no change, so a repeated flag value stays idempotent. The
	// malformed value (a non-GitHub PR URL, "bad id!", an empty branch)
	// fails the whole update with NOTHING written — the error names the
	// dimension and the offending value.
	anyAdded := false
	for _, av := range spec.AssocValues {
		elem, verr := ValidateAssociationValue(spec.AssocDim, av)
		if verr != nil {
			return nil, verr
		}
		added, aerr := MergeAssociation(target, spec.AssocDim, elem, style)
		if aerr != nil {
			return nil, aerr
		}
		if added {
			anyAdded = true
		}
	}
	if anyAdded {
		changed = append(changed, spec.AssocDim)
	}
	// DF-BOARDCTL-13: priority goes through the SAME write-time gate as
	// create (BT-007) — bare digits ("1") and case variants ("p2") map onto
	// the canonical P0-P5 set, anything else fails the whole update with
	// create's error text and NOTHING is written. The value is stored
	// canonical, so the row's priority field keeps speaking BT-048's
	// on-disk vocabulary no matter which command wrote it.
	if spec.Priority != nil {
		p := NormalizePriority(*spec.Priority)
		if !PriorityVocabulary[p] {
			return nil, fmt.Errorf("priority %q not in vocabulary {P0,P1,P2,P3,P4,P5} (bare 0-5 are normalized; use e.g. --priority P1)", *spec.Priority)
		}
		if err := set("priority", p); err != nil {
			return nil, err
		}
	}
	// SG-126: --evidence-run-id records run evidence on an EXISTING row —
	// the update-path twin of create's --evidence-run-id. The entry merges
	// into the row's detail envelope via ParseFindingDetail/withEvidence:
	// object-form details keep every unknown key and their bytes, prose
	// details are preserved under "text", a prior identical entry makes the
	// merge idempotent, and EncodeFindingDetail renders the result in the
	// row's own style. Only set("detail") after the full merge succeeds, so
	// an encode failure leaves the row (and the changed list) untouched.
	if spec.EvidenceRunID != "" || spec.EvidenceFingerprint != "" {
		if spec.EvidenceRunID != "" {
			if err := set("evidence_run_id", spec.EvidenceRunID); err != nil {
				return nil, err
			}
		}
		pd := ParseFindingDetail(target.Get("detail"))
		evidence := EvidenceEntry{RunID: spec.EvidenceRunID, TS: now, TreeFP: spec.EvidenceFingerprint, Artifacts: spec.EvidenceArtifacts}
		if *duplicate {
			for _, existing := range pd.Finding.Evidence {
				if existing.RunID == evidence.RunID && existing.TreeFP == evidence.TreeFP && slicesEqual(existing.Artifacts, evidence.Artifacts) && existing.TaskID == "" {
					evidence.TS = existing.TS
					break
				}
			}
		}
		pd = pd.withEvidence([]EvidenceEntry{evidence})
		enc, err := EncodeFindingDetail(pd, style)
		if err != nil {
			return nil, fmt.Errorf("detail: %w", err)
		}
		if err := set("detail", json.RawMessage(enc)); err != nil {
			return nil, err
		}
	}
	if spec.InitiativeRefs != nil {
		seenRefChange := false
		for _, key := range changed {
			if key == InitiativeRefsKey {
				seenRefChange = true
				break
			}
		}
		if !seenRefChange {
			changed = append(changed, InitiativeRefsKey)
		}
	}
	if *duplicate && len(changed) == 0 && typeChangeDetail == nil {
		return changed, nil
	}
	if target.Has("updated_at") {
		if err := set("updated_at", now); err != nil {
			return nil, err
		}
	}
	// DF-BOARDCTL-29: --deferred false on a row that never carried the key
	// is an idempotent no-op (like an already-present association element,
	// above) — the deferred arm appended nothing to `changed`, so the
	// no-change gate must not refuse it; anything else without a change
	// flag still fails with the full flag list.
	if len(changed) == 0 && !spec.Normalize && len(spec.AssocValues) == 0 && spec.Deferred == nil && spec.Initiative == nil && spec.RepointCommit == "" && spec.Parent == nil && spec.ExpectedFiles == nil && spec.VerifySteps == nil {
		return nil, fmt.Errorf("update requires at least one change flag (--status/--title/--worker-status/--commit-hash/--repoint-commit/--guard/--ci/--summary/--note/--blocked-reason/--completed-at/--worktree/--branch/--session/--priority/--evidence-run-id/--deferred/--initiative/--acceptance-criteria/--pull-request/--assoc-branch/--assoc-worktree) or --normalize")
	}

	newLines := make([][]byte, len(lines))
	copy(newLines, lines)
	newLines[targetIdx] = target.Marshal(style)
	// Assert every untouched line round-trips byte-identical BEFORE writing.
	for i, l := range lines {
		if i != targetIdx && !bytes.Equal(l, newLines[i]) {
			return nil, fmt.Errorf("internal error: untouched line %d would change — update aborted (nothing written)", i+1)
		}
	}
	if err := atomicRewrite(b.tasksPath, TerminateLines(newLines)); err != nil {
		return nil, err
	}
	// README-promised audit trail, appended only after the row rewrite
	// succeeds. A status flag produces exactly one event: task_completed when
	// the write form "complete" is set, task_updated for any other vocabulary
	// value. BT-024: a commit hash is TASK-row state only — it must not
	// overwrite the header's last_commit (the board-edit drift pointer);
	// `header --set-last-commit` is the explicit drift-pointer update.
	if spec.Status != nil && !*duplicate {
		etype := "task_updated"
		if *spec.Status == "complete" {
			etype = "task_completed"
		}
		// BT-105: a completion bound to an evidence run must carry that run
		// id IN the task_completed event detail — the append-only trail is
		// the load-bearing audit surface, and without it the id the gate
		// validated survives only in the row envelope plus git-untracked
		// .gitreins/history. task_updated events keep the status-only
		// shape, and so does a completion with no run bound (e.g. the
		// legacy complete-row re-stamp path that passes gateCompletionEvidence's
		// idempotent exemption).
		detail := fmt.Sprintf(`{"status":%q}`, *spec.Status)
		if etype == "task_completed" && spec.EvidenceRunID != "" {
			detail = fmt.Sprintf(`{"status":%q,"evidence_run_id":%q}`, *spec.Status, spec.EvidenceRunID)
		}
		if _, err := b.AppendEvent(EventSpec{
			Type:   etype,
			TaskID: id,
			Detail: []byte(detail),
		}); err != nil {
			return changed, fmt.Errorf("task row updated but %s event failed: %w", etype, err)
		}
	} else if spec.Title != nil {
		// BT-060: a title rewrite is a task update — appending the
		// task_updated event here keeps the audit trail complete for a
		// title-only update (no --status). Other flag-only updates keep
		// their historical no-event behavior; the detail names the new
		// title so the trail shows WHAT the rename was.
		if _, err := b.AppendEvent(EventSpec{
			Type:   "task_updated",
			TaskID: id,
			Detail: []byte(fmt.Sprintf(`{"title":%q}`, *spec.Title)),
		}); err != nil {
			return changed, fmt.Errorf("task row updated but task_updated event failed: %w", err)
		}
	}
	return changed, nil
}

// fieldChange describes one canonicalization NormalizeTask applied (or found
// unnecessary) to a field: the raw on-disk spelling and the canonical form.
// KeyRename marks a KEY-spelling repair (BT-056) rather than a value repair:
// Old/New are then the offending and canonical KEY names. A KeyRename change
// whose Field is "key-drop" (BT-111) reports that the legacy alias key was
// DROPPED outright (the --drop-conflicting-alias policy): the canonical key
// was already present and kept its own value, so the legacy value named in
// Old was discarded, not moved.
type fieldChange struct {
	Field     string
	Old       string
	New       string
	KeyRename bool
}

// NormalizeTask is the BT-025 sanctioned fix path for read-alias drift:
// rewrite, IN PLACE on the ONE row with the given id, only the status (via
// the read-alias table) and guard_result/ci_result (via NormalizeResultValue)
// when their on-disk spelling is not already canonical. Everything else —
// key order, other fields, every other line — round-trips byte-identical
// (asserted before the atomic rewrite, same discipline as UpdateTask), and
// the topology-B line-1 header is never a normalize target.
//
// No-op safety: when every present field is already canonical (or none of
// the three fields exist) the file is NOT written at all and the returned
// changes are empty — a second --normalize run is therefore a byte-identical
// no-op (idempotent).
//
// Refusal: if a present field's value cannot be resolved (an unknown status
// such as retired/wip, or a guard/ci value outside its vocabulary),
// the whole normalize fails naming the field and offending value and NOTHING
// is written. The row keeps its dirty value: ambiguous statuses need a human
// decision, not a silent coercion. (closed no longer refuses: DF-BOARDCTL-41
// added it to the read-alias table.)
//
// Unlike UpdateTask this does NOT append an audit event and does NOT refresh
// updated_at — normalize is a pure spelling repair of values already on the
// board, not a state transition.
func (b *Board) NormalizeTask(id string, force bool) ([]fieldChange, error) {
	return b.normalizeTaskWithPolicy(id, force, false)
}

// NormalizeTaskDropConflictingAlias (BT-111) is NormalizeTask with the
// dual-key policy armed. Everything in the base contract holds — the only
// difference is the fate of a row carrying BOTH a legacy alias key (e.g.
// `acceptance`) and its canonical key (`acceptance_criteria`): where the
// base path refuses ("key already present", two values, one slot), this
// path resolves the clash by DROPPING the legacy alias key — the canonical
// key keeps its value and position, and the change is reported as a
// `key-drop` field change. Dropping discards a value, so it must be asked
// for by name (a separate method, and the CLI gates it behind
// `update --normalize --drop-conflicting-alias`); it is never a default.
func (b *Board) NormalizeTaskDropConflictingAlias(id string, force bool) ([]fieldChange, error) {
	return b.normalizeTaskWithPolicy(id, force, true)
}

// normalizeTaskWithPolicy is the shared NormalizeTask body; the write guard
// (BT-050) wraps every policy.
func (b *Board) normalizeTaskWithPolicy(id string, force, dropConflictingAlias bool) ([]fieldChange, error) {
	// BT-050: same read-modify-write shape as UpdateTask — the whole
	// classify-then-rewrite window runs under the write guard.
	var pending []fieldChange
	var normErr error
	lockErr := b.withWriteLock(b.tasksPath, func() error {
		pending, normErr = b.normalizeTaskLocked(id, force, dropConflictingAlias)
		return nil // err rides normErr; the guard must drop regardless
	})
	if lockErr != nil {
		return nil, lockErr
	}
	return pending, normErr
}

// normalizeTaskLocked is NormalizeTask's body, running under the write guard.
func (b *Board) normalizeTaskLocked(id string, force, dropConflictingAlias bool) ([]fieldChange, error) {
	lines, err := ReadJSONLLines(b.tasksPath)
	if err != nil {
		return nil, err
	}
	targetIdx := -1
	var target *Row
	if err := IterParsed(lines, func(row *Row, idx int, _ []byte) error {
		if b.skipTaskLine(lines, idx) {
			return nil // topology B: the header is not a task row
		}
		if row.String("id") != id {
			return nil
		}
		if targetIdx != -1 {
			return fmt.Errorf("task id %q appears on multiple lines (%d and %d) — refusing ambiguous normalize", id, targetIdx+1, idx+1)
		}
		targetIdx = idx
		target = row
		return nil
	}); err != nil {
		return nil, err
	}
	if targetIdx == -1 {
		return nil, fmt.Errorf("task %q not found in tasks.jsonl", id)
	}
	// BT-023 id format gate, mirroring UpdateTask (--force escape hatch):
	// normalize targets an EXISTING row, so only rows whose own id is
	// non-conforming are gated; conforming ids never hit this.
	if !force {
		if err := ValidateFleetTaskID(id); err != nil {
			return nil, err
		}
	}

	style := DetectStyle(lines[targetIdx])

	// Pass 1 — classify every present normalize target WITHOUT writing.
	// A single unresolvable value aborts the whole run before any mutation.
	var pending []fieldChange
	if raw := target.String("status"); raw != "" {
		canonical, ok, _ := ResolveStatus(raw)
		if !ok {
			return nil, fmt.Errorf("cannot normalize: status %q is not a canonical value or a known read alias — decide the correct status and set it explicitly with --status", raw)
		}
		if canonical != raw {
			pending = append(pending, fieldChange{Field: "status", Old: raw, New: canonical})
		}
	}
	for _, c := range []struct {
		key   string
		vocab map[string]bool
	}{
		{"guard_result", GuardResultVocabulary},
		{"ci_result", CIResultVocabulary},
	} {
		raw := target.String(c.key)
		if raw == "" {
			continue // absent, null, or never-run
		}
		canonical := NormalizeResultValue(raw)
		if !c.vocab[canonical] {
			return nil, fmt.Errorf("cannot normalize: %s %q is not in vocabulary {%s} — decide the correct value and set it explicitly", c.key, raw, vocabKeys(c.vocab))
		}
		if canonical != raw {
			pending = append(pending, fieldChange{Field: c.key, Old: raw, New: canonical})
		}
	}

	// BT-056: key-spelling drift — a key that merely respells a canonical one
	// (why/reasoning, acceptance/acceptance_criteria). Same discipline as
	// every other normalize target: classify first, refuse rather than
	// guess. RenameKey itself refuses the two destructive cases (canonical
	// key already present; offending key duplicated), and both abort the
	// whole run before anything is written.
	for _, k := range append([]string{}, target.Keys...) {
		canonical, ok := CanonicalKeyFor(k)
		if !ok {
			continue
		}
		pending = append(pending, fieldChange{Field: "key", Old: k, New: canonical, KeyRename: true})
	}

	// Pass 2 — nothing to rewrite: report the no-op WITHOUT touching the
	// file, so a second --normalize run is byte-identical (idempotent).
	if len(pending) == 0 {
		return nil, nil
	}

	// Pass 3 — apply the classified rewrites. The change list comes from the
	// classification pass, so only fields whose spelling actually changes
	// are reported and rewritten.
	applied := make([]fieldChange, 0, len(pending))
	for _, ch := range pending {
		if ch.KeyRename {
			if err := target.RenameKey(ch.Old, ch.New); err != nil {
				if !target.Has(ch.New) {
					// Not the dual-key clash (a duplicated or malformed row)
					// — refuse exactly as before, nothing written.
					return nil, fmt.Errorf("cannot normalize: %v", err)
				}
				// BT-111 dual-key dead-end: the canonical key is already on
				// the row, so the rename would destroy one of two values.
				if !dropConflictingAlias {
					return nil, fmt.Errorf("cannot normalize: %v — remedy: boardctl update %s --normalize --drop-conflicting-alias (drops the legacy %q key; %q keeps its value and position)", err, id, ch.Old, ch.New)
				}
				// Explicit drop policy: discard the legacy alias key; the
				// canonical key keeps its value and position.
				if derr := target.DropKey(ch.Old); derr != nil {
					return nil, fmt.Errorf("cannot normalize: %v", derr)
				}
				ch.Field = "key-drop" // report honestly: the legacy value was discarded, not moved
			}
			applied = append(applied, ch)
			continue
		}
		if err := target.SetGoValue(ch.Field, ch.New, style); err != nil {
			return nil, err
		}
		applied = append(applied, ch)
	}

	newLines := make([][]byte, len(lines))
	copy(newLines, lines)
	newLines[targetIdx] = target.Marshal(style)
	// Assert every untouched line round-trips byte-identical BEFORE writing
	// (same discipline as UpdateTask).
	for i, l := range lines {
		if i != targetIdx && !bytes.Equal(l, newLines[i]) {
			return nil, fmt.Errorf("internal error: untouched line %d would change — normalize aborted (nothing written)", i+1)
		}
	}
	if err := atomicRewrite(b.tasksPath, TerminateLines(newLines)); err != nil {
		return nil, err
	}
	return applied, nil
}

// SetResultValue writes ONE canonical result value (guard_result or
// ci_result) onto the row with the given id — REVIEW-BOARDCTL-001's
// --decide apply path. It is the update --guard/--ci machinery reduced to
// one field, with the BT-007 write-time vocabulary gate INTACT: the value
// must already be a canonical member of the named column's vocabulary
// (PASS|FAIL|SKIP / GREEN|RED|SKIP, case-tolerant on input and stored
// upper-cased by NormalizeResultValue) — this is NOT a door around the
// vocab enforcement, it is the narrow writer the sweep's decided values
// flow through. Everything else about the row — key order, other fields,
// every other line — round-trips byte-identical (asserted before the
// atomic rewrite, same discipline as UpdateTask); an id appearing on
// multiple lines is refused; no audit event is appended and updated_at is
// not touched (the sweep's report is the audit trail for the rewrite).
func (b *Board) SetResultValue(id, column, value string) error {
	var vocab map[string]bool
	switch column {
	case "guard_result":
		vocab = GuardResultVocabulary
	case "ci_result":
		vocab = CIResultVocabulary
	default:
		return fmt.Errorf("set-result-value: unknown column %q (guard_result or ci_result)", column)
	}
	canonical := NormalizeResultValue(value)
	if !vocab[canonical] {
		return fmt.Errorf("set-result-value: %s %q is not in vocabulary {%s}", column, value, vocabKeys(vocab))
	}
	var setErr error
	lockErr := b.withWriteLock(b.tasksPath, func() error {
		setErr = b.setResultValueLocked(id, column, canonical)
		return nil // err rides setErr; the guard must drop regardless
	})
	if lockErr != nil {
		return lockErr
	}
	return setErr
}

// setResultValueLocked is SetResultValue's body, running under the write guard.
func (b *Board) setResultValueLocked(id, column, canonical string) error {
	lines, err := ReadJSONLLines(b.tasksPath)
	if err != nil {
		return err
	}
	targetIdx := -1
	var target *Row
	if err := IterParsed(lines, func(row *Row, idx int, _ []byte) error {
		if b.skipTaskLine(lines, idx) {
			return nil // topology B: the header is not a task row
		}
		if row.String("id") != id {
			return nil
		}
		if targetIdx != -1 {
			return fmt.Errorf("task id %q appears on multiple lines (%d and %d) — refusing ambiguous result-value write", id, targetIdx+1, idx+1)
		}
		targetIdx = idx
		target = row
		return nil
	}); err != nil {
		return err
	}
	if targetIdx == -1 {
		return fmt.Errorf("task %q not found in tasks.jsonl", id)
	}
	style := DetectStyle(lines[targetIdx])
	if err := target.SetGoValue(column, canonical, style); err != nil {
		return err
	}
	newLines := make([][]byte, len(lines))
	copy(newLines, lines)
	newLines[targetIdx] = target.Marshal(style)
	// Assert every untouched line round-trips byte-identical BEFORE writing
	// (same discipline as UpdateTask/NormalizeTask).
	for i, l := range lines {
		if i != targetIdx && !bytes.Equal(l, newLines[i]) {
			return fmt.Errorf("internal error: untouched line %d would change — result-value write aborted (nothing written)", i+1)
		}
	}
	return atomicRewrite(b.tasksPath, TerminateLines(newLines))
}

// vocabKeys renders a vocabulary map sorted (deterministic error messages).
func vocabKeys(vocab map[string]bool) string {
	out := make([]string, 0, len(vocab))
	for k := range vocab {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// EventSpec carries the user-supplied event fields.
type EventSpec struct {
	Type       string
	TaskID     string
	Actor      string
	Detail     []byte // raw JSON payload from --detail @file (nil if unused)
	DetailText *string
	Tick       *int64
	// NoTickWrite (REVIEW-BOARDCTL-008) suppresses the BT-014 header
	// ticks_total bump for this event: board.jsonl (or tasks.jsonl on
	// topology B) keeps its bytes even when the tick would have raised the
	// CLI: `event --tick N --no-tick-write`.
	NoTickWrite bool
	// Report, when non-nil, receives one TickWriteNotice per ACTUAL header
	// ticks_total rewrite performed on this event's behalf (a no-op bump
	// reports nothing) — the CLI surfaces it as the stderr notice that
	// makes the board.jsonl rewrite observable (REVIEW-BOARDCTL-008).
	Report func(TickWriteNotice)
}

// TickWriteNotice describes one header ticks_total rewrite the event
// append path performed: which file changed and what the counter read
// before and after. Emitted only for real rewrites — a no-op bump (the
// header already at or above the tick) stays silent.
type TickWriteNotice struct {
	Path string // header file that was rewritten (board.jsonl or tasks.jsonl)
	Old  int64  // ticks_total before the rewrite
	New  int64  // ticks_total after the rewrite
}

// AppendEvent appends one event row: id = MAX(existing numeric id)+1,
// timestamp in the last row's dialect, schema/key-order mirrored from the
// last event row (unknown keys nulled, tick_number added when --tick is given
// and the mirrored row lacks it). Append-only — never rewrites events.jsonl.
// events.jsonl has no header in ANY topology, so this works unchanged on
// topology-B boards (BT-010).
//
// BT-014: a tick-bearing event is a completed tick, so the header
// ticks_total is auto-bumped to max(current, tick) — otherwise
// the counter goes stale and the very next `doctor` run fails the drift
// check. Tick-less events (plain audit rows) never touch the header.
//
// REVIEW-BOARDCTL-008: the bump REWRITES the header file as a side
// effect of appending to events.jsonl, which used to happen silently.
// appendEventLocked now reports each actual rewrite (file path +
// old->new counter) to the spec's Report func so the CLI can announce
// it on stderr; the caller-supplied NoTickWrite flag skips the bump
// entirely for callers that accept a stale counter.
func (b *Board) AppendEvent(spec EventSpec) (int64, error) {
	// BT-050: the event id is derived from MAX(existing id) — the same
	// read-derive-append shape as create's duplicate scan — so the whole
	// window runs under the write guard (two concurrent events would
	// otherwise mint the SAME id and interleave their appends). Re-entrant:
	// create/update paths already hold the guard when they call this.
	var evID int64
	var evErr error
	lockErr := b.withWriteLock(b.eventsPath, func() error {
		evID, evErr = b.appendEventLocked(spec)
		return nil // err rides evErr; the guard must drop regardless
	})
	if lockErr != nil {
		return 0, lockErr
	}
	return evID, evErr
}

// appendEventLocked is AppendEvent's body, running under the write guard.
func (b *Board) appendEventLocked(spec EventSpec) (int64, error) {
	rows, _, err := ReadAllRows(b.eventsPath)
	if err != nil {
		return 0, err
	}
	var maxID int64
	// SCHED-GAP-1572: style/timestamp template come from the last row that
	// carries a NUMERIC id — the schema every appended row must hold. A
	// legacy tail row (missing or non-numeric id) must not become the
	// template, or the new row inherits the legacy shape.
	var last *Row
	for _, r := range rows {
		if id, ok := r.Int("id"); ok {
			if id > maxID {
				maxID = id
			}
			last = r
		}
	}
	nextID := maxID + 1

	style := DefaultStyle()
	tsf := TSFormat{Layout: DefaultTSLayout}
	rawLast := rawLastLine(b.eventsPath)
	if last != nil {
		style = DetectStyle(rawLast)
		tsf = DetectTSLayout(last.String("timestamp"))
	}

	row := &Row{Keys: nil, Vals: map[string]json.RawMessage{}}
	if last != nil {
		row.Keys = append(row.Keys, last.Keys...)
		for _, k := range row.Keys {
			row.Vals[k] = json.RawMessage("null")
		}
	} else {
		row.Keys = []string{"id", "timestamp", "event_type", "task_id", "actor", "detail", "tick_number"}
		for _, k := range row.Keys {
			row.Vals[k] = json.RawMessage("null")
		}
	}
	if spec.Tick != nil && !row.Has("tick_number") {
		row.SetRaw("tick_number", json.RawMessage("null"))
	}

	etype := spec.Type
	if etype == "" {
		etype = "audit"
	}
	// BT-007: event_type is vocabulary-checked at write time — the set the
	// help text enumerates plus every type boardctl itself writes and the
	// task/tick/board lifecycle types observed on live fleet boards. Legacy
	// free-form rows already on boards are tolerated (validate does not flag
	// them); only NEW event rows are restricted.
	if !EventTypeVocabulary[etype] {
		return 0, fmt.Errorf("event type %q not in vocabulary {%s} — use one of the enumerated event_type values", etype, sortedEventVocab())
	}
	actor := spec.Actor
	if actor == "" {
		actor = "foreman"
	}
	set := func(key string, v any) error { return row.SetGoValue(key, v, style) }
	if err := set("id", nextID); err != nil {
		return 0, err
	}
	if err := set("timestamp", tsf.Now()); err != nil {
		return 0, err
	}
	if err := set("event_type", etype); err != nil {
		return 0, err
	}
	if err := set("task_id", spec.TaskID); err != nil {
		return 0, err
	}
	if err := set("actor", actor); err != nil {
		return 0, err
	}
	if row.Has("tick_number") {
		if spec.Tick != nil {
			if err := set("tick_number", *spec.Tick); err != nil {
				return 0, err
			}
		}
	}
	// detail: --detail @file (raw JSON payload embedded as an escaped string),
	// then --detail-text (plain string), else null. Single JSON-encoding,
	// matching the fleet appenders; style.ASCII escapes raw non-ASCII content.
	// embedDetail already returns the exact JSON string VALUE, so it is
	// written verbatim via SetRaw — routing it through SetGoValue would run
	// encodeValue's default branch (json.Marshal on []byte) and base64-mangle
	// the payload.
	switch {
	case spec.Detail != nil:
		row.SetRaw("detail", embedDetail(bytes.TrimSpace(spec.Detail), style))
	case spec.DetailText != nil:
		row.SetRaw("detail", embedDetail([]byte(*spec.DetailText), style))
	default:
		if err := set("detail", nil); err != nil {
			return 0, err
		}
	}
	line := append(row.Marshal(style), '\n')
	if err := appendBytes(b.eventsPath, line); err != nil {
		return 0, err
	}
	// BT-014: a tick-bearing event is a completed tick — keep the header
	// counter from going stale (doctor's drift check compares ticks_total
	// against the max event tick_number). Plain audit events do not bump.
	// REVIEW-BOARDCTL-008: --no-tick-write skips the bump entirely (the
	// operator accepts a stale counter for this event); otherwise every
	// ACTUAL rewrite is reported to spec.Report so the CLI can announce it.
	if spec.Tick != nil && !spec.NoTickWrite {
		if err := b.bumpHeaderTicksTotal(*spec.Tick, spec.Report); err != nil {
			return nextID, fmt.Errorf("event row appended but header ticks_total bump failed: %w", err)
		}
	}
	return nextID, nil
}

// embedDetail encodes detail content as the JSON-string VALUE of the detail
// field: raw := jsonString(content) makes the outer string; the content's own
// JSON quoting is preserved so decoding detail yields the original payload.
func embedDetail(content []byte, s Style) []byte {
	if len(content) == 0 {
		return jsonString("", s)
	}
	return jsonString(string(content), s)
}

// bumpHeaderTicksTotal raises the header ticks_total counter to
// max(current, n) — used after appending an event that carries a tick
// number, because such an event IS a completed tick and a stale ticks_total
// makes the very next `doctor` run fail the BT-013 drift check. No-op when
// the header already reports n or higher (never regresses the counter).
// Works on both topologies — SetHeader targets line 1 of board.jsonl (A) or
// tasks.jsonl (B).
//
// BT-037: on a HEADERLESS board there is no counter to keep fresh, so this is
// a no-op — `event --tick` must still append to such a board (the event row
// is the record), never fail because a header bump was attempted in a file
// full of task rows.
//
// REVIEW-BOARDCTL-008: when report is non-nil it is called exactly once
// per ACTUAL rewrite, carrying the header file's path and the old->new
// ticks_total — a no-op bump never calls it, so the CLI's stderr notice
// fires only when board.jsonl really changed.
func (b *Board) bumpHeaderTicksTotal(n int64, report func(TickWriteNotice)) error {
	if !b.HasHeader() {
		return nil
	}
	hdr, err := b.HeaderRow()
	if err != nil {
		return err
	}
	old := int64(0)
	if cur, ok := hdr.Int("ticks_total"); ok {
		old = cur
	}
	if old >= n {
		return nil
	}
	// The counter bump is the actual tick-bearing header write. Stamp last_tick
	// in the header's detected timestamp dialect alongside it; an out-of-order
	// tick remains a no-op, preserving the existing no-rewrite contract.
	lastTick := b.headerTSFormat(hdr).Now()
	if _, err := b.SetHeader(HeaderUpdate{TicksTotal: &n, LastTick: &lastTick}); err != nil {
		return err
	}
	if report != nil {
		report(TickWriteNotice{Path: b.HeaderPath(), Old: old, New: n})
	}
	return nil
}

// HeaderUpdate carries --set fields (nil pointer = untouched).
type HeaderUpdate struct {
	TicksTotal *int64
	TicksIdle  *int64
	LastCommit *string
	LastTick   *string
}

// SetHeader rewrites ONLY the header row — line 1 of board.jsonl (topology A)
// or line 1 of tasks.jsonl (topology B) — with the given --set fields; every
// untouched header field keeps its verbatim bytes and any other lines
// round-trip byte-identical (asserted before the atomic write). On every
// successful mutation header updated_at is refreshed or added (BT-024) in the
// header's own timestamp dialect — sampled from its existing updated_at, else
// another timestamp field on the header, else the spec default — so the
// header's staleness never misleads drift consumers. Nothing is written when
// validation fails.
//
// BT-037: on a HEADERLESS board (no board.jsonl, line 1 of tasks.jsonl is an
// ordinary task row) this REFUSES with ErrNoHeader — the whole point of the
// function is byte-preserving surgery on non-target rows, and rewriting line 1
// there would corrupt a task. The refusal is unconditional, below the
// task-shape guard, so no topology verdict can route a header key into a row
// that carries id/title/status.
func (b *Board) SetHeader(u HeaderUpdate) ([]string, error) {
	if !b.HasHeader() {
		return nil, b.noHeaderError()
	}
	// BT-050: the header rewrite is a read-modify-write like update — run
	// it under the write guard. Re-entrant: AppendEvent's tick bump lands
	// here while create/update already hold the guard.
	var changed []string
	var hdrErr error
	lockErr := b.withWriteLock(b.headerPathFor(), func() error {
		changed, hdrErr = b.setHeaderLocked(u)
		return nil // err rides hdrErr; the guard must drop regardless
	})
	if lockErr != nil {
		return nil, lockErr
	}
	return changed, hdrErr
}

// setHeaderLocked is SetHeader's body, running under the write guard.
func (b *Board) setHeaderLocked(u HeaderUpdate) ([]string, error) {
	headerPath := b.headerPathFor()
	lines, err := ReadJSONLLines(headerPath)
	if err != nil {
		return nil, err
	}
	headerIdx := -1
	var header *Row
	for i, l := range lines {
		if len(bytes.TrimSpace(l)) == 0 {
			continue
		}
		row, err := ParseRow(l)
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", filepath.Base(headerPath), i+1, err)
		}
		header = row
		headerIdx = i
		break
	}
	if header == nil {
		return nil, fmt.Errorf("%s is empty", filepath.Base(headerPath))
	}
	// BT-037 hard guard: never stamp header keys into a row that carries task
	// identity keys. Belt and braces behind HasHeader — if a board was
	// classified topology B because line 1 was unparseable at resolve time
	// yet parses now as a task row, this still refuses before any mutation.
	if rowIsTaskShape(header) {
		return nil, fmt.Errorf("%w: line %d of %s is the TASK row %q (it carries id/title/status) — refusing to write header keys (ticks_total/ticks_idle/last_commit/last_tick/updated_at) into a task row",
			ErrNoHeader, headerIdx+1, filepath.Base(headerPath), header.String("id"))
	}
	if u.TicksTotal == nil && u.TicksIdle == nil && u.LastCommit == nil && u.LastTick == nil {
		return nil, fmt.Errorf("header requires at least one --set flag (--set-ticks-total/--set-ticks-idle/--set-last-commit/--set-last-tick)")
	}
	style := DetectStyle(lines[headerIdx])
	var changed []string
	set := func(key string, v any) error {
		if err := header.SetGoValue(key, v, style); err != nil {
			return err
		}
		changed = append(changed, key)
		return nil
	}
	if u.TicksTotal != nil {
		// BT-007: header counters are non-negative by definition — a
		// negative value is rejected at write time.
		if *u.TicksTotal < 0 {
			return nil, fmt.Errorf("--set-ticks-total: %d is negative — header counters must be >= 0", *u.TicksTotal)
		}
		if err := set("ticks_total", *u.TicksTotal); err != nil {
			return nil, err
		}
	}
	if u.TicksIdle != nil {
		if *u.TicksIdle < 0 {
			return nil, fmt.Errorf("--set-ticks-idle: %d is negative — header counters must be >= 0", *u.TicksIdle)
		}
		if err := set("ticks_idle", *u.TicksIdle); err != nil {
			return nil, err
		}
	}
	if u.LastCommit != nil {
		if err := set("last_commit", *u.LastCommit); err != nil {
			return nil, err
		}
	}
	if u.LastTick != nil {
		if err := set("last_tick", *u.LastTick); err != nil {
			return nil, err
		}
	}
	// BT-024: every successful header mutation stamps updated_at (refreshing
	// it, or adding it when the header never carried the key) so the header's
	// own freshness never goes stale. The dialect is sampled from the header's
	// existing updated_at, falling back to any other header timestamp field
	// and then the spec default.
	if err := set("updated_at", b.headerTSFormat(header).Now()); err != nil {
		return nil, err
	}
	newLines := make([][]byte, len(lines))
	copy(newLines, lines)
	newLines[headerIdx] = header.Marshal(style)
	for i, l := range lines {
		if i != headerIdx && !bytes.Equal(l, newLines[i]) {
			return nil, fmt.Errorf("internal error: untouched line %d of %s would change — header update aborted (nothing written)", i+1, filepath.Base(headerPath))
		}
	}
	if err := atomicRewrite(headerPath, TerminateLines(newLines)); err != nil {
		return nil, err
	}
	return changed, nil
}
