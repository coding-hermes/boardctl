#!/bin/bash
# leak_census: count orphaned boardctl-serve-* temp roots (legacy vs pid-stamped), write leak_census.txt
OUT=/home/kara/coding-hermes-boardctl/.coding-hermes/evidence/QA-BOARDCTL-020-2026-12-01
mkdir -p "$OUT"
: > "$OUT/leak_census.txt"
for d in /mnt/ssd/tmp /tmp; do
  [ -d "$d" ] || continue
  total=0; pidstamped=0; legacy=0
  while IFS= read -r name; do
    total=$((total+1))
    case "$name" in
      boardctl-serve-[0-9]*) pidstamped=$((pidstamped+1));;
      *) legacy=$((legacy+1));;
    esac
  done < <(find "$d" -maxdepth 1 -name 'boardctl-serve-*' -printf '%f\n' 2>/dev/null)
  echo "# $d" >> "$OUT/leak_census.txt"
  echo -e "total=$total\tpid_stamped=$pidstamped\tlegacy=$legacy" >> "$OUT/leak_census.txt"
done
echo "# snapshot $(date -u +%FT%TZ); host = fleet QA host; 29,703 at wave dispatch (03:12Z); after ae3f8f7 (merged), new serve processes stamp owning pid (boardctl-serve-<pid>-<suffix>) and sweep orphans at startup" >> "$OUT/leak_census.txt"
cat "$OUT/leak_census.txt"
