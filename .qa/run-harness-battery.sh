#!/usr/bin/env bash
# In-repo runner for the qa-harness regression batteries this repo's board rows bind to
# (the batteries themselves live at the harness host path ~/.hermes/scripts/ because the
# shared harness is an unversioned host deliverable). Each mode re-runs the exact
# regression test its board row's evidence cites and fails loudly.
#   (no args)      lint-collision + disconnect + corruption-candidate + ui-probe drives
#   --detect-prev  upgrade-cell previous-release detection (QA-BOARDCTL-009)
#   --golangci-pin golangci-lint bootstrap CI-pin resolution (QA-BOARDCTL-018)
#   --reaper       headless-chrome-reaper fixture battery + daemon census (BT-095)
set -u
HARNESS_TESTS="$HOME/.hermes/scripts"
rc=0
case "${1:-}" in
  --detect-prev)
    bash "$HARNESS_TESTS/test_bunker_qa_detect_prev_tag.sh" || rc=1 ;;
  --golangci-pin)
    bash "$HARNESS_TESTS/test_bunker_qa_golangci_pin.sh" || rc=1 ;;
  --reaper)
    python3 "$HARNESS_TESTS/headless-chrome-reaper.py" --self-test || rc=1
    python3 "$HARNESS_TESTS/headless-chrome-reaper.py" --status || rc=1 ;;
  "")
    bash "$HARNESS_TESTS/test_bunker_qa_boardctl_batch_cells.sh" || rc=1 ;;
  *) echo "usage: $0 [--detect-prev|--golangci-pin|--reaper]" >&2; exit 2 ;;
esac
exit "$rc"
