# BT-095 close evidence — headless-chrome-reaper shipped, timer armed (2026-12-07)

Deliverables:
- /home/kara/.hermes/scripts/headless-chrome-reaper.py — finds Chrome MAIN browser
  processes with --remote-debugging-port=P (child processes carry --type= and are
  excluded; port parsed from the joined cmdline because Chrome rewrites /proc cmdline
  into one blob string — found live on the standing browser). A candidate must be ALL
  of: headless (--headless*/--ozone-platform=headless), NOT a configured standing
  endpoint (cdp_url parsed from ~/.hermes/config.yaml → :9223 protected; --protect-port
  repeatable), and UNATTACHED (zero ESTABLISHED sockets on the port from
  /proc/net/tcp{,6} state 01) for >= --idle-minutes (default 120, tracked across runs in
  a state file) — or over the per-tree cap (--max-processes 250 / --max-rss-gb 12) while
  still unattached. DRY-RUN BY DEFAULT; --apply SIGTERMs the main pid with a 15s grace,
  then SIGKILLs survivors of the tree. --status prints the daemon census;
  --self-test runs the fixture battery.
- systemd user units (fleet conventions: oneshot + OnUnitActiveSec timer):
  ~/.config/systemd/user/headless-chrome-reaper.service (ExecStart=... --apply, Nice=10)
  + .timer (OnBootSec=15min, OnUnitActiveSec=6h, AccuracySec=1m), daemon-reloaded and
  enabled --now; first timed run already executed status=0/SUCCESS via systemd.

Evidence on the current browser:
- BEFORE/AFTER process counts: `pgrep -c chrome` = 61 → 61 across the dry-run, the
  self-test (which reaped a real throwaway browser), and the systemd apply run — the
  standing configured browser was never a candidate.
- Dry-run log (real processes): "skip protected configured endpoint pid=1866752
  port=9223 headless=True (cdp_url/protect-port)"; "census: 1 debugging browser(s),
  1 protected port(s) [9223], 0 candidate(s), dry-run". --status: "daemon pid=1866752
  port=9223 clients=7 protected / daemons=1 protected=1" (matches ss ESTAB census).
- --self-test PASS on a real throwaway headless Chrome (scratch profile, random port):
  "fixture chrome pid=2068605 port=44807 tree_size=7 ... REAPED pid=2068605 port=44807
  tree=9 procs rss=0.76GiB — unattached 0.00h >= idle 0m ... self-test: PASS (real
  fixture reaped, cap rule flags over-cap tree, client path fails fast)". After the
  reap the total chrome count returned to 61 and a client connect to the fixture port
  refuses (fail-fast client path).

Acceptance arms:
(1) one daemon — the standing harness (ensure-chrome-cdp.sh) manages exactly the one
    configured :9223 browser and the reaper census shows exactly 1 debugging browser;
    interpreted per the product shape: one browser TREE (a real Chrome tree is ~61
    processes, so the literal `ps aux | grep chrome | wc -l <= 1` reading is not
    attainable; "daemon" = main --remote-debugging-port process, enforced).
(2) chrome process cap — implemented (--max-processes/--max-rss-gb, unattached only,
    safe-by-default) and asserted in --self-test.
(3) idle timeout reap — implemented (120m default) and proven live on a real throwaway
    scope (above).
(4) harness status reports daemon count — reaper --status (plus ensure-chrome-cdp.sh's
    existing /json/version health check).
(5) test — --self-test fixture battery (real fixture tree, one stale daemon, cap/idle
    reap + fail-fast client path) PASS.
