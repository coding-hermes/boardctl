package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"
)

// ---------- PERF-002: fused first-value JSONL decode ----------
//
// Pre-PERF-002, ParseRow decoded every line's first JSON value TWICE: once
// through its own token walk, then again inside checkOneValuePerLine, whose
// probe decoder re-decoded the value from byte 0 only to recover the end
// offset. ParseRow now passes its own dec.InputOffset() into
// checkOneValuePerLine, so the first value is decoded exactly once per line.
//
// The invariants these tests pin:
//   - the caller-supplied offset equals the offset the old probe decoder
//     computed (end of the first value, just past the closing '}') for every
//     line that reaches the helper;
//   - ParseRow's diagnostics are BYTE-IDENTICAL to the pre-PERF-002
//     classification (an in-test oracle keeps the old probe logic and format
//     strings verbatim);
//   - the offset is load-bearing: feeding it minus one rejects a valid row,
//     so a future regression that passes a wrong offset cannot pass silently.

// perf002WalkOffset mirrors ParseRow's decoder usage exactly (open '{' token,
// key/value loop, closing '}' token) and returns dec.InputOffset() after the
// walk completes — the offset ParseRow hands to checkOneValuePerLine.
func perf002WalkOffset(t *testing.T, line []byte) (int64, bool) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return 0, false
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return 0, false
	}
	for dec.More() {
		if _, err := dec.Token(); err != nil {
			return 0, false
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return 0, false
		}
	}
	if _, err := dec.Token(); err != nil { // consume closing '}'
		return 0, false
	}
	return dec.InputOffset(), true
}

// perf002ProbeOffset is the PRE-PERF-002 way of finding the first value's end:
// a fresh decoder decoding the whole value from byte 0.
func perf002ProbeOffset(t *testing.T, line []byte) (int64, bool) {
	t.Helper()
	probe := json.NewDecoder(bytes.NewReader(line))
	probe.UseNumber()
	var first json.RawMessage
	if err := probe.Decode(&first); err != nil {
		return 0, false
	}
	return probe.InputOffset(), true
}

// perf002ProbeClassify is the PRE-PERF-002 classification, kept verbatim
// (probe-relative offsets and the old format strings) as the equivalence
// oracle for the fused path's diagnostics.
func perf002ProbeClassify(line []byte, probeOff int64) error {
	tail := line[probeOff:]
	rest := bytes.TrimSpace(tail)
	if len(rest) == 0 {
		return nil
	}
	at := int(probeOff) + (len(tail) - len(bytes.TrimLeft(tail, " \t\r\n")))
	next := json.NewDecoder(bytes.NewReader(rest))
	next.UseNumber()
	var second json.RawMessage
	err := next.Decode(&second)
	switch {
	case err == nil:
		detail := fmt.Sprintf("a second JSON value starts at byte %d: %s", at, diagnosticSnippet(rest))
		if more := bytes.TrimSpace(rest[next.InputOffset():]); len(more) > 0 {
			detail = fmt.Sprintf("a second JSON value starts at byte %d with further data after it: %s", at, diagnosticSnippet(rest))
		}
		return fmt.Errorf("%w (a fused record — %s): %s", ErrMultipleJSONValues, oneObjectPerLineHint, detail)
	case errors.Is(err, io.ErrUnexpectedEOF) || isEOFJSONErr(err):
		return fmt.Errorf("%w (a fused, damaged record — %s): the value after the first object is incomplete at byte %d: %v: %s",
			ErrMultipleJSONValues, oneObjectPerLineHint, at, err, diagnosticSnippet(rest))
	default:
		return fmt.Errorf("%w (%s): %s at byte %d is not a second JSON value: %v",
			ErrTrailingData, oneObjectPerLineHint, diagnosticSnippet(rest), at, err)
	}
}

