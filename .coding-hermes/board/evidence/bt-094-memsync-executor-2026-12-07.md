# BT-094 status evidence — mem-sync executor reuse fix delivered; gateway restart pending (2026-12-07)

## Diagnosis (agent/memory_manager.py in /home/kara/.hermes/hermes-agent)
The gateway rebuilds CLI agents every few minutes (agent-cache idle eviction →
release_soft → shutdown_all → _drain_sync_executor). EVERY rebuilt MemoryManager lazily
created its OWN DaemonThreadPoolExecutor(max_workers=1, thread_name_prefix="mem-sync").
After each manager's teardown, the old worker thread lingers while its FIFO tail drains
(a provider call can take ~30s under the stuck-call gate) and lingers FOREVER when a
provider call never returns — Python cannot stop a thread; the drain deliberately
abandons it (daemon thread, bounded accounting). Live measurement this tick: the
gateway process (pid 2312001, up ~45h) carried 15 mem-sync_0 threads at first census,
decaying to 9 as recent recreations' tails drained — every manager lifecycle had been
minting a fresh single-worker executor; the family is the leak. (The
process-wide _StuckCallGate landed earlier already bounds concurrent orphans; the
remaining defect was the per-recreation executor mint itself.)

## Fix delivered (patch committed in the hermes-agent checkout)
One background sync executor per PROCESS (module-level shared DaemonThreadPoolExecutor,
max_workers=_MAX_INFLIGHT_CALLS=16 — preserving the gate's concurrency semantics;
daemon workers; per-task contextvars copied by DaemonThreadPoolExecutor.submit so
sharing across profiles/managers is safe):
- _submit_background / flush_pending use the shared executor; each manager's
  _shutting_down flag still rejects its own late submissions.
- _drain_sync_executor no longer shuts the executor down (it stays alive for the next
  manager); it drains only THIS manager's tracked futures with the same bounded
  accounting, and the drain snapshot now carries mem_sync_threads.
- New metric `mem_sync_thread_count()` (AC3): live mem-sync thread census, included in
  shutdown_drain_state and importable for the memory watchdog.
Worker count now tracks peak concurrent background calls (bounded by the inflight cap),
not the number of manager lifecycles: steady state = 1 idle worker, census <= 1.

## Tests (red/green, hermes-agent venv pytest)
- NEW tests/agent/test_memory_sync_executor_reuse.py (2 tests):
  - 6 rebuild cycles share ONE executor (identity across managers + module singleton),
    thread family bounded, every write ran on a mem-sync worker, metric matches census.
  - shutdown_all keeps the executor alive for the next manager; drain snapshot exposes
    the mem_sync_threads metric.
  RED on HEAD (git stash of the patch): both tests fail (per-manager executors, no
  shared executor, no metric). GREEN with the patch: pass.
- Existing tests/agent/test_memory_stalled_background_call.py (8 tests): all pass with
  the patch; the one thread-exit assumption updated to the shared-executor contract
  (idle per-manager workers no longer exist by design).
- ruff clean on the touched files; wider tests/agent run hits PRE-EXISTING collection
  errors in test_ssl_transport_contracts.py / test_vault_key_storage.py (unrelated,
  present at HEAD).

## Not yet satisfied (AC4 + AC1-live)
"Prove on a restarted gateway: after >=2h uptime the thread-aware census returns 1" —
requires a gateway restart (reinstall from the patched checkout) which is deferred: the
live gateway (pid 2312001) is the configured standing browser's session host and was NOT
restarted this tick. Row kept OPEN with the restart dependency named; census at patch
time: 9 mem-sync threads (decaying), expected 1 after restart + 2h uptime.
