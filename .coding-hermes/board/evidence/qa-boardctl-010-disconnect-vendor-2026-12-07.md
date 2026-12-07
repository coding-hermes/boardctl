# QA-BOARDCTL-010 status evidence — disconnect cut honors vendor/, module-lookup death never grades OK (2026-12-07)

## Fix delivered (harness, agent-side chaos-disconnect)
1. AC1: the cut env no longer forces GOFLAGS=-mod=mod unconditionally —
   `disc_goflags=-mod=mod; [ -f vendor/modules.txt ] && disc_goflags=-mod=vendor`, and
   the cut invocation uses `GOFLAGS=$disc_goflags GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local`.
   On vendored trees (boardctl ships vendor/) the cut now exercises the tree's own
   dependency mode instead of defeating it. (Diff visible in bunker-qa.sh; this harness
   is an unversioned host path — the fix is also exercised by the committed regression
   test named below.)
2. AC2: new grading arm ordered BEFORE the rc=0 OK arm:
   `elif grep -q 'module lookup disabled' "$LOGD/disc.log"` →
   `cell chaos-disconnect INFO "disconnect cut not exercised: harness defeated vendor/ —
   go module resolution died under GOPROXY=off (rc=$disc_rc): ..."` — never OK
   "fails fast on disconnect".

## Proof (test_bunker_qa_boardctl_batch_cells.sh, fragment drives of the rendered arm)
- Disc.log fixture = the row's measured shape (NETWORK_CUT_APPLIED, go: downloading ...,
  "module lookup disabled by GOPROXY=off", FAIL [setup failed], 2 ok packages) with
  rc=1 → grades the named INFO; "fails fast on disconnect" is unreachable (drive asserted).
- Healthy pass (NETWORK_CUT_APPLIED + ok packages, rc=0) still grades
  INFO "passes with network cut (no network dep)" — no regression.
- Rendered-text assertions: vendor/modules.txt check present; tree-aware GOFLAGS used;
  module-lookup arm ordered before the OK pass arm; rendered script parses (bash -n).
- Product offline-cleanliness re-confirmed this tick (the row's counter-proof, refreshed):
  `GOFLAGS=-mod=vendor go build ./...` at HEAD → rc=0; full build of the v0.8.1 tree
  under the same env → rc=0.

## Not yet satisfied (AC3/AC4)
"Re-run the boardctl battery on a clean JIT agent (FULL battery, no -short/-run)" with
post-fix disc.log package counts — the clean-machine battery cannot run while the QA
lane is paused (build-loop-paused-lanes.json). Row kept open for that battery evidence;
AC1 and AC2 are delivered and proven at the harness level.
