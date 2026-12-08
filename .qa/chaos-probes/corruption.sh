#!/usr/bin/env bash
# chaos-corruption project probe for boardctl (QA-BOARDCTL-006) — replaces the harness's
# generic truncate/restart logic for this repo, because boardctl's durable state is JSONL
# boards and its bare CLI start legitimately does not read them (a generic start-based
# control would grade a false silent-success).
#
# Contract under test: a damaged board file must be LOUDLY detected by the product's
# validate path (`boardctl validate -C`), never silently accepted as clean.
#   clean control:    undamaged copy must validate rc=0 (else the board itself is not a
#                     clean baseline and the probe cannot attribute damage — env gap).
#   arm 1 (torn):     tasks.jsonl cut to half its bytes — the last record is truncated
#                     mid-line.
#   arm 2 (malformed): an invalid record appended to tasks.jsonl.
# All arms run on DISPOSABLE copies; the working tree is never mutated.
# Exit codes: 0 = every damage arm detected loudly (OK); 1 = silent wrong-success (FAIL);
# 2 = environment/board gap (probe skipped, INFO).
set -u
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
scratch="$(mktemp -d /tmp/qa-boardctl-corruption.XXXXXX)"
trap 'rm -rf "$scratch"' EXIT

# QA-BOARDCTL-028 — BIN resolution is build-or-fallback with absolute paths and a
# module-correct cwd. A fresh battery tree has no bin/boardctl (the battery install leg
# runs `go build ./...`, which discards binaries for a multi-main module), and the old
# fallback `go run $(pwd)/cmd/boardctl` was later executed with cwd inside the probe's
# scratch dir — OUTSIDE the Go module — so go died with "go: go.mod file not found in
# current directory or any parent directory" (rc=1) before boardctl validate ever ran.
# Order: a pre-built bin/boardctl wins; else one is BUILT from the repo root
# (vendored modules, offline-safe, no pre-built bin/ needed); else `go -C <repo root>
# run ./cmd/boardctl`, which pins the module cwd no matter where each validate call
# cds to. All arms run the SAME resolved command.
BC=()
if [ -x "$repo_root/bin/boardctl" ]; then
  BC=("$repo_root/bin/boardctl")
elif command -v go >/dev/null 2>&1; then
  if (cd "$repo_root" && go build -o bin/boardctl ./cmd/boardctl) >/dev/null 2>&1; then
    BC=("$repo_root/bin/boardctl")
  else
    BC=(go -C "$repo_root" run ./cmd/boardctl)
  fi
else
  echo "environment gap: no bin/boardctl and no go toolchain to build one"
  exit 2
fi

first_detail() { # <output> — the RESULT line when validate spoke, else the underlying
                 # command error's first line; never an empty string (QA-BOARDCTL-028:
                 # a verdict that cannot attribute must still name the real error).
  local line
  line="$(printf '%s' "$1" | grep -m1 -E 'RESULT' | cut -c1-120)"
  [ -n "$line" ] || line="$(printf '%s' "$1" | head -1 | cut -c1-160)"
  [ -n "$line" ] || line="no output from the command"
  printf '%s' "$line"
}

if [ ! -f "$repo_root/.coding-hermes/board/tasks.jsonl" ]; then
  echo "environment gap: no tracked board at .coding-hermes/board/tasks.jsonl to damage"
  exit 2
fi

mk_arm() { # <name> — fresh copy of the tracked board under a scratch wd
  mkdir -p "$scratch/$1" && cp -r "$repo_root/.coding-hermes/board" "$scratch/$1/board"
}

# The validate target is passed ABSOLUTE: in `go -C <repo root> run` mode go re-pins cwd
# to the repo root, so a relative `-C board` would resolve against the repo instead of
# the scratch arm dir (reproduced on this host: "no JSONL foreman board found"). An
# absolute -C is cwd-independent in every mode.
mk_arm clean || { echo "environment gap: could not copy the tracked board"; exit 2; }
clean_out="$(cd "$scratch/clean" && "${BC[@]}" validate -C "$scratch/clean/board" 2>&1)"; clean_rc=$?
if [ "$clean_rc" -ne 0 ]; then
  echo "environment gap: the UNDAMAGED board already fails validate (rc=$clean_rc: $(first_detail "$clean_out")) — damage attribution impossible"
  exit 2
fi

# arm 1 — torn line: keep half the bytes, so the last record is cut mid-line.
mk_arm torn || { echo "environment gap: could not copy the tracked board"; exit 2; }
bytes="$(wc -c < "$scratch/torn/board/tasks.jsonl")"
head -c $((bytes / 2)) "$scratch/torn/board/tasks.jsonl" > "$scratch/torn/half" \
  && mv "$scratch/torn/half" "$scratch/torn/board/tasks.jsonl" \
  || { echo "environment gap: could not truncate the scratch copy"; exit 2; }
torn_out="$(cd "$scratch/torn" && "${BC[@]}" validate -C "$scratch/torn/board" 2>&1)"; torn_rc=$?

# arm 2 — malformed record: append an invalid record.
mk_arm mal || { echo "environment gap: could not copy the tracked board"; exit 2; }
printf '{not json\n' >> "$scratch/mal/board/tasks.jsonl"
mal_out="$(cd "$scratch/mal" && "${BC[@]}" validate -C "$scratch/mal/board" 2>&1)"; mal_rc=$?

if [ "$torn_rc" -ne 0 ] && [ "$mal_rc" -ne 0 ]; then
  echo "both damage arms detected loudly — torn-line: validate rc=$torn_rc ($(first_detail "$torn_out")); malformed-line: validate rc=$mal_rc ($(first_detail "$mal_out"))"
  exit 0
fi
echo "SDK misbehavior — torn-line: validate rc=$torn_rc ($(first_detail "$torn_out")); malformed-line: validate rc=$mal_rc ($(first_detail "$mal_out"))"
exit 1
