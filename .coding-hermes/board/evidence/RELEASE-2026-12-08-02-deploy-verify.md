# RELEASE-2026-12-08-02 — deploy verification evidence (tick boardctl-foreman-2026-12-11-01-51-45)

Row: DEPLOY installed boardctl copies stale after v0.9.1 cut.
Graded commit: 9bc4915a7cf64b016f22c1092e6f979b76415457 (== origin/main at close).
GitReins evidence run: .gitreins/history/2026-12-11/ec0f069c (judge verdict 82853bc4, overall PASS, pass_class=degraded — tier2 reviewer LLM 429-saturated, coverage item ungraded). Second verdict ec85ea22 from `gitreins task complete` (PASS, degraded, same cause).

## Live command proof (captured this tick)

1. `make install` → exit 0. Output: "install: verifying dist/boardctl_linux_amd64 against dist/SHA256SUMS … boardctl_linux_amd64: OK … installed to /home/kara/.local/bin/boardctl".
2. `make install-check RELEASE_TAG=v0.9.1` → exit 0. version == v0.9.1, module version == v0.9.1, vcs.modified=false, vcs.revision fdc33c03987573e2a6d44fe7b51d646db5c6bab3 ancestor of v0.9.1.
3. `boardctl version` (PATH → /home/kara/.local/bin/boardctl) → "boardctl version v0.9.1".
4. `/home/kara/go/bin/boardctl version` → "boardctl version v0.9.1".
5. Fresh login shell `bash -lc 'command -v boardctl && boardctl version'` → /home/kara/.local/bin/boardctl, "boardctl version v0.9.1".

Disclosure: `make install` was re-run as part of THIS row's own acceptance criterion 1 (idempotent re-install of the same v0.9.1 release asset; RELEASE-2026-12-09-01 criterion 5's no-ride-along hash check still to be quoted at that row's close).
