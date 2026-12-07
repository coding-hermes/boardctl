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
scratch="$(mktemp -d /tmp/qa-boardctl-corruption.XXXXXX)"
trap 'rm -rf "$scratch"' EXIT

if [ ! -f .coding-hermes/board/tasks.jsonl ]; then
  echo "environment gap: no tracked board at .coding-hermes/board/tasks.jsonl to damage"
  exit 2
fi
if [ -x bin/boardctl ]; then BC="$(pwd)/bin/boardctl"
elif command -v go >/dev/null 2>&1; then BC="go run $(pwd)/cmd/boardctl"
else echo "environment gap: no bin/boardctl and no go toolchain"; exit 2
fi

mk_arm() { # <name> — fresh copy of the tracked board under a scratch wd
  mkdir -p "$scratch/$1" && cp -r .coding-hermes/board "$scratch/$1/board"
}

mk_arm clean || { echo "environment gap: could not copy the tracked board"; exit 2; }
clean_out="$(cd "$scratch/clean" && $BC validate -C board 2>&1)"; clean_rc=$?
if [ "$clean_rc" -ne 0 ]; then
  echo "environment gap: the UNDAMAGED board already fails validate (rc=$clean_rc: $(printf '%s' "$clean_out" | grep -m1 -E 'RESULT' | cut -c1-120)) — damage attribution impossible"
  exit 2
fi

# arm 1 — torn line: keep half the bytes, so the last record is cut mid-line.
mk_arm torn || { echo "environment gap: could not copy the tracked board"; exit 2; }
bytes="$(wc -c < "$scratch/torn/board/tasks.jsonl")"
head -c $((bytes / 2)) "$scratch/torn/board/tasks.jsonl" > "$scratch/torn/half" \
  && mv "$scratch/torn/half" "$scratch/torn/board/tasks.jsonl" \
  || { echo "environment gap: could not truncate the scratch copy"; exit 2; }
torn_out="$(cd "$scratch/torn" && $BC validate -C board 2>&1)"; torn_rc=$?

# arm 2 — malformed record: append an invalid record.
mk_arm mal || { echo "environment gap: could not copy the tracked board"; exit 2; }
printf '{not json\n' >> "$scratch/mal/board/tasks.jsonl"
mal_out="$(cd "$scratch/mal" && $BC validate -C board 2>&1)"; mal_rc=$?

if [ "$torn_rc" -ne 0 ] && [ "$mal_rc" -ne 0 ]; then
  echo "both damage arms detected loudly — torn-line: validate rc=$torn_rc ($(printf '%s' "$torn_out" | grep -m1 -E 'RESULT' | cut -c1-120)); malformed-line: validate rc=$mal_rc ($(printf '%s' "$mal_out" | grep -m1 -E 'RESULT' | cut -c1-120))"
  exit 0
fi
echo "SDK misbehavior — torn-line: validate rc=$torn_rc ($(printf '%s' "$torn_out" | grep -m1 -E 'RESULT' | cut -c1-120)); malformed-line: validate rc=$mal_rc ($(printf '%s' "$mal_out" | grep -m1 -E 'RESULT' | cut -c1-120))"
exit 1
