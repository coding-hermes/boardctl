# QA-BOARDCTL-006 status evidence — JSONL board state surface is corruption-APPLICABLE + real probe verdict (2026-12-07)

## Why boardctl graded N/A
The QA-CRIER-8-R2 JSONL/append-log scan excludes `./.coding-hermes/*` because for most
fleet repos that tree is harness bookkeeping — but boardctl's PRODUCT state is JSONL
boards UNDER .coding-hermes/ (.coding-hermes/board/tasks.jsonl etc.), so its
state-snapshot-text.txt came up empty and the cell fell through to
N/A "no db/state files in repo".

## Fix delivered (harness + repo)
- Harness: third candidate stream `state-snapshot-board.txt` (*.jsonl/*.ndjson under
  .coding-hermes/ at depth 3) and a corruption-cell admission block that accepts a board
  surface ONLY through the same source-reference rule the cell already prefers
  (state_ref must find the repo's own code opening it) — bookkeeping in repos that never
  read the surface stays excluded. N/A wording updated to name the gate.
- Repo (.qa/chaos-probes/corruption.sh): the harness's project-probe hook (which REPLACES
  the generic truncate/restart logic) is now wired for boardctl. Because boardctl's bare
  CLI start legitimately does not read boards (a generic start-based control would grade
  a false silent-success), the probe exercises the real corruption contract: clean
  control must validate rc=0 (else exit 2, attribution impossible), then two damage arms
  on disposable copies — torn line (half-byte cut of tasks.jsonl) and malformed record
  ({not json appended) — must each be LOUDLY detected by `boardctl validate -C` (rc!=0);
  a silent rc=0 clean-validate on damaged input is SDK misbehavior (exit 1 = FAIL).

## Proof — live runs on this host
- Clean control: `bin/boardctl validate -C <copy>` rc=0.
- Torn arm: validate rc=1, "RESULT: FAIL (1 error(s), 14 warning(s))".
- Malformed arm: validate rc=1, "RESULT: FAIL (1 error(s), 16 warning(s))".
- Probe verdict: `both damage arms detected loudly — torn-line: validate rc=1
  (RESULT: FAIL (1 error(s), 14 warning(s))); malformed-line: validate rc=1
  (RESULT: FAIL (1 error(s), 16 warning(s)))` → rc=0 → the harness grades
  `cell chaos-corruption OK "project probe: ..."`, a REAL verdict instead of N/A.
- Harness admission drive (rendered fragment, test_bunker_qa_boardctl_batch_cells.sh):
  a source-referenced .coding-hermes/board/tasks.jsonl fixture is admitted
  (SF=.coding-hermes/board/tasks.jsonl KIND=text) while an unreferenced one stays
  excluded — 24 checks green overall.

## Not yet satisfied
"The next boardctl QA battery must show a real chaos-corruption verdict" (cell-level, on
a clean JIT agent) — the battery cannot run while the QA lane is paused
(build-loop-paused-lanes.json). The probe + admission are delivered and the real verdict
was produced live above; row kept open for the battery-cell confirmation. (The probe's
FAIL arm is its documented exit-1 contract on silent wrong-success; the INFO arm is the
clean-control environment-gap exit — neither was force-triggered live.)
