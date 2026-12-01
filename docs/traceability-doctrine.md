# Traceability doctrine (repository-local)

Maintainers and operators bind work to claims with `ch:trace` markers. This
document is the repository-local contract for that binding: what a marker
must carry, what counts as evidence versus a witness, how absent surfaces are
declared with open-finding values, what is published versus internal, and how
a cold reviewer — one who did not read the filing audit — verifies any of it
against this repository.

## 1. Marker contract

Canonical form (one long line; `none:<reason>` is the open-finding
vocabulary — §3):

```
ch:trace row=<id> spec=<path|none:reason> wave=<id|none:reason>
  test=<path|none:reason> doc=<path> prompt=<path|none:reason>
  evidence=<path|none:reason> witness=<surface|none:reason>
```

Fields, with this repository's observed usage:

- `row` — the board row id the marker binds to (BT-102, DOC-34, README-010),
  or `none:<reason>` for work with no row: read-only dogfood lanes record
  `row=none:dogfood-no-new-finding`.
- `spec` — the spec surface the change implements, usually a README anchor;
  `none:<reason>` when no spec governs the change.
- `wave` — the foreman wave id, or `none:<reason>` (`none:serial` for
  serial-lane work with no wave).
- `test` — test names or paths proving the change; `none:<reason>` for
  docs-only work (DOC-36 records `test=none:docs-live-probe`).
- `doc` — repository-relative path of the human record. The one core field
  with no observed `none:` form: a delivery without a doc is not filed.
- `prompt` — the worker-brief path at dispatch time, or `none:<reason>`
  (docs-only lanes record `prompt=none:docs-only`).
- `evidence` — the artifact behind a completion claim (§2).
- `witness` — an independent observation surface (§2).

