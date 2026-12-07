# boardctl QA — boardctl-qa-2026-12-07-16-59-24

Verdict: FINDINGS

Tested source: 8be55dbf0a560098291595c7abe2c53afe7bbd03; tree e30627a03f925b6becce6394f0d42d5a708cfc29. Agent-owned tree matched; working tree clean. Agent 28bf0987 on bunker-drs-01. Completion marker harvested before collection. Agent-owned evidence: 25 rows, sha256 28f27cb7f76c8bdf2e91d6fbd9660631c001351c43b8302e47cb06bbc4857e3e. Controller evidence: 29 rows, sha256 19fe45052731aab44ac0b6846558826cef37c870680fb8590352a8e78bbbe381. Teardown: all-status census empty and exec not_found.

Cells:
- fresh-install OK (go build ./...; compile/dependency leg, no binary artifact expected)
- lint OK (golangci-lint run rc=0, 0 issues)
- tests OK (go test ./... -count=1, 17/17 packages)
- docker_build N/A (no Dockerfile)
- compose_config N/A (no compose file)
- ci-pass OK (act, 2 jobs green; full CI workflow replayed)
- upgrade OK headline (v0.8.1 -> HEAD selector correct); reinstall logs empty, execution evidence UNVERIFIED (QA-BOARDCTL-009)
- docker-deploy SKIPPED (controller safety gate; no compose surface)
- ui-probe OK headline for six GET routes; documented POST / upload was GETted, not POSTed, so upload UNVERIFIED (QA-BOARDCTL-FOREMAN-2-R2-R2)
- chaos-disconnect INFO (full 17-package suite passes under network cut; no runtime network dependency; old vendor bypass did not recur)
- chaos-shutdown SKIPPED (controller safety gate; no compose surface)
- chaos-corruption INFO (probe fallback go run escapes module in scratch cwd; undamaged control fails before damage arms; corruption behavior UNVERIFIED, QA-BOARDCTL-006)
- chaos-resource PASS (full suite under effective 3145728 KB cap, 17/17 packages)
- chaos-errorpath OK (missing config rc=2)
- tmpdir-preflight OK
- collect OK

Hosted CI at tested SHA: CI 47857286673 success; Multi-Arch 47857288956 success.

Launch routing: bunker-las-02 refused before spawn because /tmp had 7,694,468 KiB free against an 8 GiB floor. bunker-las-03 was rejected by direct probe (/tmp 100% full, 113 MiB free). bunker-drs-01 had 0 agents, 15 GiB free /tmp, low load, and completed the battery.

No product defect reproduced. One harness recurrence filed; three existing harness rows annotated.
