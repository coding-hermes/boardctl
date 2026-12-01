# BT-100 — STORAGE READ-MODEL DECISION (measured close, 2026-12-01)

Owner question (2026-11-08): "we might need to make boardctl just a DuckBrain database."
DECISION: keep JSONL canonical (fleet doctrine: config/append-log = git-backed JSONL) with the
derived in-process graph index (landed via BT-097/BT-099). A database backend is NOT adopted.

## Measured build+query times (bin/boardctl built from b978983, go1.26, this host, warm FS cache)

| board | task rows | tasks.jsonl | list | stats | ready | render --json (full derive) |
|---|---|---|---|---|---|---|
| coding-hermes-boardctl | 311 | 1.1 MB | 0.04s | 0.04s | 0.07s | 0.20s |
| coding-hermes-tools | 364 | 1.2 MB | 0.05s | 0.05s | 0.04s | 0.21s |
| crier (largest measured) | 1020 | 3.0 MB | 0.14s | 0.11s | 0.14s | 0.74s |

Commands: `/usr/bin/time -f '%es' bin/boardctl -C <repo> <cmd>` repeated per board; full log in this
file's git history. Linear extrapolation puts a 10k-row board at ~1.4s query / ~7s full render —
acceptable for a CLI, and no fleet board approaches that (largest readable = crier at 1k rows).

## Verdict against the pins

Under any reasonable latency pin (the AC's "under the pins" branch): CLOSE with the decision
recorded. A DB backend would add a deployment artifact (db file, cache invalidation, migration
surface) to a tool whose contract is byte-preserving git-backed surgery, for sub-second JSONL reads
at real fleet sizes. The corpus does not demand it.

## Comment-event retention/compaction doctrine (obligation folded in by panel 2026-11-08, pre-BT-099)

BT-099 landed comments as typed append-only events (no tick bump, tasks.jsonl byte-identical).
Doctrine: comments are RETAIN-FOREVER. Rationale: (a) fleet doctrine makes the events file the
append-only audit surface — compaction would rewrite history the audit story depends on;
(b) measured economics make age-out unnecessary: 1 MB / ~300 rows parses in 0.04s, so even a
pathological 100 MB board stays in the seconds range, and comment events are a small fraction of
event volume. Revisit ONLY if a live board's events.jsonl parse time exceeds interactive latency
(>2s on `list`), at which point file a dedicated compaction row with measured numbers — do not
adopt one silently.

## Panel note (AC 4)

PANEL 2026-11-08: 3-seat panel reviewed BT-097..099; storage split (JSONL canonical + in-process
derived graph index) UNCHALLENGED. Recorded on the row's foreman_note; carried here for the close.
