#!/usr/bin/env bash
# ui-probe recipe for boardctl (QA-BOARDCTL-FOREMAN-2-R2) — the harness's declared-probe
# arm starts this script with PORT=<loopback port> and probes every documented route in
# docs/muster/openapi.yaml against it. serve is the product's long-running HTTP surface
# (loopback-only by design, spec 6.1): it binds --addr and blocks.
#
# The board dir is a DISPOSABLE scratch copy of the tracked board — never the working
# tree's .coding-hermes/board (the probe must not pin or mutate live state).
set -u
PORT="${PORT:?ui-probe harness must export PORT}"
command -v go >/dev/null 2>&1 || { echo "go toolchain unavailable on agent" >&2; exit 2; }
STATE="$(mktemp -d /tmp/qa-ui-probe-board.XXXXXX)"
if [ -d .coding-hermes/board ]; then
  cp -r .coding-hermes/board "$STATE/board" || { echo "could not copy scratch board" >&2; exit 2; }
  BOARD_DIR="$STATE/board"
else
  BOARD_DIR="$STATE"
fi
exec go run ./cmd/boardctl serve -C "$BOARD_DIR" --addr "127.0.0.1:${PORT}"
