# BT-108 evidence — v0.8.1 cut (foreman tick boardctl-foreman-2026-12-06-11-29-38)

Row: BT-108 — cut v0.8.1 so the published asset carries the top-level
`evidence_run_id` binding the README documents (fix 3992b58 landed post-v0.8.0-tag).

## Cut chain (AC1)

- Cut commit `5ae9176bfb2caacffdb46ca74e7a56e2d6b07744` on main: README pin +
  both `/releases/download/` URLs at v0.8.1 (grep v0.8.0 in README.md = 0 hits;
  `make version-check VERSION_TAG=v0.8.1` green) + CHANGELOG v0.8.1 section.
- Push receipt: `8ee370e..5ae9176 main -> main`; post-push parity
  `git rev-list --left-right --count origin/main...HEAD` = `0 0`.
- Tag: annotated `v0.8.1`, tag object `429b38b`, peels to `5ae9176`
  (`git ls-remote origin 'refs/tags/v0.8.1*'` readback). Cut via the org
  tag-push Multi-Arch workflow (multiarch.yml → coding-hermes/.github
  go-multiarch.yml@917f3216) — the only sanctioned cut path.

## CI (AC4) — exact-SHA runs, all terminal success at 5ae9176

| Workflow | Ref | Run id | Conclusion |
|---|---|---|---|
| Multi-Arch (release build) | v0.8.1 | 47646148347 | success |
| Multi-Arch | main | 47646144454 | success |
| CI (lint+test) | main | 47646143799 | success |

## Downloaded-asset verification (AC2, AC3)

- `gh release download v0.8.1` → `boardctl_linux_amd64` (8741026 bytes) +
  `SHA256SUMS`; `sha256sum -c --ignore-missing SHA256SUMS` → `OK`.
- Asset sha256: `20fedbc4c4e6b933152c2f1a747f60c976a0a2c701c70321d8f2e06c85e30004`
  (SHA256SUMS entry matched).
- `go version -m boardctl_linux_amd64`: mod `github.com/coding-hermes/boardctl v0.8.1`,
  `vcs.revision=5ae9176bfb2caacffdb46ca74e7a56e2d6b07744` (== tag commit ==
  origin/main at cut), `vcs.modified=false`.
- `./boardctl_linux_amd64 version` → `boardctl version v0.8.1`.

## Asset-binary probe (AC2) — scratch board, ASSET binary not a repo build

- `create --id PROBE-EVR-AC2 --evidence-run-id probe-run-ac2` → rc=0; row on
  disk carries TOP-LEVEL `"evidence_run_id": "probe-run-ac2"` (jq readback of
  tasks.jsonl — not detail.evidence[]).
- `update PROBE-EVR-AC2 --evidence-run-id probe-run-ac2b` → rc=0; top-level
  key re-binds to `probe-run-ac2b` (jq readback).

## Release object

- Published, `isDraft=false`, 8 assets (7 platforms + SHA256SUMS).
- Body backfilled from the CHANGELOG v0.8.1 section (notes-only, tag and
  assets untouched); readback byte-identical modulo the forge's trailing
  newline; body sha256 `e9757469d7afc6cb786369a2da4f3225baa8fe576823bb24bd37f68ed07f420f`.

## GitReins judge (run 2026-12-06/9ddb3db1, graded tip 5ae9176)

- Tier 2: PASS — all three criteria verified (README pin/URLs, CHANGELOG
  section citing 3992b58's write.go/keys.go change + round-trip test, pushed
  tip == origin/main == tag peel).
- Tier 1: tests-arm FAIL — `TestBT057StaleBinaryForeignRepoSilent`,
  `TestBT057SkipVarSilencesRealBinary`: `stdout must stay byte-identical, got
  "boardctl version v0.8.1"`. Attribution: TAG-STATE, not this diff.
  - The cut diff is docs-only (`git diff --name-only 8ee370e..5ae9176` =
    CHANGELOG.md, README.md; zero Go paths).
  - Reproduced identically by the judge at the v0.8.0 cut commit (`got
    "boardctl version v0.8.0"`) and by this tick at HEAD: once HEAD is
    tagged, releaseVersion()'s module-tag fallback (cmd/boardctl/main.go)
    reports the tag; the BT-057 tests pin `dev`.
  - Hosted CI — the tests authority — is green at the exact cut SHA
    (47646143799), because hosted checkouts fetch no tags.
  - Overall verdict: FAIL (split tier2-PASS/tier1-tag-state), disclosed here.
  - Follow-up filed: BT-110 (make BT-057 freshness tests tag-state-aware).
- fix_verification: 0 findings.

## Install refresh (BT-109 pattern, recurring drift QA-BOARDCTL-019)

At tick start `~/.local/bin/boardctl` was a `version dev` blob and
`~/go/bin/boardctl` was v0.7.0. Both reinstalled from the checksum-verified
v0.8.1 asset (`make install DIST=<verified assets>` + direct copy): both now
print `boardctl version v0.8.1`, both sha256-match the SHA256SUMS entry
`20fedbc4…`.

## Local installs at close

Both deployed copies verified v0.8.1 / sha-matched immediately before this
closeout commit.
