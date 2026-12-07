# QA-BOARDCTL-018 close evidence — golangci-lint bootstrap resolves the repo CI pin (2026-12-07)

Harness: /home/kara/.hermes/scripts/bunker-qa.sh (generator-side toolchain bootstrap).

## Fix delivered
Before the bootstrap, the generator now resolves the version from the GRADED REPO's own
CI pin when discoverable:
- `grep -rl 'golangci/golangci-lint-action' "$PWD/.github/workflows"` → the workflow file;
- read `with: version: vN[.N[.N]]` from that same file;
- QA_GOLANGCI_V := the repo pin; QA_GOLANGCI_SRC := "graded repo CI pin (<workflow>: ...)".
Fallback default stays `2.12.2` (QA CI image pin) when no repo pin exists — unchanged.
The toolchain-bootstrap cell detail now records the version source on both the install
(OK) and reuse (INFO) arms: "golangci-lint v${QA_GOLANGCI_V} ... version source:
${QA_GOLANGCI_SRC}" (AC1's "resolved version is recorded in the toolchain-bootstrap cell
detail").

For boardctl the resolution finds .github/workflows/ci.yml:33-35
(`uses: golangci/golangci-lint-action@v8` + `with: version: v2.15.0`) → the battery now
bootstraps v2.15.0, matching CI, instead of the v2.12.2 that panicked rc=2 on go1.27
sources while CI ran green (measured gap, qa-20261126T033836Z).

## Proof (test_bunker_qa_golangci_pin.sh — 4 checks green)
- boardctl-shaped fixture (action + `version: v2.15.0`) → resolves 2.15.0, source string
  names the repo pin (AC1 + AC2's newer-pin arm).
- Workflow references the action but carries no version string → fallback 2.12.2.
- Repo never mentions golangci → harness default 2.12.2 unchanged (AC3).
