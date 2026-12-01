# README-014 — initiatives surface verified against the PUBLISHED current-release asset (2026-12-01)

Row claimed v0.4.0 as the asset to verify; README.md:17 now names v0.6.0, so verification ran
against v0.6.0 (the asset a fresh user actually gets).

Asset identity (downloaded 2026-12-01):
- https://github.com/coding-hermes/boardctl/releases/download/v0.6.0/boardctl_linux_amd64
- sha256sum -c --ignore-missing SHA256SUMS -> boardctl_linux_amd64: OK
- ./boardctl_linux_amd64 version -> boardctl version v0.6.0
- go version -m -> mod v0.6.0, vcs.revision=55100783843c860a4b1bec9cbf34e79793d1bacf

The six commands from README's "### Initiatives" fenced block, run verbatim (-C ~/proj -> a fresh
scratch board created by the SAME v0.6.0 asset via `init`), all exit 0:

1. create --id FEAT-9 --title "arm the leg" --initiative lane-hooks   rc=0
   ("created task FEAT-9 (appended to .../tasks.jsonl)")
2. update FEAT-9 --initiative lane-hooks                              rc=0
   ("updated task FEAT-9: initiative, updated_at")
3. update FEAT-9 --clear-initiative                                   rc=0
   ("updated task FEAT-9: initiative, updated_at")
   (FEAT-9 re-scoped with cmd 2's form so the read commands below have the documented subject)
4. list --initiative lane-hooks --json                                rc=0 (FEAT-9 row returned)
5. initiatives                                                        rc=0
   ("lane-hooks  1  1  0  pending=1")
6. initiatives --json --status pending                                rc=0
   ([{"initiative":"lane-hooks","total":1,"actionable":1,...}])

make version-check on the edited tree: ok (TestVersioncheck 0.015s).

AC 4 note: BT-092 and BT-093 (the initiative-surface feature gaps this row said must stay open)
are already complete on the board (initiative_refs + umbrella rollup landed), so nothing is held
open by this close.

VERDICT: the initiatives surface is published, documented accurately, and works end-to-end on the
asset the README tells users to install. Row closes verified-working; no source change needed.