Common continuations — on newer markers, not part of the core contract:
`verdict` (verdict value or judging commit), `commit` (product commit sha),
`memory` (durable-memory key state; `none:not-written` when none written),
and `anchor` (README-010's 2026-10-24 marker predates `spec=` — historical).

Where markers live in this repository:

1. Completion-event foreman notes: `.coding-hermes/board/events.jsonl`
   (tracked in-tree; 37 markers at DOC-43 time).
2. Commit messages (`git log --grep="ch:trace"`; 83 commits on main's
   history at DOC-43 time).
3. README.md: an HTML-comment marker beside the documented behavior.
4. `docs/dogfood/`: one trailing `ch:trace` line per recorded run.

## 2. Evidence / witness rules

`evidence` is an artifact backing a claim. In this repository that means:

- Committed artifacts under `.coding-hermes/board/evidence/` (tracked; the
  evidence directory is deliberately NOT gitignored — see `.gitignore`).
- Repo-relative paths (README.md, a `cmd/boardctl/*_test.go`) where the
  artifact is the source file itself.
- Session-scoped `/tmp` or scratch paths recorded verbatim at capture time —
  the honest record of where output lived then, never a promise it exists now
  (a verified run27 path is already reaped). Reproducibility comes from the
  recorded command, not the path.

`witness` is an observation surface the evidence does not control: a live
process (`live:bunker-mvp/agent-7274a462`), a fresh scratch board or
downloaded release asset, a judge verdict bundle.

Rules:

- Pasted output is only evidence with its exact command attached (re-runnable
  byte-for-byte); a transcript without the invocation is unauditable.
- A claim touching anything outside this checkout (bunkers, judges,
  releases) needs evidence AND a witness; docs-only work may declare
  `witness=none:<reason>`.
- Never cite a judge verdict bundle as published evidence (§4); cite the
  in-repo artifact or the re-runnable command instead.

## 3. Open-finding values

`none:<short-kebab-reason>` declares a surface genuinely absent — auditable
and re-checkable, never a silent omission. The reason states why the surface
does not exist. Observed vocabulary at DOC-43 time: `none:reason`,
`none:serial`, `none:not-written`, `none:pending`, `none:read-only-lane`,
`none:dogfood-no-new-finding`, `none:docs-live-probe`, `none:docs-only`,
`none:not-external`, `none:doc-audit-source-reads-in-row-reasoning`.

Finding closed by this document: before DOC-43 no repository-local doctrine
surface existed (finding `none:no-traceability-doctrine-in-repo`); this file
is that surface, citable by new markers as a doctrine anchor.

## 4. Publication boundary

- `docs/` plus `README.md` are the published surface: curated, human-written,
  what readers and cold reviewers rely on. This document is the repository's
  published traceability doctrine.
- `.coding-hermes/board/` is working state, not published prose. It is
  tracked in-tree (`board.jsonl`, `events.jsonl`, and `evidence/` is
  deliberately not ignored), so an in-clone reviewer can audit it, but event
  blobs are never copied into docs/ as prose.
- `.gitreins/history/` verdict bundles are internal. The path is gitignored:
  2026-11-09+ verdict transcripts embed unmasked secrets-scan output (GitHub
  push protection blocked the push), and judge tooling rewrites/prunes the
  tree on every judge and complete run. Files committed before that rule
  remain tracked; anything newer stays machine-local. A marker may name a
  verdict value; bundle contents are not published evidence.
- Also machine-local by ignore rule: `.gitreins/rescued-*/`,
  `.coding-hermes/audits/`, `.gitreins/review-state.json`. None is an
  evidence surface.

## 5. Validation procedure (cold reviewer)

Run from any clone of this repository. Every command below was executed
against the DOC-43 tree; expected shapes are actual outputs.

1. Existence probe — the doctrine is part of the contract:

```bash
git ls-files docs | grep -i traceability
```

Expected: `docs/traceability-doctrine.md`, exit 0 (must be tracked; untracked
files do not appear in `git ls-files`).

2. Marker census: a marker is a `ch:trace` line carrying all six core fields;
   a bare `grep -rn` also counts this document's prose, by design:

```bash
grep -rn "ch:trace" --include='*.md' README.md docs \
  | grep -c 'row=.*wave=.*test=.*doc=.*evidence=.*witness='
```

Expected: `4` at the DOC-43 tip (README-010 marker, doc runs 26/27, and this
document's self-marker).

3. Board-event markers — the completion-event surface from §1:

```bash
grep -c "ch:trace" .coding-hermes/board/events.jsonl
```

Expected: `37` (completion-event foreman notes, §1 surface 1).

4. Commit-message markers:

```bash
git log --grep="ch:trace" --oneline | head -3
```

Expected: three `<sha> <subject>` lines, exit 0.

5. Open-finding vocabulary census, scoped to markdown marker surfaces so the
doctrine's quoting text is not counted:

```bash
grep -rho "none:[a-zA-Z0-9-]*" README.md docs/dogfood | sort | uniq -c
```

Expected: a sorted count table containing at least `none:reason`,
`none:not-written`, `none:pending`, `none:serial`, `none:read-only-lane`,
`none:dogfood-no-new-finding`.

6. Evidence-path resolution — prove a tracked `evidence=` path exists:

```bash
ev=$(grep -o 'evidence=\.coding-hermes/board/evidence/[^ "\\"]*' \
  .coding-hermes/board/events.jsonl | head -1 | cut -d= -f2-)
ls -l "$ev"
```

Expected: an `ls -l` line for a file under `.coding-hermes/board/evidence/`
(resolved by this procedure at DOC-43 time, 6276 bytes).

7. Internal-surface check — judge bundles are not the published surface:

```bash
git check-ignore -v --no-index ".gitreins/history/2026-10-30"
```

Expected (rule provenance, exit 0):

```
.gitignore:27:.gitreins/history/	.gitreins/history/2026-10-30
```

8. Session-scoped evidence is declared, not guaranteed:

```bash
grep -rho "evidence=[^ ]*" README.md docs/dogfood | sort | uniq -c
```

Expected: a table mixing in-repo and `/tmp`-based paths plus `none:reason`
declarations; an `ls` of a `/tmp` entry may fail — the recorded command,
not the path, is the proof.

A reviewer failing a step should re-read the section it exercises (1-4 -> §1;
5 -> §3; 6-8 -> §2/§4) before filing a finding: those are the contracts tested.

<!-- ch:trace row=DOC-43 spec=docs/traceability-doctrine.md wave=none:serial test=docs/traceability-doctrine.md#5-validation-procedure-cold-reviewer doc=docs/traceability-doctrine.md prompt=none:not-retained evidence=docs/traceability-doctrine.md#5-validation-procedure-cold-reviewer witness=git-log+gitignore+tracked-board-events verdict=none:pending commit=none:pending memory=none:not-written -->