// TestPERF002ParseRowDecodesFirstValueOnce proves the single-decode path: for
// every corpus line the caller-supplied offset equals the probe decoder's
// offset, ParseRow's verdict is byte-identical to the pre-PERF-002 oracle,
// and the direct seam call agrees.
func TestPERF002ParseRowDecodesFirstValueOnce(t *testing.T) {
	cases := []struct {
		name  string
		line  string
		class string // valid | fused | damaged | trailing | unreachable
	}{
		{name: "valid control", line: gr150RowA, class: "valid"},
		{name: "valid with trailing whitespace", line: gr150RowA + "  \t", class: "valid"},
		{name: "valid nested + unicode escapes", line: `{"id":"P2-A","detail":{"nested":[1,2,{"k":"v"}]},"note":"caf\u00e9 \u2026"}` + " ", class: "valid"},
		{name: "two objects fused with no separator", line: gr150RowA + gr150RowB, class: "fused"},
		{name: "two objects fused space separated", line: gr150RowA + " " + gr150RowB, class: "fused"},
		{name: "three objects fused (further data)", line: gr150RowA + gr150RowB + gr150RowC, class: "fused"},
		{name: "fused event tail", line: gr150Ev1 + gr150Ev2, class: "fused"},
		{name: "fused tail truncated second event", line: gr150Ev1 + `{"id":3,`, class: "damaged"},
		{name: "unterminated second object", line: gr150RowA + " " + `{"id":"GR150-B"`, class: "damaged"},
		{name: "malformed tail", line: gr150RowA + "oops", class: "trailing"},
		{name: "malformed object tail", line: gr150RowA + "{oops}", class: "trailing"},
		{name: "tail after whitespace", line: gr150RowA + "  \t" + "oops", class: "trailing"},
		// Lines that never reach the helper: ParseRow's own token walk fails
		// first (truncated object keeps its EOF-class diagnostic; a
		// non-object first value fails the '{' check).
		{name: "truncated single object", line: `{"id":"GR150-A"`, class: "unreachable"},
		{name: "first value not an object", line: `["x"] y`, class: "unreachable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := []byte(tc.line)
			_, err := ParseRow(line)

			if tc.class == "unreachable" {
				if err == nil {
					t.Fatalf("ParseRow(%q) accepted the line, want the walk's own rejection", tc.line)
				}
				if IsAmbiguousLineErr(err) {
					t.Fatalf("ParseRow(%q) err = %v, want the walk's own diagnostic (not the fused/trailing class)", tc.line, err)
				}
				return
			}

			walkOff, ok := perf002WalkOffset(t, line)
			if !ok {
				t.Fatalf("walk replica did not complete on %q", tc.line)
			}
			probeOff, ok := perf002ProbeOffset(t, line)
			if !ok {
				t.Fatalf("probe decoder could not decode the first value of %q", tc.line)
			}
			// The single-decode contract: ParseRow's own decoder position is
			// exactly the end-of-first-value offset the old probe computed.
			if walkOff != probeOff {
				t.Fatalf("caller offset %d != probe offset %d on %q — the fused path would misclassify the tail", walkOff, probeOff, tc.line)
			}

			want := perf002ProbeClassify(line, probeOff)
			if tc.class == "valid" {
				if err != nil {
					t.Fatalf("ParseRow(%q) = %v, want a clean parse", tc.line, err)
				}
				if want != nil {
					t.Fatalf("oracle misclassified a valid line: %v", want)
				}
			} else {
				if err == nil {
					t.Fatalf("ParseRow(%q) accepted the line — want a rejection", tc.line)
				}
				if !IsAmbiguousLineErr(err) {
					t.Fatalf("ParseRow(%q) err = %v, want the fused/trailing class", tc.line, err)
				}
				if err.Error() != want.Error() {
					t.Fatalf("ParseRow diagnostic changed:\n  got:    %s\n  oracle: %s", err, want)
				}
			}

			// The seam itself, driven exactly the way ParseRow drives it.
			got := checkOneValuePerLine(line, walkOff)
			if (got == nil) != (want == nil) || (got != nil && got.Error() != want.Error()) {
				t.Fatalf("checkOneValuePerLine(line, offset) = %v, want the oracle's %v", got, want)
			}

			// Negative control: the offset is load-bearing. One byte short
			// makes the object's own closing '}' the leftover, so a future
			// regression that passes a wrong offset rejects VALID rows.
			if tc.class == "valid" {
				if bad := checkOneValuePerLine(line, walkOff-1); !errors.Is(bad, ErrTrailingData) {
					t.Fatalf("off-by-one control: checkOneValuePerLine(line, %d-1) = %v, want ErrTrailingData", walkOff, bad)
				}
			}
		})
	}
}

// TestPERF002DiagnosticMessagesUnchanged pins the exact human-written text of
// the two rejection classes (offsets/snippets computed, stdlib error wording
// derived live) — a rewording must fail here even if the test oracle above is
// edited in lockstep with the source.
func TestPERF002DiagnosticMessagesUnchanged(t *testing.T) {
	t.Run("fused complete second value", func(t *testing.T) {
		want := fmt.Sprintf("multiple JSON values on one physical line (a fused record — %s): a second JSON value starts at byte %d: %s",
			oneObjectPerLineHint, len(gr150RowA), gr150RowB)
		_, err := ParseRow([]byte(gr150RowA + gr150RowB))
		if err == nil {
			t.Fatal("ParseRow accepted a fused line")
		}
		if err.Error() != want {
			t.Fatalf("fused diagnostic changed:\n  got:  %s\n  want: %s", err, want)
		}
	})
	t.Run("trailing data", func(t *testing.T) {
		var second json.RawMessage
		dec := json.NewDecoder(bytes.NewReader([]byte("oops")))
		decodeErr := dec.Decode(&second)
		if decodeErr == nil {
			t.Fatal("premise: decoding \"oops\" must fail")
		}
		want := fmt.Sprintf("trailing data after the JSON object (%s): %s at byte %d is not a second JSON value: %v",
			oneObjectPerLineHint, diagnosticSnippet([]byte("oops")), len(gr150RowA), decodeErr)
		_, err := ParseRow([]byte(gr150RowA + "oops"))
		if err == nil {
			t.Fatal("ParseRow accepted a trailing-data line")
		}
		if err.Error() != want {
			t.Fatalf("trailing-data diagnostic changed:\n  got:  %s\n  want: %s", err, want)
		}
	})
}
