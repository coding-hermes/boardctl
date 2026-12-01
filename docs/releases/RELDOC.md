# RELDOC_PATH — durable home for releng decision records

## Decision (RELEASE-2026-11-09-05)

RELDOC_PATH is:

    docs/releases/<releng-tick-id>-v<semver>-release.md

i.e. releng decision records (release cuts, cut-record passes, release
process findings) are tracked in git under `docs/releases/`, keeping the
record's original `.coding-hermes/audits/` basename so a board-row pointer
maps 1:1 onto the tracked copy by name.

This directory matches no `.gitignore` rule (verified 2026-12-01,
`git check-ignore -v docs/releases/releng-2026-11-09-04-55-09-v0.3.0-release.md`
→ rc=1, no output). Records are added with a NORMAL `git add` — never
`git add -f`. The `.gitignore:22` rule (`.coding-hermes/audits/`) is
deliberately untouched: it keeps lane working artifacts out of git; the
durable *decision record* copy lands here instead.

## Provenance of the v0.3.0 record

- Source (untracked, on the releng lane host only):
  `.coding-hermes/audits/releng-2026-11-09-04-55-09-v0.3.0-release.md`
- Tracked copy: `docs/releases/releng-2026-11-09-04-55-09-v0.3.0-release.md`
- Bytes: 343 lines, sha256
  `7594455765ee3b0e6328dcc0387453552bfcb12c3b5c348b738fab70ff6a2b93`
  (`cmp` against source: identical)

## Row → record mapping (RELEASE-2026-11-09-01 / -02 / -03)

The v0.3.0 releng tick wrote ONE long-form record covering all three rows
(its own section 10, "Findings filed this tick", lists the mapping):

| Board row | What it is | Record section | Record file |
|---|---|---|---|
| RELEASE-2026-11-09-01 | v0.3.0 cut (tag, Release, 8 assets verified) | 1–6, 12 | `docs/releases/releng-2026-11-09-04-55-09-v0.3.0-release.md` |
| RELEASE-2026-11-09-02 | README release pin duplicated as a Go literal version-check does not read | 5 (gate red `342ec3f`), 10, Pass 3/4 carried blockers | same file |
| RELEASE-2026-11-09-03 | fleet-shared install `~/.local/bin/boardctl` dirty from-HEAD build | 7, 10, Pass 3/4 carried blockers | same file |

So the three rows extend their evidence to the tracked path via the single
shared record above; a fresh clone can read everything an auditor needs from
`git show main:docs/releases/releng-2026-11-09-04-55-09-v0.3.0-release.md`
without relying on host-local, gitignored bytes.

## Convention going forward

Every future cut appends its long-form record to `docs/releases/` under
RELDOC_PATH:

1. The releng lane writes the record into `.coding-hermes/audits/` as today
   (its working artifact area).
2. The record's bytes are copied verbatim to
   `docs/releases/<releng-tick-id>-v<semver>-release.md` and committed with a
   NORMAL `git add` on the release carrier commit (or an immediate follow-up).
3. Board rows that point at the audits copy also name the tracked RELDOC_PATH
   copy, so durability is provable from any clone:
   `git ls-tree -r --name-only <remote> | grep docs/releases/`
   and
   `git show <remote>:docs/releases/<name> | sha256sum` must match the
   recorded hash.
