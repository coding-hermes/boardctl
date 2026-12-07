# QA-BOARDCTL-027 close evidence — lint cell lock isolation + collision grading (2026-12-07)

Harness: /home/kara/.hermes/scripts/bunker-qa.sh (agent-side lint cell).

## Fix delivered
1. Battery-unique cache isolation: the lint run now executes as
   `( GOLANGCI_LINT_CACHE="$LOGD/.golangci-cache" $LINT_CMD )` — the default
   ~/.cache/golangci-lint lock (shared by every golangci-lint process on the agent)
   is no longer shared across cells/batteries, removing the collision vector that
   aborted rc=3 'parallel golangci-lint is running' with no lint analysis.
2. One collision-retry: on rc=3 + collision text, wait
   `${BUNKER_QA_LINT_COLLISION_BACKOFF:-20}s` and retry once with a second
   battery-unique cache dir, appending both runs to lint.log.
3. Dedicated grading arm BEFORE the rc=0 OK arm: a collision that survives the retry
   grades `cell lint UNVERIFIED "golangci-lint lock collision survived the isolated-cache
   retry (rc=3, ...) — NO lint analysis ran in this cell; harness UNVERIFIED, never a
   lint verdict (QA-BOARDCTL-027)"` — never OK, never a product lint verdict.

## Proof (test_bunker_qa_boardctl_batch_cells.sh, 24 checks green)
- Rendered-arm text assertions: cache isolation present; collision arm ordered before
  the rc=0 OK arm; backoff env-tunable.
- Functional drives of the rendered fragment (cell() stubbed, stub golangci-lint on PATH):
  - run 1 collides (rc=3), retry reruns clean → verdict `lint OK golangci-lint run (rc=0)`
    and lint.log carries BOTH the collision lines and the real analysis lines
    ("2 issues found in analysis ... real analysis ran") — the clean rerun shows a real
    golangci-lint analysis in lint.log (AC2/AC3).
  - always-colliding stub → verdict `lint UNVERIFIED ... lock collision survived the
    isolated-cache retry` — no OK path exists on a lock failure (AC3).
- Rendered script parses: `bash -n` on the full generated remote script → OK.

AC1 (reproduce on a fresh JIT agent) is the row's own measured premise at filing
(qa battery 2026-11-26, rc=3 with no lint lines) and is unchanged; the fix removes the
shared-cache vector that produced it.
