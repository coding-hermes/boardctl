# Changelog

## v0.9.1 — 2026-12-08

This release carries the user-facing fixes that landed after v0.9.0, so
the published asset now matches what the README documents as first-class.
The cited short SHAs are the individual change commits.

### Fixes

- `event`: `--evidence-run-id` and `--detail-text` now keep both bodies in
  any flag order (`d02e2c7`, QA-BOARDCTL-029): passing `--evidence-run-id`
  together with `--detail-text` silently dropped the text body, and the
  reverse order misparsed `--detail-text` as a positional. The event
  detail now carries both the run id and the text regardless of order,
  pinned by a committed regression test covering both orders and the
  `--flag=value` spellings. Known residual: `--detail @file` combined
  with `--evidence-run-id` still drops the file body (tracked on
  QA-BOARDCTL-029's recovery row).
- qa-harness: the chaos-corruption probe resolves the boardctl binary by
  build-or-fallback with absolute paths and a module-correct working
  directory (`ae4f621`, QA-BOARDCTL-028), so a fresh battery grades a
  real damage verdict naming both arms instead of the empty
  module-not-found environment gap; the clean-control failure path now
  surfaces the underlying command error text instead of an empty string.

## v0.9.0 — 2026-12-07

This release carries the user-facing changes that landed after v0.8.1, so
the published asset now matches what the README documents as first-class.
The cited short SHAs are the individual change commits.

### Features

- `update <id> --normalize --drop-conflicting-alias` (`6ae420b`, BT-111): a
  row carrying BOTH a legacy alias key and its canonical key (e.g.
  `acceptance` + `acceptance_criteria` with different values) made
  `--normalize` a dead end — the refusal said "decide which value survives
  by hand". The new policy flag resolves the clash: the legacy alias key is
  dropped, the canonical key keeps its value and position, and `validate`
  then reports the row canon-clean. The flag is meaningful only with
  `--normalize` (alone it is a usage error), and the refusal message plus
  the validate drift census now name the exact remedy command.
  Plain-alias rows and all non-clash refusal paths are byte-identical to
  before.

### Fixes

- freshness: the stale-binary warning now names a repair that actually
  repairs the deployed copy (`742cfcc`, BT-112): "stage the released asset +
  SHA256SUMS into dist/ and run make install (make build refreshes only the
  repo copy)". The previous hint suggested `make build`, which refreshes
  only the repository copy and never the installed binary.

## v0.8.1 — 2026-12-06

This release carries the one user-facing fix that landed after v0.8.0, so
the published asset now matches what the README documents as first-class.
The cited short SHA is the individual change commit.

### Fixes

- create/update: `--evidence-run-id` now persists on the row (`3992b58`):
  `create --evidence-run-id X` and `update --evidence-run-id Y` write the
  top-level `evidence_run_id` key on the task row instead of landing the run
  id only inside `detail.evidence[]` — the machine-resolvable binding that
  evidence-bound completions (TR-251 style) read from the row.

## v0.8.0 — 2026-12-05

This release carries the five user-facing changes that landed after v0.7.0,
so the published asset now matches what the README documents as
first-class. The cited short SHAs are the individual change commits.

### Features

- `show <id> --json` emits the full task-row object (`dc33cfe`): the bare
  `--json` arm returns exactly ONE task-row JSON object (top-level "id"),
  not a bare array.
- `show <id> --events --json` restores the BT-099 thread array (`3f903a9`):
  the comment thread as ONE stable JSON array
  [{event_id, ts, author, body, in_reply_to}], event-id order; a row with
  no comments emits `[]` and exits 0. Text surfaces unchanged.

### Fixes

- serve: `/api/boards` and `/api/board/{slug}` now agree on one snapshot
  (QA-BOARDCTL-008) (`d8bff8a`): the list endpoint answers from the same
  frozen startup snapshot as the detail endpoint and the /ui island — a
  row created while serve runs appears only after refresh = re-upload or
  restart, exactly as the README documents.
- serve: neutralized and degenerate folder-upload parts are reported
  (QA-BOARDCTL-025) (`8591d94`): rewritten or rejected upload parts are
  carried into the report instead of vanishing silently.
- serve: neutralized zip entries surface in the upload report (`943504a`):
  `../` entries safeJoin neutralizes into the extraction root now produce
  a report-level upload_notice naming the entry, instead of a clean
  report with a stderr-only warning.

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

## v0.6.0 — 2026-11-22

This release contains 121 commits since v0.5.0 (114 non-merge, 13 material),
summarized by the commit categories below. The cited short SHAs are taken
directly from the release range (`git log v0.5.0..HEAD --oneline`).

### Features

- Typed board rows: rows now carry a typed discriminator with templates that
  define required list metadata (BT-098) (`269add6`); the follow-up metadata
  fixes are under Fixes below.
- Initiative grouping extended: initiative cross-repo
  refs (BT-092) (`baf6348`) and aggregate per-initiative totals across umbrella
  and child boards (BT-093) (`4c50aeb`).
- Serve: gzip compression middleware for the `/ui` and API endpoints
  (PERF-001) (`bf17d57`).
- `make dep-check`: a report-only build-set dependency-currency gate (BT-89)
  (`d6fef4d`).

### Fixes

- Typed rows: persist the row discriminator across list/round-trips (BT-098)
  (`53e22fc`).
- Typed rows: preserve stored list metadata on `--meta` update
  (DF-BOARDCTL-56) (`c86f635`).
- Board guard: refuse defer fields on a non-deferred row (DF-BOARDCTL-55)
  (`e9cf518`).
- Board completion: collapse a duplicate completion into an idempotent no-op
  (DF-BOARDCTL-53) (`aa924a2`).
- Board guard: sanction/normalize `created_at_source` with a structured
  `ci_result` (DF-CRIER-508) (`d9d54ff`).
- Evidence gate: read the stored verdict at completion — refuse runs graded for
  another task or commit (INFRA-LORE-045) (`cca45c8`).
- GitReins: restore the tier-2 judge lane after the fireworks suspension
  (DF-BOARDCTL-060) (`c8b5e69`).
- Covercheck: print the measured total at 3 decimals so a boundary failure
  never shows two equal numbers (`5119929`).

### Excluded from these notes

As bookkeeping, not release surface: 73 `board`, 12 `chore`, 6 `test`, 4
`docs`, 2 `evidence`, 1 `dogfood`, and 3 untyped follow-up commits (the
QA-BOARDCTL-005 lint pass and its READMEFences allowlist arm, plus the
DF-BOARDCTL-54 README drift fix), plus 7 merge commits — 108 of the 121. The
release itself contains every commit reachable from the tag.

### Notes

- No breaking changes. Rollback target: `v0.5.0`.

## v0.5.0 — 2026-11-15

This release contains 60 commits since v0.4.0 (60 non-merge, 2 material),
summarized by the commit categories below. The cited short SHAs are taken
directly from the release range (`git log v0.4.0..HEAD --oneline`).

### Features

- `boardctl list --actionable` adds an actionable work view, backed by the same
  pending-and-not-deferred predicate `stats` uses; plain `list` output is
  unchanged, and the new view is documented in the CLI usage, the README, and
  the `boardctl-usage` skill (`c119774`).

### Internal

- Tier-1 secret scanning unblocked so GitReins can judge board rows cleanly
  (`.gitleaks.toml`) (`93b50bf`).

### Excluded from these notes

As bookkeeping, not release surface: 28 `chore`, 9 `qa`, 9 `board`, 6 `docs`,
4 remaining `ops`, and 2 harness-evidence commits (59 of the 60). The release
itself contains every commit reachable from the tag.

### Notes

- No breaking changes. Rollback target: `v0.4.0`.

## v0.4.0

- graph-aware ready/direction dispatchability views (BT-097) and next-selection starvation fix (deferred rows)
- hook support, evidence enforcement, initiative metadata (BT-098 wave), QA battery and releng hardening

## v0.3.0 — 2026-11-09

This release contains 53 commits since v0.2.0 (51 non-merge, 12 material),
summarized by the commit categories below. The cited short SHAs are taken
directly from the release range (`git log v0.2.0..HEAD --oneline`).

### Features

- `boardctl next-id` allocates the next free board id without a read-then-write
  race (`5a4fbda`).
- DEFER-EVIDENCE: a deferral now carries `defer_reason` and
  `defer_review_by`, the audit keys a deferral owes (`1cda136`).
- Initiative: a first-class grouping key so work can be scoped and rolled up
  across a board (`cbd817a`).
- Coverage floor gate (`make cover-check`) with reviewable floors — total 80%,
  per-package 60%, `internal/secretscheck` exempt (`56418f5`, `1a57984`,
  `0b820c2`).
- Canon: sanction the premise-probe key, which accounted for 52 of 55
  warnings on the code-factory board (`39eb2f7`).

### Fixes

- BOARD-GUARD-003: refuse a symbolic commit hash and validate evidence-run-id
  provenance before a row is accepted (`79ebc73`).
- Guard: raise `guards.hook_timeout` to 1020s so it sits above
  `test_timeout` (fail-open risk, BT-088) (`6cefd6c`).
- Lint: pin the golangci config to the repo root and gate vendored configs, so
  `go_lint` no longer aborts on `vendor/*.go` commits (BT-087) (`fec2b4a`).
- Coverage: honor the coverage-floor override in `cover-check` and drop the
  undocumented `MIN_PACKAGE_COVERAGE` override in `cmd/covercheck`
  (`d446cf2`, `d772169`).
- Generated artifacts (render fixture, tests) are deterministic and no longer
  churn the tree (BT-84) (`2a7ef7f`, `d7ea140`).
- Gitleaks: anchor the `sk-api-key` regex to a non-alnum boundary so mid-word
  matches stop raising false findings (BT-83) (`236bed7`).
- Tests: stop the suite pinning the host's temp-root spelling (`d051111`).

### Documentation

- `docs/cli`: name `--initiative`/`--clear-initiative` in both usage surfaces
  (`6268f6f`).
- Dependency-currency audit: the build set is current; graph residue is
  justified (`77b0b56`).
- README-health findings filed from a read-through of the install, release and
  command surfaces (`779325c`).

### Maintenance

- Board, QA, dogfood, specification and release-readiness evidence across the
  release range, including BT-083 through BT-102 filings, the 2026-11-08 QA
  battery, dogfood run 28 (DEFER-EVIDENCE + BOARD-GUARD-003), and the
  `[ci skip]` gitignore rescue classes (`037835f`, `9482755`, `abfa33d`,
  `fc60955`, `67328f1`, `f251101`, `39efb5b`).
- Board/harness bookkeeping commits are not listed individually.

## v0.2.0

This release contains 143 commits since v0.1.11, summarized by the commit
categories below. The cited short SHAs are taken directly from the release
range (`git log v0.1.11..HEAD --oneline`).

### Features

- Scoped status normalization and report verification counts (`e81a8c8`,
  `cd2eebf`).
- Tree evidence provenance (`9e3723e`).
- Acceptance-criteria writes through boardctl (`7d65737`).
- Degraded board reads (`5e66cd6`).

### Fixes

- Vendored dependencies for offline tests (`3e71129`).
- Release install-mode and missing-assets handling (`2d6d9d3`, `d2e38fb`,
  `1a5d1cd`).
- Atomic event repair and rewrite behavior (`0c3ef82`, `ef1fcd6`, `a5c3593`).
- Event-field preservation and normalize-board refusal diagnostics
  (`de3383d`, `8076308`).
- Go toolchain security pin (`fbcc6a4`).
- Tracked-cache test coverage and cleanup (`446baed`, `1a890b2`).

### Documentation

- Refined install evidence and dogfood records (`96fe1e3`, `5a4f1dd`).
- Documented degraded reads, command-surface drift, release-contract drift,
  and the Go toolchain floor (`882af6b`, `b04d88e`, `5db74b5`, `0b09c7c`,
  `09e00a2`, `ec5d086`, `9315266`, `7138683`).
- Documented board commands, repair behavior, fixture counts, header fields,
  update semantics, and event flags (`c1dd660`, `0a7a1c4`, `9eaf3e5`,
  `195eeba`, `c573466`, `a9d8357`, `8cec2a1`, `58e11d2`, `0b69cfe`).
- Added release/install documentation for v0.1.11 (`f6d54e6`, `7149ad0`).

### Maintenance

- Board, QA, dogfood, release-readiness, and foreman evidence updates across
  the release range, including `865c2f8`, `60f6b14`, `232ac56`, `dc97f8b`,
  `11ac9b0`, `d863d33`, and `e76c28d`.
- Security, dependency, and repository-hygiene maintenance, including
  `0804cd2`, `900b7b5`, `a9fdd69`, and `8de9710`.
- Merge and closeout maintenance for completed work, including `227494b`,
  `51d08ad`, `e9d50f3`, `102e8c0`, `75dfb45`, `baa17cf`, and `4468779`.
