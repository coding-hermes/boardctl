## v0.7.0 — 2026-12-01

This release contains 124 commits since v0.6.0 (114 non-merge, 13 material +
2 product-path follow-up sweep commits), summarized by the commit categories
below. The cited short SHAs are taken directly from the release range
(`git log v0.6.0..HEAD --oneline`).

### Features

- Board subtasks, comments and decomposition metadata (BT-099) (`ccd6338`):
  rows can carry parent/subtask edges, discussion threads, and decomposition
  bookkeeping, with the CLI/HTTP surfaces and doctrine gates following the
  typed-row invariant.
- `create --deliver / --deliver-mode` routing hints on board rows (CF-530)
  (`3597404`): rows can record the lane they should be delivered to, consumed
  by the delivery dispatcher.

### Fixes

- Deployed-install safety: `make install` refuses without staged release
  assets — no from-HEAD fallback (RELEASE-2026-11-16-02) (`fdd8234`).
- serve: a same-identity zip upload no longer shadows the `-C` board in
  `/api/boards` (QA-BOARDCTL-015) (`0d5a407`).
- Keys/doctrine: sanction the project canon key (BT-104) (`b06eb10`) and the
  singular initiative key (DF-BOARDCTL-061) (`0047514`).
- Metadata gates made fail-closed and symmetric: `decompose` warns on
  untyped-parent metadata (DF-BOARDCTL-063) (`9676d1d`), `create --meta` on an
  untyped row refuses like `update` (DF-BOARDCTL-064) (`725fd3f`), and
  `create` warns on undeclared metadata keys, symmetric with `update`
  (DF-BOARDCTL-58) (`f23a2aa`).
- Evidence: `task_completed` event detail carries the evidence run id
  (BT-105) (`ff3e129`).
- Evidence gate: refuse `--record-debt` against a foreign reader-schema
  baseline (INT-CI-746) (`8c7e0e2`).
- Test-infra: the CF-530 CLI test builds its own binary in-test, no prebuilt
  `../../bin/boardctl` requirement (INT-CI-747) (`4ff2ac0`).

### Orphan temp sweeps (BT-106 / QA-BOARDCTL-020)

- serve: sweep orphaned `boardctl-serve-*` upload temp roots at serve start
  (`c690b95`) and at in-process server construction (`b0b3bd`), closing the
  leak where one in-process upload cell roots per process accumulated orphaned
  temp dirs.

### Performance

- Fuse first-value JSONL decode via caller-supplied `InputOffset`
  (PERF-002) (`8256c01`): `ParseRow` no longer pays a redundant probe decode.

### Known issues (open at notes-publication time, 2026-12-02T00:20:06Z)

Derived live from the project board at edit time
(`boardctl -C /home/kara/coding-hermes-boardctl list --status pending --json`):
21 pending rows, including the tracking row for this very notes fix
(RELEASE-2026-12-01-03, resolved by this update). The material open rows, one
line each:

Owner-gated / routed outside this repository (no boardctl code change fixes them):

- BT-094 (P1): the Hermes gateway recreates its mem-sync executor roughly
  every 9 minutes and leaks a thread each time (701 threads measured
  2026-11-29, worse than the 300 at filing) — fix surface is the gateway
  runtime, owner-gated (Bane / hermes infra).
- BT-095 (P2): nothing reaps a finished browser (one stale headless Chrome
  accumulated 211 processes / 10.9 GB) — routed to the ops/browser-harness
  lane.
- QA-BOARDCTL-019 (P2): a GitReins tier-2 judge run rebuilt boardctl from its
  own HEAD and overwrote the live installed binary during fix_verification —
  routed to the gitreins lane (judge write-scope sandboxing).
- DF-BOARDCTL-066 (P2): executable-install verification on a fresh bunker was
  skipped and remains blocked on bunker disk capacity.

QA-harness coverage gaps (fix surface is the external QA battery, routed to
bunker-foreman):

- QA-BOARDCTL-011 (P2): the QA ci-pass fast-path runs only ci.yml, so the
  tag-triggered multiarch release workflow — the path that builds these
  assets — is never exercised by QA.
- QA-BOARDCTL-006 (P3): chaos-corruption is graded N/A for boardctl because
  the harness looks for db/state files and does not recognize JSONL boards.
- QA-BOARDCTL-010 (P3): chaos-disconnect grades against a -mod=mod artifact,
  so the network cut is never exercised for vendored repos.
- QA-BOARDCTL-FOREMAN-2-R2 (P3): the QA ui-probe never starts the serve
  process, so the six documented HTTP routes go unprobed.
- QA-BOARDCTL-009 (P4): the QA upgrade cell picks the second-newest tag
  instead of the newest ancestor tag of the tested HEAD, so the shipped
  upgrade path is never exercised.
- QA-BOARDCTL-018 (P4): the QA lint cell pins golangci-lint v2.12.2 while CI
  runs v2.15.0, so a newer-linter finding can pass QA and fail CI.

Documentation debt (P4/P5 by the project's doc-severity policy):

- DOC-42 (P4): `normalize-statuses` is not documented at the README front
  door.
- README-015 (P4): the README's review procedure pins VERSION_TAG=v0.1.11 and
  the install-check drift table carries stale v0.1.11 values.
- README-020 (P4): `boardctl evidence baseline --record`, the remedy the
  doctor debt metric implies, is undocumented in the README.
- README-017 / README-022 / README-023 / README-025 / README-026 (P5): README
  polish — vendor gates undocumented, version examples still name v0.1.11, no
  table of contents, umbrella census fixture-count semantics unstated, and the
  import board-scope refusal undocumented.

Product-surface findings (P5, low severity, in-repo):

- QA-BOARDCTL-008: `serve`'s /api/boards counts read live from disk while
  /api/board/{slug} serves the frozen startup snapshot, so the list can report
  open=1 for a board whose detail page shows 0 rows.
- QA-BOARDCTL-023: neutralized/rejected zip-upload entries are invisible to
  the HTTP uploader (the warning rides server stderr only).

The full open-row census (all 21 pending rows with acceptance criteria and
evidence) lives on the project board.

**Full Changelog**: https://github.com/coding-hermes/boardctl/compare/v0.6.0...v0.7.0
