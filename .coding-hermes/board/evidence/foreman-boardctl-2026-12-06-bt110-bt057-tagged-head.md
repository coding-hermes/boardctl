# BT-110 — BT-057 freshness tests: tagged-HEAD vs untagged proof

Tick: boardctl-foreman-2026-12-06-12-15-03 (foreman: glm-5.3-flash @ api_server)
Worker seat: glm-5.3-flash @ zai-glm (billing_base_url https://api.z.ai/api/coding/paas/v4, verified live in Hermes state.db session_model_usage while running; session local-ec64ea6c700474ef1f898433d249549dc9d7ae36642b0ed2b3232f48ba5b9761). No morph/fallback reroute.

## Defect

`releaseVersion()` (cmd/boardctl/main.go:1990) prefers a tag-shaped module version.
Both BT-057 binary tests build the probe with only `-X main.buildCommit=<fake>`,
so on a checkout whose HEAD sits exactly on a semver tag, `go build` embeds the
tag itself and the pinned `boardctl version dev\n` assertion fails. Untagged
HEADs embed a pseudo-version (rejected by moduleVersionRe) and fall through to
"dev", masking the defect on CI and untagged trees.

## Worker change (commit 25c97202c845f8c4e60afd5e97e6f14dc111e9c9)

Single file: cmd/boardctl/bt057_freshness_test.go (+17/-5).
Both binary tests now stamp `-X main.version=v0.0.1` (strictly tag-shaped, wins
releaseVersion()'s TOP precedence branch ahead of the toolchain-embedded module
version) and assert `boardctl version v0.0.1\n`. Comments updated.
TestBT057RunWiresFreshnessBeforeDispatch, main.go, releaseVersion() untouched.

Sanctioned-literal deviation (evidence-backed, accepted): the brief's literal
`v0.0.0-test` does NOT match moduleVersionRe `^v\d+\.\d+\.\d+$` (prerelease
suffix), so at a tagged HEAD the embedded module tag still wins branch 2 and
the sanctioned literal reproduces the defect under the "fix" (probe prints
`boardctl version v0.8.1 (build v0.0.0-test)`). The stamp must itself be
strictly tag-shaped; the worker proved both claims live at a pristine v0.8.1
clone and used `v0.0.1`.

## Foreman verification (all runs -count=1, run by the foreman this tick)

| Arm | Tree | Result |
|---|---|---|
| RED (pre-fix) | detached clone at 5ae9176 (v0.8.1) | FAIL ×2 — `stdout must stay byte-identical, got "boardctl version v0.8.1\n"` (TestBT057StaleBinaryForeignRepoSilent + TestBT057SkipVarSilencesRealBinary) |
| GREEN (fixed, tagged) | same clone + fix patch applied | `ok github.com/coding-hermes/boardctl/cmd/boardctl 1.345s` |
| GREEN (untagged) | worktree tip 25c97202 | `ok ... 0.852s` |
| gofmt -l | worktree tip | empty |
| go vet ./cmd/boardctl | worktree tip | clean |
| Merged main: go build ./... + go vet ./... | 25c97202 (FF-merged) | clean |
| Merged main: go test ./... | 25c97202 | all 17 packages ok (cmd/boardctl 17.437s) |

Measurement note (worker finding, foreman-confirmed mechanism): the tagged-HEAD
red does NOT reproduce in a linked git worktree — go VCS stamping drops there
(`(devel)` embeds → "dev"). Proofs must use a detached clone, as this table does.

## Delivery chain

- Worker commit: 25c97202c845f8c4e60afd5e97e6f14dc111e9c9 (branch wt/BT-110, worktree /home/kara/worktrees/boardctl-BT-110, base 075fb0c)
- Merge: fast-forward 075fb0c -> 25c97202 on main (control checkout)
- Off-by-One pre-solve lab: discover 404 not_found for class
  go-test-version-expectation-tagged-head-ldflags-stamp (route answered, class
  uncached); corpus grep found no matching mechanism. Post-debug submission to
  follow.
- GitReins task BT-110 created and started from the control checkout BEFORE the
  dispatch; criteria are the two PROOF/FAILIF statements bound to this row.
