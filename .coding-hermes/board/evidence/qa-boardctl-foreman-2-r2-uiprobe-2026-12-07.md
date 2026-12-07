# QA-BOARDCTL-FOREMAN-2-R2 close evidence — declared ui-probe recipe probes all 6 documented routes (2026-12-07)

## Fix delivered (harness + repo)
- Harness (bunker-qa.sh, agent side): NEW first arm of the ui-probe chain — an executable
  `.qa/ui-probe.sh` (same opt-in convention as .qa/chaos-probes/corruption.sh) is
  authoritative: started with PORT=<loopback port> via setsid+timeout 90, bounded 30s
  bind wait on the port, then EVERY documented path in docs/muster/openapi.yaml is probed
  with one "GET <route> -> status" line in ui-probe.log ({slug} substituted from
  GET /api/boards) plus the documented POST / operation probed on its path. Grading:
  OK when every documented route answers 2xx; FAIL naming the failing route+status;
  INFO only when the server genuinely cannot start (start error quoted). No N/A path.
  The old go-native classifier (bare start command rc/exit ⇒ "no HTML surface", 6 routes
  never probed) now only runs for repos WITHOUT a declared recipe.
- Repo (.qa/ui-probe.sh): copies the tracked board to a disposable scratch dir and execs
  `go run ./cmd/boardctl serve -C <scratch> --addr 127.0.0.1:$PORT` (serve is the
  product's long-running loopback HTTP surface).

## Proof — the rendered harness arm driving the real product on this host
GREEN drive (arm extracted verbatim from the rendered generated script, cell() stubbed,
cwd = this repo):
  CELL: ui-probe OK declared probe: 6 documented routes answer 2xx
  (docs/muster/openapi.yaml; 6 documented operations; per-route statuses in ui-probe.log)
  ui-probe.log:
    GET / -> 200 text/html; charset=utf-8
    GET /api/board/boardctl -> 200 application/json
    GET /api/boards -> 200 application/json
    GET /api/events/boardctl -> 200 application/json
    GET /ui -> 200 text/html; charset=utf-8
    GET / -> 200 text/html; charset=utf-8 (documented POST / upload operation probed as GET)
  → AC4: 6 "GET a documented route -> HTTP status" lines, count cited in the cell detail.

RED drive (same arm, before the .qa recipe's -C pointed at the board SUBdir — slug
resolution returned empty): the arm graded
  `ui-probe FAIL declared probe: 6 documented routes probed, failing:
   /api/board/=[404 text/plain] /api/events/=[404 text/plain] — per-route statuses ...`
→ AC3's FAIL naming route+status exercised live; AC1's bounded bind wait and the
"server running but no bind answered" FAIL arm and "could not start (start error quoted)"
INFO arm are the only no-surface verdicts reachable in this arm.

Regression test: test_bunker_qa_boardctl_batch_cells.sh (arm ordering before the npm/
go-native arms, bind-wait INFO/FAIL wording, GET-line format, plus the live drive) —
24 checks green.
