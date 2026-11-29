# README lane — verify-only re-fire, tick boardctl-readme-2026-11-29-10-01-16 (fire 2)

Fire 2 of a duplicate scheduler delivery. Fire 1 (same tick, 05:11–05:38 -05) ran the full
sweep at this tip, filed no new rows (every observed defect already owned by an open
README/DOC row), wrote a DuckBrain record, but published no board trace. This fire
re-proves the readback at the published tip and lands the lane audit event per lane
convention (audit events 618/714/763/766). No row was minted and no product file touched.

## Identity (all measured this fire, 2026-11-29T10:51Z)

- published tip: `origin/main` = `330e0e1a61fbfbacbdaac047f92b960fda7243f7` (== local HEAD)
- README blob: `5c81a39af7497c242dfaddac033257129cc71a59`
- README content sha256: `4ca66092cc2fa2f18ad808315d7e8e651d20a171a93f449057f107b6a5f070f8`
  — byte-identical to fire 1's DuckBrain record `readme_sha256`, so fire 1's measurements
  describe this exact tree. `git status --porcelain -- README.md` clean.
- newest tag: `v0.6.0` (`git ls-remote --tags origin`); README.md:17 `Current release: **v0.6.0**`;
  install URLs pinned to v0.6.0 (README.md:20-21).

## Fire 1 binding (scratch-only artifacts, disclosed)

- sweep transcript `~/.hermes/stand-in/readme/boardctl/readme-sweep-2026-11-29-10-01-16.txt`
  sha256 `706bd6d6d9b54158c0efa1492a7bca1724eeee9121be25ce8cf9bc62e1cfd1e0`
- producer `tick-20261129-1001-producer.txt` sha256 `fdcda7301be44a89cb67bcafe0c66948744aad40f9c82247b5ccd63dd8534fc2`
- addendum `tick-20261129-1001-addendum.txt` sha256 `bc453f1e922161cd0df3381f578f03f9df129546b4c2e4f0ceab4979f5d8115d`
- DuckBrain key `/project/boardctl/readme/2026-11-29-1001-refire` (namespace boardctl, domain event):
  filed_rows=0, result=existing-open-findings-reverified;no-new-row. Producer/addendum/report
  remain stand-in scratch, not published evidence.
- fire 1 coverage (transcript-verified): source build + version; stranger init/stats/list/create/
  update/normalize/header/event/types/umbrella/initiatives/render/import-dry-run/help; release
  asset download + SHA256SUMS verify + `--version`; v0.6.0 asset accepts and writes
  `--acceptance-criteria`; make version-check/fmt-check/spec-check/dep-check + TestREADMEFences;
  links local_missing=0 external_non_200=0; anchors_checked=7 broken=0. Unverified (fire 1):
  serve/browser, hook install + crier dispatch, make install/release, vuln-check/cover-check,
  destructive examples, release tag/push/create.

## Fire 2 readback battery (fresh, this fire)

- row-marker readback (`board-row-marker-readback.py --ref origin/main`, 15 owned rows:
  README-006-R2,013,014,015,017,020,021,022,023,024,025,026, DOC-41,42,43):
  rows_parsed=15/15, ALL pending, exactly one complete marker each (marker_field
  foreman_note×12 / reasoning×3), every `evidence=` artifact exists at origin/main with the
  marker's sha256, README-026's `spec=README.md#render` resolves (line 576). ROWS_FAILING=0.
- doc-severity census (`readme-doc-severity-census.py --ref origin/main`): doc rows 55
  (pending 15); by priority P2=8, P3=3, P4=34, P5=10; pending below P4/P5 ceiling: **none**;
  pre-2026-09-30 re-triage candidates: **none**. Re-triage duty satisfied (measured, not assumed).
- structure census (`readme-structure-census.py README.md --cli <tip build> --cli-name boardctl`):
  h2_total=20, contents_bullets=0 — the census's own WARN labels the all-heading NO-TOC reading
  a parser artifact (README-023 remains the owner; no new filing). CLI vocabulary diff lists the
  whole installed vocabulary as undocumented — the census's second WARN names the extraction
  artifact; its `installed_but_undocumented` list does corroborate DOC-41 (`ready`, `direction`)
  and DOC-42 (`normalize-statuses`) as installed-but-absent from README tables.
- premise re-probes (grep/sed over README.md at the tip; all rows still live):
  - README-017 (P5): `grep -inc vendor` = 1 (line 2012, dep-check prose) — vendor-check/
    vendor-strip still undocumented.
  - README-020 (P4): `grep -inc baseline` = 0 — evidence baseline still absent.
  - README-022 (P5): `v0.1.11` ×29 (drift table + current-state section); Current release
    v0.6.0 at line 17; newest tag v0.6.0 — stale-surface premise live.
  - README-024 (P4): `task_type_changed` ×0 in README; live in source (internal/board/read.go:131,
    write.go:1507) — vocabulary drift premise live.
  - DOC-41 (P4): `` `ready` `` ×0, `` `direction` `` ×0. DOC-42 (P4): `` `normalize-statuses` `` ×0.
  - DOC-43 (P4): `docs/traceability-doctrine.md` absent from the origin/main tree (ls-tree empty).
  - README-026 (P5): prose now at README.md:292-298 (round-trip) and 598-607 (board identity);
    line numbers moved from the row's 248-254/1369-1375. Fresh probe (below) matches the
    documented refusal exactly.
- corrected import probe (tip build, scratch boards under the stand-in):
  - probe defect disclosed: first attempt used `render -o f.json` (HTML by default) → import
    refused with `unsupported schema: input is not a board-report/v1 payload` — a probe
    artifact, not a product defect; kept in the transcript, corrected control re-run.
  - corrected: `render --json a-export3.json` → `wrote ... (board-report/v1 payload)`;
    import into a different board → exit 1
    `board mismatch: export is for board "boardA"; target board is "boardB"` (matches
    README.md:601-606 verbatim in shape); same-board re-import → exit 0, dry-run no-op
    (`plan: 0 new tasks, 0 updates, 0 events; dry-run: nothing written`).

## Verdict

FINDINGS: none new. All 15 open README/DOC rows re-verified pending at the published tip with
live premises; every defect observed is already owned; no new row filed; nothing closed.
Owning foreman closes rows with evidence runs, not this lane.

Unverified this fire: serve daemon/browser route; hook install + crier dispatch; make
install/release/vuln-check/cover-check; destructive apply/repair examples; release tag/push/
create; gh release-asset HTTP re-pull (freshly verified by fire 1 at this tip).

ch:trace row=README-006-R2 spec=none:no-traceability-doctrine-in-repo wave=boardctl-readme-2026-11-29-10-01-16#step2 test=none:verify-only-readback-battery doc=README.md prompt=~/.hermes/skills/coding-hermes/coding-hermes-readme/SKILL.md evidence=.coding-hermes/board/evidence/readme-boardctl-2026-11-29-10-01-16-refire.md witness=path@origin:.coding-hermes/board/evidence/readme-boardctl-2026-11-29-10-01-16-refire.md verdict=none:open-finding commit=none:open memory=/project/boardctl/readme/2026-11-29-1001-refire2
