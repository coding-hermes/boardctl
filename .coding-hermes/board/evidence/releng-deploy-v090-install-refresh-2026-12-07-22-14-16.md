# RELEASE-2026-12-07-02 — installed boardctl copies refreshed to published v0.9.0

Tick: boardctl-foreman-2026-12-07-22-14-16 (foreman-self wave, row 1 of 2).
Supersedes `.coding-hermes/board/evidence/boardctl-ops-2026-12-07-18-59-42.md`
(commit 169d3b5) as the authoritative installed-copy freshness record: that
pass measured both copies stale at v0.8.1; this pass performed the refresh.

## Provenance of the installed binaries (staged-asset flow, NOT from-source)

The repo's staged `dist/` held STALE assets (mtime 2026-12-07 09:36, both
pre-dating the v0.9.0 publish at 2026-12-07T18:31:48Z). Installing from the
stale stage would have re-created the drift this row files, so the stage was
refreshed from the published release first (the Makefile `install` target's
documented contract, README `## Install`):

```bash
gh release download v0.9.0 --repo coding-hermes/boardctl \
  --pattern boardctl_linux_amd64 --pattern SHA256SUMS --dir dist/ --clobber
make install                              # -> /home/kara/.local/bin/boardctl
make install INSTALL_DIR=$HOME/go/bin     # -> /home/kara/go/bin/boardctl
```

Checksum gate inside `make install` (both runs): `boardctl_linux_amd64: OK`.
`install` refuses with the no-assets staging recipe when `dist/SHA256SUMS`
is absent (BT-042 dirty-build guard), so no from-HEAD build occurred.

## Acceptance readback (version checks, not recipe exit codes)

Captured 2026-12-07 22:25 UTC (`TZ=UTC stat`, `go version -m`):

| path | version | mtime (UTC) | vcs.revision | vcs.modified |
|---|---|---|---|---|
| /home/kara/.local/bin/boardctl | boardctl version v0.9.0 | 2026-12-07 22:25:15 | 8e26d2eb3d16821319a72d4a3983e687e6b5903b | false |
| /home/kara/go/bin/boardctl | boardctl version v0.9.0 | 2026-12-07 22:25:30 | 8e26d2eb3d16821319a72d4a3983e687e6b5903b | false |

- Both mtimes post-date the publish 2026-12-07T18:31:48Z. AC-1, AC-2 met.
- `go version -m` on both binaries additionally binds
  `vcs.time=2026-12-07T18:19:37Z` (the release build), consistent with the
  published asset, not a checkout rebuild. AC-3 met.
- `make install-check` (run per INSTALL_DIR): ok version == v0.9.0; ok module
  version == v0.9.0; ok vcs.modified=false; ok vcs.revision 8e26d2e… is an
  ancestor of v0.9.0 — both targets green. AC-4 met (staged-asset flow with
  checksum verification; acceptance is the version readback above, per
  QA-BOARDCTL-017 the recipe's success line is not the evidence).
- AC-5 met by this note (both paths, versions, mtimes recorded) plus the
  supersede statement above.
