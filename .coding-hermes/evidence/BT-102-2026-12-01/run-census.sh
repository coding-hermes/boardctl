#!/bin/bash
# BT-102 fleet census: dep-carrying rows vs initiative-keyed rows, primary fleet boards
OUT=/home/kara/coding-hermes-boardctl/.coding-hermes/evidence/BT-102-2026-12-01
mkdir -p "$OUT"
{
  echo "# BT-102 census — run 2026-12-01T03:35Z by boardctl foreman tick boardctl-foreman-2026-12-01-03-03-08"
  echo "# scope: primary board layout /home/kara/<project>/.coding-hermes/board/tasks.jsonl (+ /home/kara/get-h3/<project>/ secondary section)"
  echo "# a dep-carrying row = depends_on present and non-empty; with_init = that row also carries a non-empty initiative key"
  echo -e "project\tdep_carrying\twith_initiative"
  for f in /home/kara/*/.coding-hermes/board/tasks.jsonl; do
    proj=$(echo "$f" | awk -F/ '{print $4}')
    [ "$proj" = "get-h3" ] && continue
    n=$(jq -r 'select((.depends_on // []) | length > 0) | .id' "$f" 2>/dev/null | wc -l)
    i=$(jq -r 'select((.depends_on // []) | length > 0) | select((.initiative // "") != "") | .id' "$f" 2>/dev/null | wc -l)
    echo -e "$proj\t$n\t$i"
  done
  echo "# --- get-h3 org family (secondary) ---"
  for f in /home/kara/get-h3/*/.coding-hermes/board/tasks.jsonl; do
    proj=$(echo "$f" | awk -F/ '{print $5}')
    n=$(jq -r 'select((.depends_on // []) | length > 0) | .id' "$f" 2>/dev/null | wc -l)
    i=$(jq -r 'select((.depends_on // []) | length > 0) | select((.initiative // "") != "") | .id' "$f" 2>/dev/null | wc -l)
    echo -e "get-h3/$proj\t$n\t$i"
  done
  echo "# fleet initiative vocabulary (all censused boards):"
  cat /home/kara/*/.coding-hermes/board/tasks.jsonl /home/kara/get-h3/*/.coding-hermes/board/tasks.jsonl 2>/dev/null | jq -r '.initiative // empty' 2>/dev/null | sort | uniq -c | sort -rn | sed 's/^/  /'
  echo "# boardctl own board post-backfill groups:"
  jq -r 'select((.initiative // "") != "") | .initiative' /home/kara/coding-hermes-boardctl/.coding-hermes/board/tasks.jsonl | sort | uniq -c | sort -rn | sed 's/^/  /'
} > "$OUT/census.tsv" 2>/dev/null
echo "WROTE $OUT/census.tsv"
wc -l "$OUT/census.tsv"
grep -c $'\t' "$OUT/census.tsv"
