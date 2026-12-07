# QA-BOARDCTL-009 status evidence — launcher DETECT_PREV_TAG fixed to the newest ancestor tag (2026-12-07)

## Fix delivered (harness launcher, generator side)
detect_upgrade_inputs now derives the previous release as the NEWEST TAG REACHABLE FROM
THE TESTED HEAD: `git -C "$repo" describe --tags --abbrev=0 HEAD`; the old
`git tag | sort -V | tail -2 | head -1` second-newest pick remains only as the
detached/shallow last resort. (The row's measured defect: launcher
bunker-qa.sh DETECT_PREV_TAG picked second-newest-by-version, so the upgrade cell
exercised v0.2.0 while the shipped previous release was v0.3.0 at HEAD 5e40bfc.)

## Proof
1. Real repo, live at this tick (regression test test_bunker_qa_detect_prev_tag.sh,
   4 checks green, plus a direct run of the extracted function against this repo):
   - HEAD = e8eb45b8..., `git describe --tags --always HEAD` = v0.8.1-10-ge8eb45b
   - NEW launcher pick: v0.8.1  ← the shipped previous release HEAD actually supersedes
   - OLD formula would pick: v0.8.0  ← the same one-release-drop defect, still live
     today; the fix removes it at the current head too, not just at v0.3.0.
   - Fixture arms: HEAD 49 commits past the newest tag → newest ancestor tag picked,
     old formula picks the dropped release (red leg); HEAD exactly ON the newest tag →
     describe answers that tag (per AC example); no-tag repo → empty (never guessed).
2. Both trees build rc=0 (AC's build arm):
   - `git archive v0.8.1 | tar x && GOFLAGS=-mod=vendor go build ./...` → rc=0
   - HEAD tree `GOFLAGS=-mod=vendor go build ./...` → rc=0

## Not yet satisfied
"The next boardctl QA battery must show the upgrade cell quoting v<newest> instead of
one release back" — the clean-machine battery cannot run while the boardctl-foreman/QA
lane is paused (marker build-loop-paused-lanes.json); the launcher-level pick is proven
against the real repo above, and the next scheduled battery will carry the cell-level
confirmation. Row kept open for that battery evidence; everything locally checkable in
the AC is green.
