# QA-BOARDCTL-019 close evidence — deployed binary repair verified (2026-12-07)

Row: tier-2 judge agent rebuilt from HEAD and overwrote the live ~/.local/bin/boardctl
deployment during fix_verification. The live damage was repaired by the parent lane
(fresh HEAD build installed over the stale Dec-6 build); this tick independently
verified the repaired deployment:

1. HEAD-stamped build: `strings ~/.local/bin/boardctl | grep -m1 e8eb45b`
   → e8eb45b866cae293293f9b555e87197e9369f1c5  (HEAD of this repo at verification time)
   Installed binary mtime Dec 7 06:26 (replaces the Dec-6-06:57 stale build).
2. Serves real commands against the canonical board:
   - `boardctl show QA-BOARDCTL-019 -C <repo>` → full JSON row (read path works).
   - `boardctl ready --json -C <repo>` → {"board": ".../coding-hermes-boardctl/.coding-hermes/board/tasks.jsonl", "verb": "ready", "total_ready": 0, ...} (real dispatchability census).
   - `boardctl validate -C <repo>` → RESULT: OK (16 warning(s)) over tasks.jsonl/events.jsonl/board.jsonl.
3. `cmp` of the deployed binary against a REBUILD made this tick differs at byte 321 —
   expected, not a defect: this tick's rebuild carries a dirty-tree VCS stamp
   (untracked .qa/ probe files), the deployed build was made from the clean HEAD tree.
   The HEAD-stamp string (arm 1) is the build identity, and it matches HEAD exactly.

Residual: the row's systemic arm (judge/fix-verification sandboxing so a judge run
cannot overwrite PATH-visible deploy targets) is tracked by the row's own AC and
remains harness-owner work; the deployment damage itself is repaired and verified.
Per the close contract for this row, the repair verification above is the accepted
closure evidence.
