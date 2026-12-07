# boardctl

CLI for managing [coding-hermes](https://github.com/coding-hermes) JSONL foreman
boards — the single canonical board store (`tasks.jsonl` + `events.jsonl` +
`board.jsonl` header + `fixtures.jsonl`).

`boardctl` reads and writes the JSONL files **directly**. No DuckDB, no parquet,
no cache files, no parity probes. What git tracks is what you get.

## Contents

- [Contents](#contents)
- [Install](#install)
- [Usage](#usage)
- [Typed ticket types](#typed-ticket-types)
- [Board-lint pre-commit hook (BT-054)](#board-lint-pre-commit-hook-bt-054)
- [Git-hook intake to crier (BOARDCTL-HOOK-001)](#git-hook-intake-to-crier-boardctl-hook-001)
- [Start a board](#start-a-board)
- [Event type vocabulary (DOC-27)](#event-type-vocabulary-doc-27)
- [Status vocabulary and read aliases (BT-025)](#status-vocabulary-and-read-aliases-bt-025)
- [normalize-board — drifted row SHAPES, board-wide (DF-BOARDCTL-36)](#normalize-board--drifted-row-shapes-board-wide-df-boardctl-36)
- [Title-priority cross-check (BT-060)](#title-priority-cross-check-bt-060)
- [Paperwork-lane priority default (BT-071)](#paperwork-lane-priority-default-bt-071)
- [Task id format](#task-id-format)
- [Finding fingerprints (SG-126)](#finding-fingerprints-sg-126)
- [Worktree, branch and session fields](#worktree-branch-and-session-fields)
- [Acceptance criteria (DF-BOARDCTL-50)](#acceptance-criteria-df-boardctl-50)
- [Board topology](#board-topology)
- [Repository layout](#repository-layout)
- [Why no database](#why-no-database)
- [Development](#development)
- [License](#license)

## Install

The zero-dependency path: grab a static binary from
[releases](https://github.com/coding-hermes/boardctl/releases) (linux amd64/arm64/arm, darwin amd64/arm64, windows
amd64, freebsd amd64) — no Go toolchain needed. Verify the binary's checksum
before running it:

Current release: **v0.9.0**.

```bash
curl -sL -o boardctl_linux_amd64 https://github.com/coding-hermes/boardctl/releases/download/v0.9.0/boardctl_linux_amd64
curl -sL -o SHA256SUMS https://github.com/coding-hermes/boardctl/releases/download/v0.9.0/SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS   # verify the binary you downloaded
chmod +x boardctl_linux_amd64 && ./boardctl_linux_amd64 version
```

Assets are named `<binary>_<goos>_<goarch>` (underscores; `.exe` on windows,
e.g. `boardctl_windows_amd64.exe`) plus the `SHA256SUMS` checksum file. Both cut
paths emit exactly these names: the tag-push CI cut and the offline
`make release` (see [Cutting a release](#cutting-a-release-bt-030)).

`SHA256SUMS` lists every published platform, so `--ignore-missing` skips the
ones you did not download (without it, `sha256sum -c` exits 1 on the absent
files). The downloaded binary must keep its release filename for this to verify.

The last line prints the binary's release identity — for a v0.8.1 asset it
prints `boardctl version v0.8.1`. Release binaries are stamped from the release
tag, so the printed version must match the release you downloaded; a bare date
stamp (e.g. `20260915`) or `dev` means the binary was not cut from a tagged
checkout (see [Development](#development)).

Move `boardctl` somewhere on your `PATH` (or invoke it as `./boardctl_linux_amd64`).

From a checkout, `make install` performs that move with the checksum gate
enforced: it verifies `dist/` against `dist/SHA256SUMS` and installs the
verified asset to `~/.local/bin/boardctl`, refusing loudly on any mismatch —
it never builds from the checkout (see
[Development](#deployment-freshness-gate-bt-057) for the probe that keeps the
installed copy provably on-release).

With no staged assets, `make install` exits non-zero and prints the staging
commands; it does not build from the checkout. A checkout build reports `dev`
and fails `make install-check`, so never deploy one — stage the released
asset first (curl both files into `dist/`, then `make install`).

With a Go toolchain, `go install` works too:

```bash
go install github.com/coding-hermes/boardctl/cmd/boardctl@latest
```

Or build directly from a checkout (see [Development](#development)):

```bash
go build ./cmd/boardctl
```

## Usage

```bash
# -C resolves a repo root, .coding-hermes, or the board dir itself:
#   -C ~/myproject                    -> ~/myproject/.coding-hermes/board
#   -C ~/myproject/.coding-hermes     -> ~/myproject/.coding-hermes/board
#   -C ~/myproject/.coding-hermes/board -> the board dir itself
boardctl -C ~/myproject stats
boardctl -C ~/myproject list --status pending
boardctl -C ~/myproject list --actionable --json  # pending rows excluding deferred work
boardctl next -C ~/myproject                 # print one highest-priority dispatchable row
boardctl -C ~/myproject list --all       # include fixture rows (hidden by default)
boardctl -C ~/myproject show DF-MYPROJECT-1 --events
boardctl -C ~/myproject show DF-MYPROJECT-1 --skip-bad-lines   # degraded read: healthy
                                                               # rows survive a torn
                                                               # tasks.jsonl (see `show`)
boardctl -C ~/myproject validate
boardctl -C ~/myproject doctor     # validate + deep checks: git tracked-set
                                   # (no .db/.parquet; untracked ones warn as
                                   # cache fossils), header vs events ticks,
                                   # fixture orphans

# By default, list and stats exclude fixture rows registered in fixtures.jsonl.
# Use --all when the census must include those rows; this can make the count
# differ from the default actionable-task view. For example, on an init board
# with two real rows plus the NEVER-DONE fixture, `list` prints 2 rows while
# `list --all` prints 3; `stats` reports total tasks: 2 while `stats --all`
# reports total tasks: 3.
boardctl -C ~/myproject stats --all

# The fixture-inclusive count is explicit rather than inferred from
# `wc -l tasks.jsonl`, because fixtures are intentionally hidden by default.
boardctl version                   # prints e.g. "boardctl version v0.8.1"
                                   # (the release tag; a UTC date for release
                                   # builds from untagged checkouts, "dev" for
                                   # unstamped local builds)
boardctl version --json            # {"version":"v0.8.1","build":"v0.8.1"}
                                   # ("build" is the raw build stamp)

# create a task row (appends tasks.jsonl + task_created event).
# A re-detected finding is REFUSED (exit 2) unless --force; see
# "Finding fingerprints" below.
boardctl -C ~/myproject create --id FEAT-1 --title "Add retry" --priority 1 \
    --reasoning "Idempotent retry with backoff" --capability-tags go,net
# v0.1.11 and earlier reject --acceptance-criteria with "flag provided but
# not defined"; the published release has accepted it since v0.2.0, so the
# following acceptance-criteria example runs as written.
# --acceptance-criteria carries the row's dispatchability contract: the field
# every fleet foreman requires before it will dispatch the row. Free text —
# multi-line values are ONE JSON string, so the row stays one physical JSONL
# line with the newlines JSON-escaped. Omitting the flag writes NO
# acceptance_criteria key at all (never an empty placeholder). This is the
# sanctioned write path for the published release, so never hand-edit
# tasks.jsonl for it.
boardctl -C ~/myproject create --id FEAT-1 --title "Add retry" \
    --acceptance-criteria "1) retry is idempotent; 2) full suite green"

# CF-530: delivery routing hints — WHERE a row's closeout evidence should be
# delivered in chat, and HOW. --deliver is a platform-agnostic target
# ("telegram:<chat_id>:<thread_id>"); --deliver-mode is link (report URL only,
# the fleet-wide default) or full (full report body). These are routing
# METADATA only: boardctl never sends chat messages itself — closeout and
# scheduler tooling read the keys and do the delivering. Omitting either flag
# writes NO key (never an empty placeholder); --deliver-mode accepts only
# link|full.
boardctl -C ~/myproject create --id FEAT-9 --title "Render chapter" \
    --deliver "telegram:-1003310984808:196286" --deliver-mode link
boardctl -C ~/myproject create --id FEAT-1 --title "Add retry" \
    --reasoning "Idempotent retry with backoff" --evidence-run-id qa-2026-09-18T04:11Z

# rows can carry WHERE the work happened and WHICH agent runs did it
# (see "Worktree, branch and session fields" below)
boardctl -C ~/myproject create --id FEAT-2 --title "Add caching" \
    --worktree /home/me/wt/ft-2 --branch wt/ft-2 \
    --session 2f8c41a0 --session 91ab77c2

# size a row (--complexity, default 3) and declare dependencies.
# --depends-on takes a comma-separated id list and becomes the row's
# depends_on array; every id must already exist — an unknown id is
# REFUSED at write time (exit 1, nothing written: create the
# dependency first). The dangling-reference side of this gate is
# `validate --fail-on dangling-dep`.
# (The FEAT-2 create above runs first on purpose, so this example's
# --depends-on resolves: the fences are runnable top-to-bottom in
# reading order, which the mechanical fence gate in cmd/boardctl
# proves on every `go test` run.)
boardctl -C ~/myproject create --id FEAT-3 --title "Add jitter" \
    --complexity 2 --depends-on FEAT-1,FEAT-2

# update a task row (each flag updates only its named field). A completion is
# provenance-checked — the status flip plus a real evidence run — and is
# documented in "Completing a task: the evidence run is a real directory"
# below.
# BT-060: --title rewrites a row's title in place (with the task_updated event)
boardctl -C ~/myproject update FEAT-1 --title "Add retry with backoff"
boardctl -C ~/myproject update FEAT-1 --worktree /home/me/wt/ft-1 \
    --branch wt/ft-1 --session 2f8c41a0
# v0.1.11 and earlier reject --acceptance-criteria; the published release has
# accepted it since v0.2.0, so the following acceptance-criteria example runs
# as written.
# DF-BOARDCTL-50: --acceptance-criteria authors or repairs the dispatchability
# field on a row that already exists (create's twin flag). The value REPLACES
# the row's criteria, multi-line text included (one JSON string, one physical
# row line); omitting the flag leaves the key untouched and never creates an
# empty one. A row without criteria is exactly what foremen refuse to
# dispatch — this flag is the sanctioned fix, not a tasks.jsonl hand edit.
boardctl -C ~/myproject update FEAT-1 \
    --acceptance-criteria "1) retry is idempotent; 2) full suite green"
# worker and completion metadata (each flag updates only its named field)
boardctl -C ~/myproject update FEAT-1 --worker-status complete \
    --completed-at "2026-10-10 19:30:00"
# BT-68: --note targets foreman_note and APPENDS to a non-empty existing
# note (existing note + blank line + new note), so a second note can never
# silently destroy the first. An absent/empty note takes the new text
# verbatim.
boardctl -C ~/myproject update FEAT-1 --note "Verified on the staging board"
boardctl -C ~/myproject update FEAT-1 --note "Second verification note"
# --replace is a flag (takes no value) used together with --note: it
# OVERWRITES foreman_note instead of appending — the only overwrite path
# for that field.
boardctl -C ~/myproject update FEAT-1 --replace --note "Replacement note"
# Omitting --note leaves foreman_note untouched (--replace without --note
# is a no-op too).
boardctl -C ~/myproject update FEAT-1 --status blocked \
    --blocked-reason "Waiting for release authorization"

# canonicalize one row's status/guard_result/ci_result spelling in place
# (read-alias fix path; no-op + "already canonical" when nothing is dirty)
boardctl -C ~/myproject update FEAT-1 --normalize
boardctl -C ~/myproject normalize-statuses    # board-wide alias pass, one atomic write (BT-081); see the status-vocabulary section

# append a raw audit event. --tick N ALSO rewrites the board header's
# ticks_total counter to max(old, N) — board.jsonl line 1 (topology A), or
# line 1 of tasks.jsonl on legacy topology-B boards — and prints a stderr
# notice naming the file and the old -> new value.
boardctl -C ~/myproject event --type audit --tick 42 --detail-text 'tick 42 summary'
# --no-tick-write appends the event row but skips that header rewrite:
boardctl -C ~/myproject event --type audit --tick 43 --detail-text 'manual tick' \
    --no-tick-write
# header ticks_total is NOT rewritten, so the counter can lag the event trail
# and the next `boardctl doctor` drift check FAILS ("ticks_total < max events
# tick_number"). The default header bump is the safer choice; --no-tick-write
# is an escape hatch for boards/tools that manage the header themselves.

# DOC-33: --task-id, --actor and --detail shape the appended event row
# (--detail @file reads the detail JSON from a file and is mutually
# exclusive with --detail-text; see "Event flags" below for all three)
boardctl -C ~/myproject event --type audit --tick 44 --task-id BT-042 \
    --actor foreman --detail @/tmp/detail.json

# read/patch the board header (line 1 of board.jsonl; line 1 of tasks.jsonl
# on a legacy topology-B board)
boardctl -C ~/myproject header --json          # print the header (raw JSON)
boardctl -C ~/myproject header                 # pretty-printed

# four --set-* flags; combine any of them, at least one is required:
# --set-last-commit takes any string, but the drift pointer is a commit id:
# stamp the full hash ("$(git rev-parse HEAD)"), never an abbreviation.
boardctl -C ~/myproject header --set-ticks-total 42 --set-last-commit "$(git rev-parse HEAD)"
boardctl -C ~/myproject header --set-ticks-idle 3
boardctl -C ~/myproject header --set-last-tick "2026-10-19T21:53:25.000000-05:00"
# counters must be >= 0 — --set-ticks-total / --set-ticks-idle reject a
# negative value (exit 1, nothing written; BT-007). A successful write prints
# the keys it changed, e.g.
#   header updated (line 1 of board.jsonl): ticks_idle, last_tick, updated_at
# (a topology-B board reports "line 1 of tasks.jsonl" instead)

# the header object's keys (what `header --json` returns):
#
# | key          | type            | meaning / default                                  |
# |--------------|-----------------|----------------------------------------------------|
# | project      | string          | board identity — the lane name create's paperwork  |
# |              |                 | priority default keys on; --project at init,       |
# |              |                 | default the target directory's basename            |
# | namespace    | string          | second identity layer; --namespace at init,        |
# |              |                 | default = project                                  |
# | version      | integer         | header schema version; init writes 1               |
# | ticks_total  | integer         | last completed tick; init 0; also bumped to        |
# |              |                 | max(old, N) by every `event --tick N`              |
# | ticks_idle   | integer         | idle-tick counter; init 0; set via --set-ticks-idle|
# | cooldown_s   | integer         | lane cooldown seconds; init 21600 (the 6h fleet    |
# |              |                 | default); no CLI setter                            |
# | last_commit  | string or null  | last landed commit; init null until the first      |
# |              |                 | --set-last-commit (value stored verbatim)          |
# | last_tick    | string or null  | last completed tick's timestamp; absent on a fresh |
# |              |                 | init; written by `event --tick` (in the header's   |
# |              |                 | own timestamp dialect) and --set-last-tick         |
# | updated_at   | string          | last header write; absent on a fresh init, then    |
# |              |                 | refreshed automatically on EVERY successful header |
# |              |                 | mutation in the header's own dialect (BT-024)      |
#
# `version` and `cooldown_s` have no setter — they are written by `init` and
# shape-checked by validate; edit board.jsonl by hand if one must change.
# --set-last-commit / --set-last-tick store the given value verbatim.

# on a board with NO header (no board.jsonl and line 1 of tasks.jsonl is a
# task row) both forms refuse with "no header on this board" (exit 1) —
# nothing is written, so a header write can never land in a task row

# DOC-35: the header setters + header object contract are documented below —
# all four --set-* flags (ticks-total, ticks-idle, last-commit, last-tick)
# and the nine header keys `header --json` returns.

# subtasks + comments (BT-099): decompose one row into child rows, discuss on
# the board. decompose scaffolds N children from the parent as template
# (priority, capability_tags, type + configured detail.metadata inherit;
# each child carries parent: <PARENT-ID> and does NOT depend on the parent).
# Default --parallel: independent children, a wave can absorb N workers —
# --sequential is the opt-in chain (child_i depends on child_{i-1}) and
# prints "wave absorbs 1 worker (sequential chain — use --parallel for N)".
# Ids auto-mint next-id-style; --first-id pins the first child's id.
boardctl -C ~/myproject create --id DF-EX-100 --title "Add exports" --priority P2
boardctl -C ~/myproject decompose DF-EX-100 --count 2 --first-id DF-EX-101
# the parent's read-time rollup (never stored — recomputed on every read):
#   CHILDREN: 2/2 open (pending 2)
#   CHILD DEPS (union): (none)
boardctl -C ~/myproject show DF-EX-100
# create-side subtask flags (BT-099): --parent links the row under an OPEN
# parent (self-parent, missing parent, complete parent, or a link that closes
# a parent cycle is REFUSED, nothing written); --expected-files is ONE comma
# list; --verify-steps is repeatable and order-bound. Both write the
# detail.metadata arrays decompose's children inherit (typed parents only —
# an untyped parent drops them with a warning).
boardctl -C ~/myproject create --id DF-EX-106 --title "Export CSV endpoint" --parent DF-EX-100 --expected-files cmd/export.go,internal/export/export.go --verify-steps "go build ./..." --verify-steps "go test ./internal/export/..."
# update-side twins: --expected-files/--verify-steps REPLACE their arrays;
# --parent re-points the link, --parent "" removes it entirely.
boardctl -C ~/myproject update DF-EX-106 --expected-files cmd/export.go --verify-steps "go test ./internal/export/..."
# a comment appends ONE typed event to events.jsonl — tasks.jsonl is never
# touched, updated_at never moves, the header tick counter never bumps.
# --reply-to must name an existing comment event on the SAME task; --author
# defaults to foreman; both/neither of --body/--body-file and an
# empty-after-trim body refuse (exit 1, nothing appended).
boardctl -C ~/myproject comment DF-EX-101 --body "taking this step first" --author bane
boardctl -C ~/myproject show DF-EX-101 --events --json
                                                # the thread as a stable array:
                                                # [{event_id, ts, author, body,
                                                #  in_reply_to}], event-id order;
                                                # [] and exit 0 when the row has
                                                # no comments. Bare
                                                # `show <id> --json` (no
                                                # --events) is the single
                                                # task-row object.
# ready withholds a parent whose open children are ready ("children first" —
# the parent prints in a WITHHELD (open children ready) line until they close;
# `next` never picks a withheld parent).

# round-trip a report export into the board (BT-022): a board-report/v1
# JSON from `render --json`. Identical rows are no-ops; same-id rows with
# different content are SKIPPED — --renumber appends them under the next
# free fleet-style id instead (same prefix, same digit width). The plan
# (including every renumber) is built before any byte is written.
# The export is BOARD-SCOPED: import refuses a report rendered from a board
# whose identity differs from the target — exit 1, nothing written, e.g.
#   boardctl: board mismatch: export is for board "proj"; target board is
#   "bctl-rt" (-C <target board dir>)
# (the trailing -C names the resolved target board dir). Copying rows between
# DIFFERENT boards is not supported; same-board recovery only.
boardctl -C ~/myproject import export.json --dry-run --renumber   # preview
boardctl -C ~/myproject import export.json --renumber             # apply
```

### Completing a task: the evidence run is a real directory (TR-251)

`update --status complete` is a provenance-checked write, not just a status
flip (BOARD-GUARD-003/TR-251). Both identifiers must be REAL, or the write
is refused with exit 1:

- `--commit-hash` must be a **FULL 40- or 64-hex commit id that RESOLVES in
  this repository**. Abbreviations such as `abc1234` and symbolic refs such
  as `HEAD` are refused. `"$(git rev-parse HEAD)"` stamps the current HEAD
  commit.
- `--evidence-run-id` must name an **existing
  `.gitreins/history/<date>/<run-id>/` directory** whose `verdict.json`
  grades THIS task and THIS commit. A bare token that names no such
  directory (`qa-run-1`) is refused.

The run directory is a precondition, so create it before the completion.
This fence is setup, not boardctl — it `cd`s into the repo, so the paths are
the ones the completion below uses (the mechanical README-fence gate skips
fences like this and logs the reason):

```bash
cd ~/myproject
mkdir -p .gitreins/history/$(date +%F)/qa-run-1
cat > .gitreins/history/$(date +%F)/qa-run-1/verdict.json <<EOF
{"task_id":"FEAT-1","commit":"$(git rev-parse HEAD)","passed":true}
EOF
```

Then run the completion against that run — `FEAT-1` is the row created
earlier in this section, and both sides stamp the current HEAD (with no
commit in between; if you do commit, re-run the setup so the verdict grades
the commit you are stamping):

```bash
boardctl -C ~/myproject show FEAT-1
boardctl -C ~/myproject update FEAT-1 --status complete --commit-hash "$(git rev-parse HEAD)" \
    --guard PASS --ci GREEN --summary "retry added (+80/-12)" --evidence-run-id qa-run-1
```

A second identical completion exits 0, leaves the row unchanged, and appends
no second `task_completed` event. `--commit-hash` stays on the task row; the
header drift pointer only moves via `header --set-last-commit`.

### Umbrella repos — a unified view over linked child boards (BT-078)

Multi-service products often use an umbrella repo whose real work picture
spans several project boards. `boardctl umbrella` is a **read-only** unified
view over this repo's own board plus every child board registered under the
symlink registry `.coding-hermes/links/`.

The registry convention: one symlink per child repo, **named after the child
repo**, aimed at the child's `.coding-hermes` directory:

```bash
mkdir -p ~/myproduct/.coding-hermes/links
ln -s ~/services/auth/.coding-hermes   ~/myproduct/.coding-hermes/links/auth
ln -s ~/services/billing/.coding-hermes ~/myproduct/.coding-hermes/links/billing

# census (default): one line per board with per-repo task counts. The count is
# the RAW tasks.jsonl row count — it includes each board's fixture rows from
# fixtures.jsonl (see the fixture rule under Usage), while --list and --stats
# below exclude them; the umbrella surface has no --all to opt fixtures into
# the task table, so census count minus stats total is the fixture delta.
boardctl -C ~/myproduct umbrella

# unified task list with the REPO column; ids are repo-qualified (<repo>/<id>)
boardctl -C ~/myproduct umbrella --list

# filter the task table by status (comma-separated OR list; read aliases
# like done/completed/todo normalize to their canonical value; unknown
# spellings are a usage error)
boardctl -C ~/myproduct umbrella --list --status pending
boardctl -C ~/myproduct umbrella --list --status in_progress,review

# per-repo stats + grand totals
boardctl -C ~/myproduct umbrella --stats

# per-board validate reports + cross-board depends_on resolution
boardctl -C ~/myproduct umbrella --validate

# machine-readable census (boards, findings, totals)
boardctl -C ~/myproduct umbrella --json
```

Per-initiative rollup across the view (BT-093): standing in the umbrella
repo, `initiatives --umbrella` answers "which programmes span this
product?" in one command — per-initiative totals aggregated over this
repo's own board plus every child board, one bucket per initiative slug,
each bucket carrying its per-repo breakdown keyed by the same repo
qualifiers:

```bash
boardctl -C ~/myproduct initiatives --umbrella
boardctl -C ~/myproduct initiatives --umbrella --json --status pending
```

The counting rules are the single-board rollup's (deferred excluded from
actionable, complete/failed not actionable, unscoped rows never bucketed):
the aggregate numbers ARE the per-board rollups, summed. A child board that
fails to read is reported as an ERROR finding (stderr, exit 1) and its rows
are ABSENT from the totals — healthy boards' totals still print, but the
exit makes the degraded output impossible to read as a clean success.
`--skip-bad-lines` arms the tolerant row-level read on every board in the
view and the SKIPPED-LINES evidence block rides stderr (the same contract
as `umbrella --skip-bad-lines` below). Plain `initiatives` (no `--umbrella`)
is unchanged: it still rolls up exactly one board.

Provenance and identity: every result names the repo each task came from,
and task identity across the view is `<repo>/<id>` (`QualifiedTaskID`) —
the same id in two child boards stays two distinct tasks, never merged.

Cross-board relations resolve only when unambiguous: a `depends_on` id that
exists locally resolves repo-locally (a warning notes when the id also
exists elsewhere), an id that exists in exactly one other repo resolves
cross-repo, and an id that exists in several boards is reported **AMBIGUOUS**
with its candidate repos — never silently bound to a guessed task.

Safety: the aggregation is structurally read-only (it reuses the same read
paths as `list`/`stats`/`validate`; no write verb exists on the umbrella
surface). Link targets are canonicalized and must be directories hosting a
real board inside a git repo; broken links, symlink loops, over-deep chains,
non-board targets and targets outside any determinable repo are reported as
findings (exit 1) — never followed or repaired. Two links to the same target
dedupe to one board with a warning. Writes stay single-repo: aim `-C` at the
one owning repo. `--strict` additionally fails on warning-level findings.

#### Degraded reads: `--skip-bad-lines` (DF-BOARDCTL-47)

One unparseable line in one child board must not cost you the whole picture —
but it must never look like a clean one either. The umbrella therefore has two
explicit line-level modes:

| mode | behaviour |
|---|---|
| default | **fail-closed.** The FIRST unparseable line in any board aborts the whole view: `<repo> (<board dir>): <file>: line N: <parse error>`, exit 1, no partial output. |
| `--skip-bad-lines` | **degraded with evidence.** Every parseable row of every healthy board is still counted/listed; each skipped line is reported on stderr as a `SKIPPED-LINES` block naming the board, the file and the 1-based line, plus the offending snippet; the command exits 1. |

```bash
boardctl -C ~/myproduct umbrella --stats --skip-bad-lines
# stdout: the healthy boards' per-repo stats and the grand totals
# stderr:
# SKIPPED-LINES: 1 line(s) could not be parsed and were skipped:
#   warpfs (/…/warpfs/.coding-hermes/board): /…/tasks.jsonl line 412: duplicate key "worker_status" in row
#     {"id": "…", "worker_status": "complete", "worker_status": "review"}

boardctl -C ~/myproduct umbrella --list --skip-bad-lines   # same rows, same evidence
```

The block rides stderr, so `umbrella --json --skip-bad-lines` still emits
parseable JSON on stdout. Exit 1 is the contract — a degraded view is never a
clean success. Repair the named board (`validate --repair`, below) and the plain
command returns to exit 0.

### show

`boardctl show <id>` prints one task row as pretty JSON (add `--events` for the
task's audit trail):

```bash
boardctl -C ~/myproject show FEAT-1
boardctl -C ~/myproject show FEAT-1 --events
```

#### Degraded reads: `show --skip-bad-lines`

Every line-oriented read in boardctl is **fail-closed by default**: the first
unparseable line of `tasks.jsonl` or `events.jsonl` aborts the whole command
with a parse error naming the file and the 1-based line, and nothing is
printed. That is correct when you want a hard stop — but when a board is
already damaged and you need the rows that still parse, `show` (like `list`,
`stats`, `render` and `validate`) accepts `--skip-bad-lines`:

| mode | behaviour |
|---|---|
| default | **fail-closed.** The first unparseable line aborts the command: `<file>: line N: <parse error>`, exit 1, no output. |
| `--skip-bad-lines` | **degraded with evidence.** The requested row still prints when its line parses; every skipped line is reported on stderr as a `SKIPPED-LINES` block; the command still exits 1. |

Three properties are the contract:

- **Parseable output is retained.** A damaged board does not erase the row you
  asked for: if the row's own line parses, it prints in full, damaged
  neighbours notwithstanding. (The damaged line itself never yields a row —
  `show <damaged-id>` reports `task not found` even under the flag, because
  nothing parseable carries that id.)
- **The `SKIPPED-LINES` block rides stderr** and names every skipped line —
  file, 1-based line number, parse error, plus the offending snippet — so the
  evidence identifies the damage even when stdout is redirected or consumed by
  a script.
- **Exit is 1 whenever anything was skipped**, with a
  `board read was degraded: unparseable lines were skipped` note on stderr. A
  degraded read must never read as a clean success: pipelines checking `$?`
  see the failure, and the row above the block is still there to be read.

`--skip-bad-lines` is read-only and composes with `--events`: events that
parse are printed, skipped event lines join the same `SKIPPED-LINES` block.
Replayable demonstration (creates a THROWAWAY board under `/tmp` — no real
board, no external dependency — with a torn row and a torn event line):

```bash
D=$(mktemp -d /tmp/boardctl-demo.XXXXXX)   # throwaway demo board
B="$D/.coding-hermes/board"; mkdir -p "$B"
printf '%s\n' '{"id":"DEMO-1","title":"healthy row","status":"pending"}' \
    > "$B/tasks.jsonl"
printf '%s\n' '{"id":"DEMO-2","title":"torn row' >> "$B/tasks.jsonl"  # damage
: > "$B/events.jsonl"
printf '%s\n' '{"id":1,"task_id":"DEMO-1","type":"task_created","ts":"2026-10-24T00:00:00Z","data":{}}' >> "$B/events.jsonl"
printf '%s\n' '{"id":2,"task_id":"DEMO-1","torn' >> "$B/events.jsonl" # damage

# default: fail-closed — the healthy row is invisible behind the parse error
boardctl -C "$D" show DEMO-1
# boardctl: /tmp/…/tasks.jsonl: line 2: unexpected EOF      (exit 1)

# tolerant: the healthy row prints, the damage is reported, exit stays 1
boardctl -C "$D" show DEMO-1 --skip-bad-lines
# {
#   "id": "DEMO-1",
#   "title": "healthy row",
#   "status": "pending"
# }
# SKIPPED-LINES: 1 line(s) could not be parsed and were skipped:
#   /tmp/…/tasks.jsonl line 2: unexpected EOF
#     {"id":"DEMO-2","title":"torn row
# boardctl: board read was degraded: unparseable lines were skipped (see
# SKIPPED-LINES above)                                      (exit 1)
```

To recover the board itself — salvage every parseable row into
`tasks.rewritten.jsonl` for review — use `validate --repair`
(see the damaged-board salvage procedure under `render`/`validate` and the
"Damaged-board recovery" section of
`skills/boardctl-usage/SKILL.md`; `--repair` needs no `--skip-bad-lines`).

### ready and direction — dispatchability now, projection next (BT-097)

Two read-only verbs answer the two questions a foreman asks first: *what can
I dispatch right now?* and *how much work is left in this direction, and in
what order will it unlock?*

```bash
boardctl ready     -C <dir> [--initiative SLUG] [--json] [--blocked] [--skip-bad-lines]
boardctl direction -C <dir> [--json] [--skip-bad-lines]
```

**`ready`** lists every open row — not `complete`, not `deferred` — whose
**transitive `depends_on` ancestors are all complete**, i.e. the rows that can
be dispatched this instant. Rows are grouped by initiative (plus a
`(no initiative)` group); each header carries the count and how many workers
that group could absorb, and rows print as `ID  P<n>  title`. A parent with
at least one open child that is itself ready is **withheld** from the list —
children dispatch first (BT-099) — and is reported in the withheld block.
`--initiative SLUG` scopes the list to one programme, `--blocked` appends a
BLOCKED section naming each non-ready open row with its blocker chain (so
"ready printed 15" can never silently mean "15 of 23"), `--json` emits the
machine payload, and `--skip-bad-lines` is the standard degraded read
(see `show` above).

**`direction`** is the reverse view. Per open initiative it prints
`total | complete | failed | deferred | remaining`, then `ready now: N (ids)`,
`blocked: N`, and a **wave projection**: counts derived from the dependency
graph's topological levels — wave 1 is the ready-now set, wave k+1 is what
unlocks once wave k completes (assuming every dispatched row completes).
A `withheld parents` line appears when BT-099 suppression is active, and a
final `(no initiative)` line reports the unscoped remainder.
`--json` emits the same report as JSON.

Fresh-build reviewer recipe — the two probe commands recorded in
`.coding-hermes/board/evidence/boardctl-docs-2026-11-10-13-38-53-frozen.md`:

```bash
go build -o /tmp/boardctl ./cmd/boardctl
/tmp/boardctl ready     -C <repo>   # exit 0: "ready now: N row(s) across M initiative group(s)",
                                    # per-group blocks, then "blocked: K row(s) — re-run with --blocked ..."
/tmp/boardctl direction -C <repo>   # exit 0: "1 open initiative(s)", per-initiative
                                    # total | complete | failed | deferred | remaining,
                                    # ready now / blocked / wave projection, then the
                                    # "(no initiative)" line
```

Observed on this repository's own board on 2026-12-01 (counts drift as the
board moves; the line shapes are the contract): `ready` printed
`ready now: 15 row(s) across 1 initiative group(s)` with `blocked: 8 row(s)`;
`direction` printed `1 open initiative(s)` and
`(no initiative)  total 290 | remaining 21 | ready now 15 | wave projection: [15]`.
The evidence artifact's own frozen readings were `ready now: 25 row(s) across
3 initiative group(s)` / `blocked: 7 row(s)` and `2 open initiative(s)` /
`unscoped total 249, remaining 27, ready now 21`.

### Headerless boards

A board can hold just `tasks.jsonl` + `events.jsonl` with no `board.jsonl` and
no metadata row — line 1 is an ordinary task row (real case:
`coding-hermes-tools`). That is a **headerless** board: it has no header to
read and no header row to rewrite.

```
boardctl -C <dir> header --set-ticks-total 90   # refused, exit 1,
                                                # "no header on this board"
boardctl -C <dir> header --json                 # refused the same way
boardctl -C <dir> validate                      # exit 0 with one
                                                # [warn] headerless board
                                                # (no board.jsonl) line
```

Reads are unaffected (`list`, `show`, `stats`, `render`, `doctor`, `create`,
`update`, `event` all work — line 1 is enumerated as the task it is), and
`validate`/`doctor` skip the header counter checks with that one note instead
of reporting a task row as a malformed header. Both the refusal and the note
are gated on line 1's SHAPE: a legacy **topology-B** board (line 1 *is* a
header object) stays fully writable, and the write path additionally refuses to
stamp header keys into any row carrying `id`/`title`/`status`.

### serve

`boardctl serve` starts a loopback-only upload server: open it in a browser,
pick a board folder or a `.zip` of board folders, and get the self-contained
multi-board HTML report back. Nothing is written to your board files.

#### Upload temp roots (QA-BOARDCTL-020)

Each upload is extracted under a fresh temp root in the system temp dir,
named `boardctl-serve-<pid>-<suffix>` (stamped with the owning process's
pid). A clean SIGINT/SIGTERM removes every root the process owns. If serve
dies ungracefully (SIGKILL, crash, power loss), those roots cannot be
cleaned at the time — so every `serve` start first sweeps `boardctl-serve-*`
roots whose owning pid no longer exists, plus pid-less roots left by older
versions. A pid-stamped root of a LIVE process is never swept (pid recycling
is treated conservatively: a recycled pid keeps its tree until that pid
dies too).

```bash
boardctl serve                       # http://127.0.0.1:8787
boardctl serve --addr 127.0.0.1:9000 # any loopback host/port; a non-loopback
                                     # --addr (0.0.0.0, 10.x, a hostname) is
                                     # refused with exit 2 — serve has no auth
                                     # and must never leave the machine
boardctl serve -C ~/myproject        # the -C board is included in every report
boardctl serve                       # …then open http://127.0.0.1:8787/ui —
                                     # the read-only web UI (BT-075): boards,
                                     # rows, validation, analytics, events
```

#### The web UI (BT-075)

`serve` also hosts a read-only web UI at `/ui` (BT-075): one self-contained
page — inline CSS/JS, no external assets, no auth (the same loopback posture
as the uploader) — that lists every loaded board and lets you browse rows,
validation findings, analytics and the event timeline without running CLI
verbs. The page's head carries one inline `data:image/svg+xml` favicon link,
so the browser renders the tab icon without requesting `/favicon.ico` or any
external asset (DF-BOARDCTL-30). Everything it shows is a SNAPSHOT: the `-C` board as resolved at
startup, or an upload as extracted. Files changing on disk afterwards never
change what the UI shows until a new upload or a restart ("refresh =
re-upload or restart serve"). The UI is read-only: zero write surfaces, no
repair/apply/decide buttons — those stay CLI-only — and it is
provide-dont-force: nothing schedules, hooks, or requires it.

Read-only API of the same snapshots:

| endpoint | answers |
|---|---|
| `GET /ui` | the web UI document with the initial snapshot embedded (renders even if the API fails) |
| `GET /api/boards` | the loaded boards: name, slug, topology, task_total, done, open (+ additive `validate_pill`, `loaded_at`) |
| `GET /api/board/{slug}` | one board's full read model: rows, header, derived analytics, validate findings, census, sweep census, loaded_at |
| `GET /api/events/{slug}` | one board's event rows with the detail ladder already applied |

An unknown slug answers 404 with a JSON body. The complete route set of
`serve` is exactly `GET /`, `POST /`, `GET /api/boards`, `GET /ui`,
`GET /api/board/{slug}`, `GET /api/events/{slug}` — anything else 404s.
The favicon on both `GET /` and `GET /ui` is the same inline
`data:image/svg+xml` link baked into each page's head, so `/favicon.ico`
is never requested and no seventh route or external asset exists.
The generated OpenAPI contract (docs/muster/openapi.yaml) describes all six
operations; `go run ./cmd/gendocs` regenerates it after any serve change.

The `-C` board, when it resolves, is PREPENDED to every report the server
renders — reports are always `-C` board first, then uploaded boards, so a
two-board zip alongside `-C` renders three boards. A `-C` that resolves to
nothing is fine; the server starts anyway and prints a note.

Every directory that contains BOTH `tasks.jsonl` and `events.jsonl` (at any
depth, in a folder upload or inside a zip) is registered as a board. When the
upload registers none — a file posted with the wrong field name, or a folder
without that pair — the report still renders (the `-C` board if present,
otherwise HTTP 400) and carries a visible banner notice:

```
0 boards found in upload: a board is a directory containing BOTH tasks.jsonl and events.jsonl
```

### render

`boardctl render` writes the self-contained analytics HTML report from one or
more boards (read-only — the board files are never touched):

```bash
boardctl -C ~/myproject render -o report.html      # default -o: board-report.html in the working directory
boardctl render -C ~/myproject -o report.html --tz America/Bogota --json report.json
boardctl render -C ~/myproject -o -                # -o - writes the HTML to stdout
```

The checked-in `cmd/boardctl/board-report.html` is a deterministic demo fixture;
rendering that exact path pins its snapshot timestamp so regeneration is byte-stable.
GitReins runtime logs under `.gitreins/logs/` are ephemeral and ignored; durable
run evidence remains under `.gitreins/history/`.

- `-o out.html` — output HTML file; `-` writes to stdout.
- `--tz <IANA zone>` — report timezone for all day bucketing (e.g.
  `America/Bogota`); default is the machine's local zone. Pin it for
  reproducible output.
- `--json <path>` — ALSO write the raw `board-report/v1` payload as JSON to
  `<path>`; that file is the exact format `boardctl import` consumes, so
  `render --json` + `import` round-trips a report into the SAME board
  (same-board recovery of its rows). The export is board-scoped: import
  verifies the target's identity and refuses any other board — exit 1,
  nothing written — as
  `boardctl: board mismatch: export is for board "<export-board>"; target
  board is "<target-board>" (-C <target board dir>)`.
  Copying rows between DIFFERENT boards is not supported.
- `--skip-bad-lines` — degrade with evidence: keep every line that parses,
  report unparseable lines on stderr, exit 1 when anything was skipped.

Damaged-board salvage (DF-BOARDCTL-9): when a board fails to parse, `boardctl
validate --repair` re-reads it tolerantly (no `--skip-bad-lines` needed
alongside) and writes every salvageable row — re-serialized in the board's own
style — to `tasks.rewritten.jsonl` in the board dir, dropping unparseable
lines and reporting their line numbers in the repair summary. `tasks.jsonl`
is NEVER modified by `--repair`: the review file is the deliverable, and the
command exits 0 once it is written, even when lines were dropped. Applying it
is a deliberate manual procedure — inspect, diff, validate the candidate,
swap:

```bash
boardctl -C ~/myproject validate --repair
# repair: wrote 142 salvaged row(s) to .../board/tasks.rewritten.jsonl
# repair: dropped 2 unparseable line(s) (tasks.jsonl line(s): 57, 214)
# review: tasks.rewritten.jsonl is FOR MANUAL REVIEW — tasks.jsonl was NOT
#         modified. Diff, verify, then replace by hand if it looks right.

diff ~/myproject/.coding-hermes/board/tasks.jsonl \
     ~/myproject/.coding-hermes/board/tasks.rewritten.jsonl

# validate the candidate before committing to it: stage it as tasks.jsonl in a
# scratch dir beside copies of events.jsonl, board.jsonl and fixtures.jsonl,
# then validate the scratch board — expect RESULT: OK
boardctl -C ~/scratch-check validate

cp ~/myproject/.coding-hermes/board/tasks.rewritten.jsonl \
   ~/myproject/.coding-hermes/board/tasks.jsonl     # the swap is by hand, last
boardctl -C ~/myproject validate                    # RESULT: OK
```

Full metric semantics: [`docs/specs/board-analytics-report.md`](docs/specs/board-analytics-report.md).

### validate --strict-keys: key-uniformity enforcement (BT-056)

Fleet boards drifted into hundreds of one-off row shapes — typos
(`review_otes`), private dialects (`why` on 19 rows of one project),
composite squatters (`lines_added_removed`) — and nothing reported it,
because "the row parsed" was the only shape test. BT-056 declares a
task-row key canon (in `internal/board/keys.go`, not a config file, so a
board cannot widen its own canon):

- required on every row: `id`, `title`, `status`, `priority`;
- sanctioned extras: the create schema plus the measured fleet extras
  (`closed_at`, `detail`, `model_used`, `superseded_by`, ...);
- the `_note` family: any `<anything>_note` annotation key is sanctioned,
  so annotating a row never becomes drift.

A row key outside that canon is DRIFT. `validate` always reports it and
always prints the census line, but by default (lenient mode) drift is only
a `[warn]` and the command exits 0 — a legacy board still validates while
the drift stays visible:

```bash
$ tasks.jsonl has: {"id":"FEAT-2","title":"Legacy row","status":"review",
                    "priority":"P3","why":"needed for launch"}
boardctl -C ~/myproject validate
# key uniformity: 3/4 rows carry only canon keys; drift 1 row(s): why(1)
#   — 1 fixable by 'boardctl update <id> --normalize'
# [warn] tasks.jsonl line 4 (task FEAT-2): key(s) {why} outside the declared
#        canon — fixable with 'boardctl update FEAT-2 --normalize'
# RESULT: OK (4 warning(s))
#                                        <- exit 0: lenient by default
```

`--strict-keys` is the switch that makes the census a GATE: when any row
carries an off-canon key, the drift finding is promoted to an `[error]`
and validate exits 1 — so a CI job, cron sweep or hook chain can block on
row-shape drift the same way it blocks on duplicate ids:

```bash
boardctl -C ~/myproject validate --strict-keys
# ... same census and [warn] lines ...
# [error] key-uniformity drift: key uniformity: 3/4 rows carry only canon
#         keys; drift 1 row(s): why(1) — 1 fixable by
#         'boardctl update <id> --normalize' (promoted by --strict-keys)
# RESULT: FAIL (1 error(s), 4 warning(s))
#                                        <- exit 1: strict gate
```

Repair path: alias drift has a named fix — `boardctl update <id>
--normalize` renames a known alias to its canonical key (`why` →
`reasoning`, `acceptance` → `acceptance_criteria`, ...), refusing to
overwrite a key the row already has. Non-alias drift (typos, dialect keys)
needs a human decision; validate names the offending keys per row.

That overwrite refusal becomes a DEAD END on a dual-key row — one carrying
the alias key AND the canonical key (a partial repair left `why` beside
`reasoning`). Renaming `why` would clobber the canonical value, so
`--normalize` refuses and names its remedy; `--drop-conflicting-alias`
(BT-111, shipped v0.9.0) is the opt-in that resolves it. With `--normalize`
it drops the legacy alias key while the canonical key keeps its value and
position — the canonical value survives; the conflicting alias value is discarded.

```bash
$ tasks.jsonl has: {"id":"FEAT-3","title":"Dual-key row","status":"pending",
                    "priority":"P2","reasoning":"canonical value kept",
                    "why":"stale alias value"}
boardctl -C ~/myproject update FEAT-3 --normalize
# boardctl: cannot normalize: key "reasoning" already present — refusing to
#           rename "why" over it (decide which value survives by hand) —
#           remedy: boardctl update FEAT-3 --normalize
#           --drop-conflicting-alias (drops the legacy "why" key;
#           "reasoning" keeps its value and position)
boardctl -C ~/myproject update FEAT-3 --normalize --drop-conflicting-alias
# normalized task FEAT-3: key-drop "why" -> "reasoning"
```

(Output captured verbatim from a v0.9.0 binary against a scratch board whose
FEAT-3 row carried both `"why": "stale alias value"` and
`"reasoning": "canonical value kept"` — after the remedy, the row keeps
`"reasoning": "canonical value kept"` and no longer has `why`.)

```bash
boardctl -C ~/myproject update FEAT-2 --normalize
# normalized task FEAT-2: key "why" -> "reasoning"
boardctl -C ~/myproject validate --strict-keys
# key uniformity: 4/4 rows carry only canon keys (0 drift)
# RESULT: OK
#                                        <- exit 0: gate passes
```

Every validate run ends its census with the evidence line — quote it as
proof of zero drift:

```
key uniformity: N/M rows carry only canon keys (0 drift)
```

## Typed ticket types

A board can declare its own ticket types in `.coding-hermes/board/types.jsonl`
(relative to the repository passed with `-C`). Initialize the board first with
`boardctl -C /path/to/repo init`. Create the file below as a single JSON object
per line; the example is one line, not a multiline JSON document. A nonempty
file replaces the built-in type registry; an absent or empty file uses the
built-in `task`, `bug`, `feat`, and `chore` types.

### Example types.jsonl

```jsonl
{"slug":"release","display":"Release","rev":1,"template":{"title_prefix":"[RELEASE] ","default_priority":"P1","ac_skeleton":"- [ ] Verify artifact"},"metadata":[{"name":"channel","type":"enum","required":true,"values":["stable","beta"],"description":"Release channel"},{"name":"owner","type":"string","required":true}]}
```

Save that line as `/path/to/repo/.coding-hermes/board/types.jsonl`, then run:

```bash
boardctl -C /path/to/repo types --doctor
boardctl -C /path/to/repo types --json
boardctl -C /path/to/repo create --id REL-1 --title 'Version 1.0' --type release --meta channel=stable --meta owner=alex
boardctl -C /path/to/repo show REL-1
```

Each record has a required `slug` (lowercase letters, digits and single
hyphens; at most 64 characters) and `display`; `rev` defaults to 1. Append a
new record to revise a slug: the last line wins, and `types --doctor` reports
repeated or decreasing revisions. `retired: true` makes a type unavailable for
new rows. The optional `template` has `title_prefix`, `default_priority` (P0
through P5), and `ac_skeleton` (acceptance criteria text). Explicit
`--priority` and `--acceptance-criteria` take precedence over their template
values. The title prefix is prepended unless the title already starts with it;
there is no `--title-prefix` flag. Metadata has no template defaults: supply
explicit values with repeated `--meta name=value` flags.

The optional `metadata` array declares fields using `name` (lowercase
snake_case), `type`, `required`, and `description`. Types are `string`, `list`
(comma-separated values), `enum` (requires a `values` array), and `ref`
(requires a `ref` name; `task_id` checks that the referenced task exists).
For example, `{"name":"approval","type":"ref","ref":"task_id"}` declares
an optional task reference. Required fields must be supplied and enum values
must match the declared choices. Inspect the active schema with `boardctl types`.

## Board-lint pre-commit hook (BT-054)

`boardctl install` arms a git pre-commit hook that rejects a commit whose board
no longer validates — duplicate ids, dangling `depends_on` refs, spec-invalid
rows. It is the fleet's guard against the DF-BOARDCTL-9 class (one bad line
making a whole board unreadable) reaching origin.

```bash
# preview the hook block it will write (no files touched)
boardctl -C ~/myproject install --dry-run

# arm it: writes a managed block into .git/hooks/pre-commit
boardctl -C ~/myproject install

# retarget or re-balance
boardctl -C ~/myproject install --hook-path ~/myproject/.git/hooks/pre-commit
boardctl -C ~/myproject install --timeout 10        # default 30s, min 1
```

Operator notes:

- **Chaining.** Re-install MERGES into an existing pre-commit hook (e.g. a
  GitReins guard already there) — both exit statuses are honored; a failing
  either one blocks the commit. The managed block is delimited by
  `>>> boardctl board-lint managed block ... >>>` / `<<<` markers and is
  replaced wholesale on re-install, so upgrading boardctl and re-running
  `install` refreshes the lint logic in place.
- **Skip, never wedge.** The hook caps `validate` at `--timeout` seconds via
  `timeout(1)`. A slow, missing or wedged boardctl SKIPS the lint (commit
  proceeds); it must never block commits on tooling failure. It also skips on
  repos with no board (`.coding-hermes/board` absent).
- **What it gates on.** `boardctl validate -C <repo> --fail-on dangling-dep`.
  Duplicate ids or dangling refs exit 1 and the commit is refused with the
  validator's output shown; ordinary `[warn]` lines do not block.
- **Rollout across the fleet (BT-053).** `--fleet PAT` switches `install` into
  rollout mode: it enumerates the git repos under `--fleet-root` (default the
  home directory), selects the ones matching PAT — a comma-separated list of
  glob patterns or plain paths, e.g. `/home/me/*` or `axiom,crier` — and
  installs the same hook the single-repo command writes into each selected
  repo, printing one outcome line per repo (`installed`, `present`,
  `skipped-no-board`, `skipped-no-binary`, …) plus a closing summary. In fleet
  mode `-C` and `--hook-path` are refused as a usage error (they name one
  repo); `--timeout`, `--dry-run` and `--lint-mode` are honored and carried
  into every hook.

  ```bash
  # preview the rollout everywhere, nothing written
  boardctl install --fleet '/home/me/*' --dry-run
  # roll out under one root, warn-only lint
  boardctl install --fleet 'axiom,crier' --fleet-root ~/src --lint-mode warn
  ```

- **Lint mode (BT-069).** `--lint-mode enforce` (the default) is the classic
  behavior: a `boardctl validate` failure BLOCKS the commit. `--lint-mode
  warn` instead prints the validator's evidence behind a
  `WARN-ONLY — commit allowed (boardctl validate failed)` banner and lets the
  commit through — useful while a fleet of boards still carries legacy rows.
  In fleet mode the requested mode is written into every hook, so a warn
  re-roll lands fleet-wide with one invocation. An unknown mode is a usage
  error (`enforce` and `warn` are the only values).
- **Rollout fallout (BT-069).** Arming this on a repo whose board already
  carries spec-invalid rows makes every commit fail until the board is
  repaired. Before installing on an existing repo, run
  `boardctl -C <repo> validate` and clear any `[error]` findings first
  (`sweep-status --dry-run` for vocabulary cleanup).
- **Verify an install.** `grep -l board-lint <repo>/.git/hooks/pre-commit` —
  the managed block must be present. `install --dry-run` prints the block an
  existing install should match.

## Git-hook intake to crier (BOARDCTL-HOOK-001)

`boardctl hook` is the git-hook half of the crier always-working pipeline
(the crier repo's `specs/CRIER-GITHOOK-DISPATCH.md`): a board row that lands by commit or pull
is detected, signed and POSTed to crier's webhook ingest, which queues it for
the registered agent. The hook is a dumb, signed doorbell — crier's
reconciliation sweep remains the durable path, so a missed hook is never a
lost row.

```bash
# preview the exact managed block (nothing written)
boardctl -C ~/myproject hook install --hook post-commit \
    --crier-url http://127.0.0.1:8080 \
    --secret-file ~/.config/crier/boardctl.secret --dry-run

# arm it: appends a delimited managed block to .git/hooks/post-commit
boardctl -C ~/myproject hook install --hook post-commit \
    --crier-url http://127.0.0.1:8080 --secret-file ~/.config/crier/boardctl.secret

boardctl -C ~/myproject hook doctor        # per-hook health + spool + dead letters
boardctl -C ~/myproject hook flush         # drain the spool on demand
boardctl -C ~/myproject hook uninstall --hook post-commit
```

Operator notes:

- **Managed block.** `install` appends a block delimited by
  `# >>> boardctl-dispatch BEGIN (hook=…)` / `# >>> boardctl-dispatch END` and
  records the absolute path of the installing binary (falling back to
  `boardctl` on `PATH`). An existing hook body is never rewritten; the block is
  inserted BEFORE a trailing top-level `exit`/`exec` so it is reachable
  (DF-CRIER-433), and `doctor` refuses a marker that sits behind one.
- **Uninstall is exact.** It removes ONLY the managed block: a sibling body is
  restored byte-identically (including the "did the body end in a newline"
  fact). A hook left with nothing but a shebang is removed entirely; a second
  uninstall exits 1 naming the hook.
- **Detection.** `post-commit` diffs `HEAD^..HEAD`, `post-merge` diffs
  `ORIG_HEAD..HEAD` (no `ORIG_HEAD` ⇒ named no-op, exit 0). Only rows that are
  `pending` and not fixtures are dispatched; everything else is a named `SKIP`.
- **Signing.** Each row POSTs to `<crier-url>/ingress/webhooks/<source-id>`
  with `X-Crier-Timestamp`, `X-Crier-Signature: sha256=HMAC(secret,
  timestamp + "." + body)` and `Idempotency-Key:
  boardctl:<row-id>:<content-hash>` — the hash covers the row WITHOUT its id
  (spec §10.3), so SEEN+ADDED collapse to one logical event while an edit with
  new content is a new one. The secret file must be mode `0600`, is re-read per
  dispatch, never baked into the hook body and never logged.
- **Never blocks git.** Every dispatch path exits 0. A failed POST spools the
  row under `<board-dir>/.dispatch-spool/` (created `0700`, gitignored at
  install); the next hook fire or `hook flush` retries it, and after 3 attempts
  the batch becomes a `dead-letter.jsonl` record naming the row ids and the
  last failure — `hook doctor` prints the census. Nothing is dropped silently.
- **Batch cap.** `--batch-cap` (default 50) bounds rows per fire (R16); rows
  beyond it spool instead of being dropped. `--budget` (default 10s) bounds
  total wall time.

## Start a board

A fresh project has no board yet. `init` bootstraps one — it writes the four
topology-A files (`tasks.jsonl`, `events.jsonl`, the `board.jsonl` header, and
`fixtures.jsonl`) under `<dir>/.coding-hermes/board`, nothing else.
`tasks.jsonl` starts seeded with the fleet-standard NEVER-DONE perpetual audit
fixture row, which is registered in `fixtures.jsonl` (the perpetual fixture
registry) as well. No git init, no commits, and
it is no-clobber: re-running on an initialized board just prints "already
initialized" (exit 0).

```bash
cd ~/myproject                     # any dir; --project defaults to its name
boardctl init                      # optional: --project NAME --namespace NS
boardctl create --id TASK-1 --title "First task"
boardctl stats
```

The first `create` runs against an empty `tasks.jsonl`, so it builds the row
from a built-in default schema (the standard fleet task fields) instead of
mirroring a previous row. If a directory holds a legacy topology-B board (the
header is line 1 of `tasks.jsonl`), `init` refuses — init bootstraps NEW
boards, and that board already exists and is fully writable as-is. Migration
to topology A (splitting line 1 of `tasks.jsonl` into `board.jsonl`) is an
optional modernization, done by hand outside init.

Exit codes: `0` ok (including a help request — see below), `1` validation
failure, `2` usage/board-not-found.

Help and exit codes (BT-041): `boardctl help`, `boardctl --help`, and
`<subcommand> --help` (or `-h`) are **successful usage queries** — the usage
text goes to **stdout** and the exit code is **0**, so a wrapper keying on
exit codes can ask for usage without a red exit. A help request is never a
validation failure (1) or a usage error (2). Genuine usage errors keep their
shape: no arguments, an unknown command, or an unknown flag print usage plus
the `boardctl: ...` error line on **stderr** and exit non-zero (2 for
unknown command, 1 for a bad flag).

`event` requires `--type` (BT-041): there is **no default event type**.
`boardctl event` without `--type` is refused with exit 1 — the error names
the required flag and lists the allowed `event_type` values — and writes
nothing to the append-only `events.jsonl`. (Earlier builds silently appended
an `audit` event in that case.) An explicit `--type` outside the vocabulary
is refused the same way by the write path.

`event --tick N` also rewrites the board header's `ticks_total` counter to
`max(old, N)` — `board.jsonl` line 1 on a topology-A board, line 1 of
`tasks.jsonl` on a legacy topology-B board — and prints a notice to stderr
naming the file and the old -> new value for each actual rewrite. A lower
`--tick` never rewinds the counter (verified against a scratch board: after
`--tick 3`, a following `--tick 2` leaves `ticks_total` at 3).

`--no-tick-write` appends the event row (`tick_number` still carried) but
skips that header rewrite entirely: the board file stays byte-identical and
no notice is printed. The opt-out is per-invocation — the next default
`event --tick` bumps the header again — but while the header lags the event
trail, `doctor`'s drift check FAILS (`header ticks_total 0 < max events
tick_number N — header counter stale or an event tick never completed`,
with the fix hint `boardctl header --set-ticks-total=N`). The default header
bump is the safer choice; `--no-tick-write` is an escape hatch for boards
and tools that manage the header themselves.

### Event flags (DOC-33)

`boardctl event` accepts three flags that shape the appended event row. All
three are optional; when omitted the corresponding field is left empty on the
event row.

- `--task-id ID` — associate this event with a specific task row (sets the
  `task_id` field on the event). Use a fleet-style id (e.g. `BT-042`); the
  CLI does not verify existence, so a typo silently produces an orphan
  reference.
- `--actor NAME` — record who (or what) performed this action (sets the
  `actor` field). Free-form string; convention is `foreman`, `worker`,
  `reviewer`, or a session id.
- `--detail @file` — read the event's `detail` JSON from a file path. The
  file must contain valid JSON; it is parsed and stored verbatim as the
  event's detail envelope. Mutually exclusive with `--detail-text` (passing
  both exits 1). Use `@file` for structured detail larger than a single
  line, or when the detail is produced by another tool.

The inline `--detail-text '...'` form (shown in the examples above) is the
simpler path for short unstructured notes; `--detail @file` is for
structured JSON payloads.

Example combining all three:

```
boardctl -C ~/myproject event --type audit --tick 44 --task-id BT-042 \
    --actor foreman --detail @/tmp/detail.json
```

## Event type vocabulary (DOC-27)

`event --type` is vocabulary-checked: the CLI refuses unknown values with
exit 1 and a `not in vocabulary` error that enumerates the set — the same
20 values below, enforced at the write path (and on `import`) by
`internal/board`'s `EventTypeVocabulary`. There is no free-form escape
hatch for new writes. Legacy free-form `event_type` rows already on a
board are NOT flagged by `validate` — the vocabulary restricts new writes
only. An omitted `--type` is refused too (no default), with the allowed
values in the error message.

The 20 allowed values, grouped by lifecycle stage:

**Board lifecycle** — events about the board file itself:

```
board_bootstrap, board_init, board_migration
```

**Task lifecycle** — a task row's history, from creation to verified
completion:

```
task_added, task_created, task_dispatched, task_started,
task_updated, task_evidence, task_completed, task_verified,
task_type_changed, comment
```

`task_type_changed` is appended by `update <id> --type <slug>`
whenever a row's type changes; its detail carries
`{"old_type","new_type"}`. `comment` is the human-chatter event class
appended by `comment` only (it never bumps `ticks_total`).

**Operational** — board-run bookkeeping that is not tied to one task row:

```
audit, tick, idle, dogfood, spec_created, e2e_verified, worker_dispatched
```

Example:

```
boardctl -C ~/myproject event --type tick --tick 42 --detail-text 'tick 42 summary'
```

`event --type bogus` is refused:

```
boardctl: event type "bogus" not in vocabulary {audit,board_bootstrap,
board_init,board_migration,comment,dogfood,e2e_verified,idle,spec_created,
task_added,task_completed,task_created,task_dispatched,task_evidence,
task_started,task_type_changed,task_updated,task_verified,tick,worker_dispatched} — use one
of the enumerated event_type values
```

## Status vocabulary and read aliases (BT-025)

boardctl WRITES one canonical status vocabulary:

```
pending, in_progress, review, blocked, complete, failed
```

READS additionally accept a fixed alias table (case-insensitive, whitespace
trimmed), because those spellings exist on live fleet boards and validate
would otherwise fail the very boards it exists to check:

```
completed, done, closed             -> complete
todo, open, reopen, reopened        -> pending
in-progress, inprogress             -> in_progress
```

One more non-canonical status is read-tolerated by the OPEN-row logic:
`dispatched` — a scheduler-dispatched row that has not been picked up yet
(live fleet boards carry it). It is NOT writable and NOT an alias —
`validate` still reports it as off-vocabulary — but `list`/`show`/`stats`
pass it through untouched and finding-fingerprint dedupe counts it as an
OPEN row (`internal/board/fingerprint.go`).

An alias status is a WARNING on `validate`/`doctor` naming the canonical
value — e.g. `status "todo" is a read alias for "pending"` — so a board full
of legacy spellings still validates OK while the drift stays visible.
Anything NOT canonical and NOT an alias (`retired`, `wip`,
malformed junk) remains an ERROR: ambiguous statuses need a human decision,
not a silent coercion. (`closed` was originally in that ambiguous bucket and
joined the alias table instead — DF-BOARDCTL-41: every live 'closed' row
observed on a real fleet board carried terminal-success evidence, so it
unambiguously means `complete`.)

Aliases are read-only: every write surface (`create`, `update`, `import`)
still rejects them, and nothing is auto-fixed on read. The sanctioned fix
path is `boardctl update <id> --normalize`, which rewrites that row's
`status` (via the alias table) and `guard_result`/`ci_result` (upper-cased)
to their canonical forms in place — every untouched line stays
byte-identical, it refuses to write anything when a present field cannot be
resolved, it is a no-op ("already canonical") on a clean row, and it never
requires `--force`.

```bash
boardctl -C ~/myproject validate                    # alias rows warn (exit 0)
boardctl -C ~/myproject update FEAT-1 --status done # exit 1 — writes reject aliases
boardctl -C ~/myproject update FEAT-1 --normalize   # status "done" -> "complete"
```

`sweep-status` drives the same policy board-wide on ONE board: it reports every
row whose status is off-vocabulary, splitting them into known-alias rows
(fixable by --normalize) and unknown rows (`duplicate`, `parked`, ... — never
guessed at; they need an explicit `--status` decision). Dry-run by default;
`--apply` canonicalizes ONLY the alias rows through the same normalize
machinery and prints before/after counts; `--json` mirrors the report for
scripting.

```bash
boardctl -C ~/myproject sweep-status                # report only, zero writes
boardctl -C ~/myproject sweep-status --apply        # normalize the alias rows
```

### `--decide`: machine-checkable decisions (REVIEW-BOARDCTL-001)

A fleet census (2026-09-30, ~52 boards) showed every remaining off-vocabulary
row is either a `guard_result`/`ci_result` carrying recoverable prose
(`"PASS 5/5"`, `"PASS (secrets)"`, `"pipeline 1166 SUCCESS all 6 jobs"`,
`"N/A (bash script; ...)"`) or a recycled-id `status: "duplicate"` row the
id-aware dedupe refuses. `--decide` decides exactly those two classes by
rule — everything else keeps needing a human:

- **Result columns, decided by the FIRST TOKEN** (upper-cased, surrounding
  punctuation stripped): `PASS|OK -> PASS`, `FAIL|ERROR -> FAIL`,
  `GREEN -> GREEN`, `RED -> RED`. `"PASS 5/5" -> PASS`.
- **Anywhere in the value**: a standalone `SKIP`, or the literal token
  `N/A` (the check does not apply) `-> SKIP`.
- **Standalone `SUCCESS` with no first-token match**: `-> GREEN` in
  `ci_result`, `-> PASS` in `guard_result`. Standalone `OK` with no
  first-token match: `-> PASS`.
- **NEVER decided**: `PENDING` (the check has not run — SKIP would be a
  lie), any value naming both `PASS` and `FAIL` (ambiguous prose), and
  anything the rules do not match. These stay explicit decisions.
- **`status: "duplicate"` with an EARLIER same-id twin** is closed through
  the DF-BOARDCTL-10 id-dupe path: `status=complete`, `superseded_by` set
  to the kept row's id, `worker_summary` naming the kept line, and one
  `audit` event quoting the closed row's original title/reasoning/status
  verbatim. A `duplicate` with NO earlier twin stays explicit. Every other
  unknown status (`parked`, `retired`, ...) is never guessed at.

`--decide` alone is still a dry-run (report only). `--decide --apply`
writes the decided values and closes — nothing else. The decision table is
printed by `boardctl sweep-status --help`. Write-path vocabulary enforcement
is unchanged: writers still reject every off-vocabulary value (BT-007);
`--decide` only writes values the rules have already reduced to canonical
members.

```bash
boardctl -C ~/myproject sweep-status --decide          # report the decisions, zero writes
boardctl -C ~/myproject sweep-status --decide --apply  # write decided values + duplicate closes
```

### `normalize-statuses`: the alias table board-wide, one atomic pass (BT-081)

`update <id> --normalize` repairs one row at a time; `normalize-statuses`
applies the same read-alias table (BT-025, above) to EVERY task row on ONE
resolved board. Dry-run is the default and writes nothing; `--apply`
rewrites `tasks.jsonl` in a single guarded atomic pass. The command touches
ONLY the `status` spelling — known aliases, matched case-insensitively and
whitespace-trimmed (`done` -> `complete`, `TODO` -> `pending`). Rows whose
status is unknown (`parked`, `retired`, ...) or absent are counted and
REFUSED with the explicit decision needed — never guessed, never written,
and they do not block the alias rows around them. `dispatched`, which
`list`/`show`/`stats` read-tolerate, is NOT an alias: this command reports
it as unknown and refuses it too. Refused rows are findings, not failures —
exit stays 0 in both modes (only an unparseable line fails the run: exit 1,
file and 1-based line named, nothing written in either mode).

The apply is byte-audited: every untouched line is verified byte-identical
before the write (the write aborts as an internal error if that could ever
be violated), and on standard rows only the status value token moves.
`events.jsonl` is never touched and no audit event is appended — a spelling
repair is not a state transition. One resolved repository-local board only:
the resolver follows `-C` (repo root, `.coding-hermes`, or the board dir —
exit 2 with the usual resolution diagnostics when no board is found, and a
`tasks.jsonl`-only dir is refused with "events.jsonl is missing") and never
discovers or writes sibling repositories. Fleet-wide apply and
canonical-set policy changes remain owner-gated.

```bash
boardctl -C ~/myproject normalize-statuses
# board: /home/me/myproject/.coding-hermes/board/tasks.jsonl
# rows: 9 | aliases: 4 | unknown: 2 | missing: 1 | changed: 4
#   line 3  DOC42-2: normalize: status "done" -> "complete"
#   line 6  DOC42-5: refused: status is unknown; set an explicit canonical status
#   line 9  DOC42-6: refused: status is missing; set an explicit canonical status
# DRY-RUN — no files written (pass --apply to normalize known aliases)
boardctl -C ~/myproject normalize-statuses --json   # same census as JSON
boardctl -C ~/myproject normalize-statuses --apply  # canonicalize the alias rows, one atomic pass
```

`--json` mirrors the census for scripting: `rows`, `alias_count`,
`unknown_count`, `missing_count`, `changed` (the rows --apply rewrites —
dry-run reports the would-be count), the `normalized` rows (each carrying
its `canonical` target, and `"applied": true` once really written), the
`refused` rows, and `dry_run`/`applied`.

Choosing among the fix paths:

- `update <id> --normalize` — one known row, in place; also upper-cases
  that row's `guard_result`/`ci_result` spellings.
- `normalize-statuses` — every alias status on the board at once, status
  spelling only, one atomic write.
- `sweep-status` — the wider census: it also classifies off-vocabulary
  `guard_result`/`ci_result` prose (BT-066), offers `--decide` for the
  machine-checkable decisions (including the duplicate-status close), and
  degrades on torn lines with `--skip-bad-lines`; its per-row apply writes
  skip-and-report instead of one atomic pass.
- `normalize-board` — NOT a status command: it repairs drifted row SHAPES
  (key aliases, string `depends_on`) and merely includes alias statuses
  among its mechanical repairs. Unlike `normalize-statuses`, its dry-run
  stages `tasks.normalized.jsonl` for review; `normalize-statuses` writes
  nothing at all until `--apply`.

## normalize-board — drifted row SHAPES, board-wide (DF-BOARDCTL-36)

Boards also drift OUTSIDE the canon in ways `sweep-status` never looks at:
key aliases (`acceptance` for `acceptance_criteria`), `depends_on` values
stored as STRINGS (`"[]"`, `""`, `'["GAP-1","GAP-2"]'`, one bare id), and
alias statuses. The measured case: a 377-row board with 83 distinct keys,
38 null statuses, 27 string-valued `depends_on`, and 158 rows with no
`created_at` — the report parser excluded most of it from time metrics.
`normalize-board` is the board-wide twin of `update --normalize`: one
classified pass over every row, every MECHANICAL repair applied together,
every ambiguous row refused and reported.

Mechanical repairs (applied together on `--apply`):

- **key aliases** -> canonical keys via the BT-056 table (`why` ->
  `reasoning`, `acceptance` -> `acceptance_criteria`, ...). The value bytes
  move untouched with the rename.
- **depends_on** -> array, from a string value, when the conversion is
  unambiguous: `"[]"` and `""` -> `[]`, `'["A","B"]'` -> the real array,
  one bare fleet-shaped id (`"GAP-077"`) -> `["GAP-077"]`.
- **status** -> the canonical form of a known read alias (`open` ->
  `pending`, `done` -> `complete`).

Refused rows are reported, never mutated, and never block the repairs on
other rows: an alias whose canonical key the row already carries, TWO
aliases of the same canonical key on one row (two values, one slot), an
unconvertible `depends_on` shape (number, object, boolean, prose, or a
malformed string), and a status that is absent, null, or unknown. Rows
without a parseable `created_at` are counted and reported — the repair
NEVER fabricates a birth timestamp (the report parser, not the repair,
owns that gap).

Dry-run by default: nothing on the board is written; the would-be bytes
are staged at `<boarddir>/tasks.normalized.jsonl` for review (diff it
before trusting the report). `--apply` rewrites `tasks.jsonl` in ONE
guarded atomic pass — all repairs or nothing, untouched lines
byte-identical, no audit event (spelling/shape repair, not a state
transition). Exit stays 0 in both modes: the report is the product,
`validate` owns exit semantics.

### Unparseable lines: fail-closed, with the remedy on the refusal (DF-BOARDCTL-46)

`normalize-board` repairs ROW SHAPES; it is not a salvage tool, and it takes
no `--skip-bad-lines`. If any line of `tasks.jsonl` cannot be parsed — a
truncated line, a JSON object fused into another, a row with a duplicate key
— the command REFUSES: it names the file and the 1-based line number, writes
nothing in either mode (no `tasks.jsonl`, no `tasks.normalized.jsonl`), and
exits 1. That refusal prints the remedy inline, in order:

```bash
boardctl -C ~/myproject normalize-board
# boardctl: .../board/tasks.jsonl: line 214: duplicate key "status" in row
#   — remedy: run 'boardctl validate --repair' (salvages every parseable row
#   into tasks.rewritten.jsonl), review tasks.rewritten.jsonl, swap the
#   reviewed file into tasks.jsonl, then re-run 'boardctl normalize-board'
```

`validate --repair` is the ONLY sanctioned way back to a readable board: it
writes the salvageable rows to `tasks.rewritten.jsonl` and never touches
`tasks.jsonl`, so the swap is a deliberate manual step you review first (see
the damaged-board salvage procedure under `render`/`validate` above).
Repairing a board you could not fully read would mean rewriting rows whose
neighbours you never classified — the degraded write this command refuses to
perform.

**Board resolution prerequisite for `--apply`:** `normalize-board`
(dry-run and `--apply` alike) resolves a board by looking for two files
in the board directory: `tasks.jsonl` (the task rows) and
`events.jsonl` (the event trail). If the dir contains only
`tasks.jsonl` the command exits 2:

```
exit 2: no JSONL foreman board found: ... (a tasks.jsonl-only board:
events.jsonl is missing)
```

`board.jsonl` (the topology-A header) is optional: boards that omit it
use topology B (header on line 1 of `tasks.jsonl`) and are fully
repairable — they just need an empty `events.jsonl` so the resolver can
confirm the directory is a complete board.

```bash
boardctl -C ~/myproject normalize-board               # classify + stage, zero board writes
boardctl -C ~/myproject normalize-board --json        # machine-readable census
boardctl -C ~/myproject normalize-board --apply       # rewrite tasks.jsonl, one atomic pass
```

### `--repair-events`: descending event ids (DF-BOARDCTL-38)

The row repairs above touch ONLY `tasks.jsonl`. The task trail is a separate
file — `events.jsonl` — and it drifts in its own way: `validate` errors on an
event id that descends below an earlier id (event ids must ascend; gaps are
tolerated). `normalize-board --repair-events` extends the same command with a
mechanical fix for exactly that: it renumbers each descending id to
`running max + 1` (restoring ascending order) and leaves every other field on
the event untouched — literally, byte for byte: only the digits of the `id`
value token are replaced, so key order, the spacing around separators, runs of
spaces inside string values, JSON string escaping, and integers above 2^53
(`9007199254740993` stays itself) all survive the rewrite verbatim
(DF-BOARDCTL-44). Legacy events with a missing or non-numeric id are
skipped (reported as non-numeric), and duplicate ids are warned about but
never rewritten (benign legacy duplicates exist on live boards).

Like the row pass, `--repair-events` is a dry-run by default: no file is
written, and the would-be bytes are staged at
`<boarddir>/events.jsonl.renumbered.jsonl` for review. Pass `--apply` (alone
or with the row repairs) to replace `events.jsonl` atomically — same-directory
temp file + rename, so an interrupted run leaves the previous trail intact
rather than truncating it — under the same guarded write path, and the guard
covers the whole read/classify/rewrite window: an `event` appended while the
repair runs queues behind it and survives (DF-BOARDCTL-49). The report says
`DRY-RUN — no file written (pass --apply to rewrite events.jsonl)` until
then. Keep the two arms distinct in your head: the row-shape pass repairs TASK
rows in `tasks.jsonl` (keys, `depends_on` shapes, alias statuses);
`--repair-events` repairs the EVENT id sequence in `events.jsonl` — different
file, different defect, and the event pass runs only when the flag is present.

```bash
boardctl -C ~/myproject normalize-board --repair-events             # report event-id drift, no writes
boardctl -C ~/myproject normalize-board --repair-events --apply     # rewrite events.jsonl, ids ascending
```

## Title-priority cross-check (BT-060)

Fleet rows are titled by hand — `[P1] real title` — and later re-priorities
leave the token stale. `validate` warns when a row's title carries a
`P0`–`P5` token that disagrees with the row's `priority` field (warn
severity, exit 0; the priority FIELD wins for what the row means). The
warning names the row, the conflicting token, and both repair paths:

```bash
# tasks.jsonl: {"id":"FEAT-1","title":"[P1] real title",...,"priority":"P2"}
boardctl -C ~/myproject validate
# ... title carries "P1" but priority is "P2" — the priority field wins;
#     rewrite the title with 'boardctl update FEAT-1 --title' or the
#     priority with 'boardctl update FEAT-1 --priority' ...
```

The same BT-060 change adds `--title` to `update` (create always had it), so
the title fix no longer requires hand-editing tasks.jsonl: `boardctl update
<id> --title "New title"` rewrites the row in place, appends the
`task_updated` event, and leaves every other row byte-identical. Titles with
no Pn token never produce a finding, and out-of-vocabulary tokens (`P9`)
belong to the priority-vocabulary check, not this one. (BT-070 extended the
in-vocabulary span to P0..P5, so `[P4]` title tokens are drift-checked
again.)

## Paperwork-lane priority default (BT-071)

A board's **lane** is its identity: the header's `project` (else
`namespace`, else the board dir's parent directory — the same name the
scheduler uses for lanes). `create` keys one default on that name's lane
class — the last hyphen-separated segment:

| lane ends in | default `--priority` |
|---|---|
| `-review` | **P4** |
| `-docs` / `-readme` | **P5** |
| anything else (primary, `-qa`, `-pm`, `-sync`, …) | P2 (unchanged) |

The paperwork satellites (docs, readme, review) write reports, not code —
real work, but never more urgent than the build/QA/PM rows — so their rows
default BELOW the operational satellites and sort to the end of every board
view and the scheduler's pick order. The rule is a suffix rule on the lane
class, not a per-repo or per-name list, and it matches how the scheduler
derives lane classes.

Boundaries:

- An explicit `--priority` always wins — the default applies only when the
  flag is omitted. `boardctl create --priority P2` on a `-docs` lane files
  at P2.
- `-pm` and `-sync` do **NOT** count as paperwork: they are operational
  satellites (dispatch/coordination and board sync), not report-writing.
  They keep the P2 default.
- The default is for NEW writes only. It lives in create's priority
  resolution — `update` never invents a priority, and existing rows are
  never mass-rewritten by this rule.

```bash
# lane "my-project-docs" (header project) — no --priority:
boardctl -C ~/my-project-docs create --id DOCS-7 --title "Rewrite quickstart"
# → row lands at P5
# lane "my-project-review" — no --priority → P4
# lane "my-project-qa"     — no --priority → P2 (non-paperwork, unchanged)
```

## Task id format

Task ids are machine keys — downstream fleet tooling (task-router chains,
board-scan dedupe) parses and groups by id, so `create` and `update` enforce
the fleet id format at write time:

```
^[A-Z][A-Z0-9]+(-[A-Z0-9]+)+$     e.g. BT-023, QA-BOARDCTL-001, NEVER-DONE
```

An id is an uppercase prefix, optionally followed by digits, plus at least
one hyphenated segment. Ids like `"bad id!"`, `bt-023`, or single-segment
`TODO` are rejected with exit 1. `--force` (on both `create` and `update`)
is the escape hatch: it writes a non-conforming id anyway. `update --force`
exists so legacy junk rows already on a board stay updatable.

`validate` stays silent about ids already on a board (legacy boards must not
newly fail validation); `doctor` itemizes each non-conforming id as a
warning with its `tasks.jsonl` line number — never an error.

```bash
boardctl -C ~/myproject create --id "bad id!" --title x          # exit 1
boardctl -C ~/myproject create --id "bad id!" --title x --force  # written
boardctl -C ~/myproject doctor    # ... task id "bad id!" does not match ... (warn)
```

## Finding fingerprints (SG-126)

QA and dogfood lanes used to re-file the same finding 3-8x: a fresh id against
a recycled title, so every `create` succeeded and the board grew while the real
finding count stayed flat. Board rows now carry a **finding fingerprint** — a
SHA-256 over the normalized `title` + `reasoning` (lowercased, leading
`QA-<PROJ>-N`/`DF-<PROJ>-N`/`DOGFOOD-<PROJ>-N` prefix stripped, whitespace
collapsed, trailing `(recurrence N)` / `(Nth)` / `[run-id-N]` stripped).

The digest lives INSIDE the existing `detail` field — no new column, no
migration — with the original prose preserved:

```json
"detail": {"fingerprint":"9f2c…","evidence":[{"run_id":"qa-…","tree_fp":"<64 hex GitReins tree digest>","artifacts":[".gitreins/history/.../verdict.json"],"ts":"…"}],"text":"original prose"}
```

`fingerprint` and `tree_fp` are different identities. `fingerprint` answers “is this the same finding?” and is computed from normalized title and reasoning for dedupe. `tree_fp` answers “which exact source tree was this evidence run against?” and is supplied by GitReins. A tree digest is accepted only when it is exactly 64 hexadecimal characters; malformed prose is rejected before the row or event is written. Artifacts are optional repeatable pointers to the evidence files.

```bash
boardctl -C ~/myproject create --id QA-X-9 --title "…" --reasoning "…" \
  --evidence-run-id run-qa-1 \
  --evidence-fingerprint 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef \
  --evidence-artifact .gitreins/history/2026-10-28/run/verdict.json
boardctl -C ~/myproject event --type task_evidence --task-id QA-X-3 \
  --evidence-fingerprint 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef \
  --evidence-artifact reports/qa.txt
```

`create` refuses a row whose fingerprint is already OPEN, prints

```
DUPLICATE-SUPPRESSED: <existing-id> matches fingerprint <hex>
```

on stderr and records the re-detection as a `task_evidence` event on the
existing row — the board gains an audit line, never another row. The exit
code is **2**, and that is a rule a lane dispatcher can branch on, not a
one-off:

```
exit 0  success (create accepted)
exit 1  plain failure (validation, duplicate task id, runtime errors)
exit 2  duplicate-suppressed re-detection: DUPLICATE-SUPPRESSED on stderr
        plus a task_evidence event on the existing row (2 doubles as the
        usage/board-not-found code used elsewhere)
```

Evidence the EXISTING row with `boardctl update <id> --evidence-run-id` — the
flag is accepted on BOTH `create` and `update` (it stamps
`detail.evidence[].run_id`). Since TR-251, `update --status complete` REQUIRES
`--evidence-run-id`: a completion without a bound evidence run is refused with
exit 1 naming the missing flag, and `doctor` reports the historic backlog as
`verified_complete_share` plus the itemized complete rows lacking a run:

```bash
boardctl -C ~/myproject update QA-X-3 --summary "re-detected on run qa-1"     # evidence on an existing row
boardctl -C ~/myproject create --id QA-X-9 --title "…" --evidence-run-id qa-1 # new filing only
boardctl -C ~/myproject update QA-X-3 --status complete --evidence-run-id qa-2 # REQUIRED for completions (TR-251)
```

The remedy for a board that predates the gate is
`boardctl evidence baseline --record`. It writes the board's CURRENT
completion debt to `<board dir>/evidence-baseline.json` — one entry per
complete row whose `commit_hash` cannot prove a product change (missing,
unresolvable, or a commit touching only bookkeeping paths such as
`.coding-hermes/`, `.gitreins/`, `prompts/`) — and switches the board to
FAIL-on-new-debt mode. From then on a completion that would ADD an entry is
REFUSED (exit 1, nothing written) unless it names a real product commit,
binds an evidence run, or the write deliberately passes `--record-debt`
(which appends the id to the baseline and prints the same WARN). Run it once,
when a board with history adopts the gate, so today's debt is frozen by
row id; the census is re-read atomically and it refuses to rewrite a foreign
`evidence-baseline.json` (e.g. the board-evidence-audit reader schema).

```bash
boardctl -C ~/myproject evidence baseline --record
# completion evidence baseline recorded: <N> debt entries
```

`verified_complete_share` above stays a separate census: it measures complete
rows that carry an evidence RUN, not rows whose commit proves a product
change. A pre-baseline completion of unproven debt still succeeds — it prints
the WARN and is recorded; after the baseline the same write is refused.

The completion itself is audited in the event trail (BT-105): `update --status
complete --evidence-run-id <run>` appends a `task_completed` event whose detail
carries the bound run id — `{"status":"complete","evidence_run_id":"<run>"}` —
so a closed row resolves from tracked events alone, without depending on the
git-untracked `.gitreins/` tree for the id the gate validated. Completions
without a bound run keep the status-only detail, and `task_updated` events
never carry the key.

Which form to pass: `--evidence-run-id` must be the on-disk history DIRECTORY
name under `.gitreins/history/<date>/` — the gate resolves the id by walking
those directories and reading the run's `verdict.json`. Do NOT pass the verdict
id a gitreins judge prints: `Verdict saved <id>` mints a different identity
than the on-disk history directory (measured 2026-11-20: the judge printed
verdict id `78678d11` while the history directory on disk was `cb6d2dd2`), and
a verdict id will not resolve.

#### Retrying a closeout

A second identical `update --status complete` exits 0, leaves the row unchanged,
and appends no second `task_completed` event. To repair a closed row, omit
`--status`, for example `boardctl update <id> --evidence-run-id <run>`. A retry
can also apply supplied field changes. `--force` is not needed for retries and
does not create another completion event; on update it permits non-conforming IDs.

#### Re-pointing a closed row for a re-judge (DF-DIGEST-068)

When a follow-up commit lands on main AFTER a row closes, the row's
`commit_hash` no longer matches the tip a Tier-2 judge grades, and the plain
paths cannot fix it (a duplicate `--status complete` is collapsed, and
`--commit-hash` on the closed row is not the completion door).
`boardctl update <id> --repoint-commit <full-sha>` is the sanctioned re-point:
it is allowed ONLY on completed rows (status complete AND a `task_completed`
event on the row), validates the sha with the same format + resolvability
gate the completion path uses (a full 40/64-hex id that resolves in this
repository), REPLACES the row's `commit_hash`, and APPENDS a `foreman_note`
disclosure recording `old -> new` so the original product sha stays visible
in the row. It emits NO event (never a second `task_completed`) and is
refused — with nothing written — on any non-complete row, on a symbolic or
abbreviated or unresolvable sha, on a same-sha re-point, and in combination
with `--status` or `--commit-hash`. The re-judge itself then runs in gitreins
(`gitreins task complete <id>` grades the re-pointed tree).

`--force` files a deliberate
variant (still fingerprinted, so a later accidental re-file is caught). Rows
written before this rule have no fingerprint and are grandfathered: still open
and visible, they simply never match an incoming filing. An open row is
`pending`, `in_progress`, `dispatched`, `blocked`, or `review` — anything else
never suppresses a create.

Existing duplicate groups are collapsed by the one-shot backfill, which is
**dry-run by default**, runs on exactly ONE board (`--board-dir` is required —
there is no fleet sweep), and refuses a board whose lane is not in `--lanes`:

```bash
dedupe-board --board-dir ~/myproject            # report only, zero writes
dedupe-board --board-dir ~/myproject --apply    # collapse the groups
```

**Recycled-id repair (`--by-id`)**: live boards also carry many DISTINCT
findings filed under ONE recycled task id (e.g. six `QA-ASCE-1` rows, each a
different finding: header-frozen, spawn-pool exhausted, port-range exhausted
x2, bunker-dropped). The fingerprint mode correctly refuses to collapse them
(their fingerprints differ). Use `--by-id` to repair this hygiene:

```bash
dedupe-board --board-dir ~/asce --by-id              # dry-run: show groups
dedupe-board --board-dir ~/asce --by-id --apply      # close later lines
dedupe-board --board-dir ~/asce --by-id --json       # machine-readable report
```

`--by-id` keeps the EARLIEST line per id, closes each later line as
`superseded-by-earliest` (status=complete, worker_summary naming the kept
line), and preserves the closed line's original title+reasoning in an audit
event. Already-terminal later lines (complete/failed) are left untouched.
`--json` emits the report as JSON (only supported with `--by-id`).
`validate` reads a closed line's `superseded_by` as RESOLVED: it reports the
duplicate as a warning (exit 0) instead of the plain-duplicate error, so a
repaired board validates clean.

**Fresh-id rule**: a lane must ALWAYS mint a fresh task id for a new finding.
An id-recycled filing — a new finding under an old key — is never a
re-observation of the same task; `--by-id` repairs boards where lanes re-used
a cycle number instead of advancing the id.

`import --renumber` (BT-022) applies the same "never lose a finding" idea to
round-tripped exports: when an imported row shares an id with an existing row
but its content differs, plain `import` skips it, while
`boardctl import export.json --renumber` appends it under the next free
fleet-style id (same prefix, same digit width — `BT-022` arriving onto a board
that already has `BT-022` lands as `BT-023`) instead of dropping it. Preview
the renumber plan with `--dry-run --renumber` before applying.

`dedupe-board` is **source-only** — it is a second entrypoint, not a release
asset (every published asset is the `boardctl` CLI). Install it from the module:

```bash
go install github.com/coding-hermes/boardctl/cmd/dedupe-board@latest
```

Per group (≥ 2 open rows sharing a fingerprint) it keeps the earliest row, closes
the rest with `worker_summary="merged into <kept>: dedupe backfill <date>"`,
carries the merged evidence onto the kept row, and writes one `audit` event.
Full rules: [`docs/board-fingerprint-rules.md`](docs/board-fingerprint-rules.md).

## Worktree, branch and session fields

A task row carries WHERE the work happened and WHICH agent runs worked it.
Both `create` and `update` accept three first-class fields for that:

| Flag | Row field | Type | Meaning |
|------|-----------|------|---------|
| `--worktree PATH` | `worktree` | string | absolute path of the git worktree the task is built in |
| `--branch NAME` | `branch` | string | that worktree's git branch, e.g. `wt/cht-031` |
| `--session ID` | `sessions` | array of strings | Hermes session id(s) that worked the row — repeatable |

This completion needs its own evidence run too (TR-251 — see "Completing a
task: the evidence run is a real directory" above), so create `qa-run-2`
for `FEAT-2` first. Like the earlier setup fence, this one is not boardctl:

```bash
cd ~/myproject
mkdir -p .gitreins/history/$(date +%F)/qa-run-2
cat > .gitreins/history/$(date +%F)/qa-run-2/verdict.json <<EOF
{"task_id":"FEAT-2","commit":"$(git rev-parse HEAD)","passed":true}
EOF
```

```bash
boardctl -C ~/myproject create --id FEAT-2 --title "Add caching" \
    --worktree /home/me/wt/ft-2 --branch wt/ft-2 \
    --session 2f8c41a0 --session 91ab77c2
boardctl -C ~/myproject update FEAT-2 --status complete \
    --worktree /home/me/wt/ft-2 --branch wt/ft-2 --session 91ab77c2 --evidence-run-id qa-run-2
```

> **Since v0.1.11: plural association flags.** On top of the three fields
> documented here, `create`/`update` also accept repeatable
> `--pull-request PR`, `--assoc-branch B` and `--assoc-worktree PATH`
> flags (BT-077) that merge elements into `pull_requests`/`branches`/
> `worktrees` arrays on the row. See `boardctl create --help` for usage.

Rules that hold on both commands:

- **Absent is valid.** A flag that was not passed writes NO key — never an
  empty string and never an empty array. Work done in the main checkout simply
  carries no `worktree`/`branch`; a row whose runs were never recorded carries
  no `sessions` array. Nothing is inferred from the environment.
- **Appended key order, byte preservation.** A newly set field is APPENDED at
  the end of the target row's key order; existing keys keep their order and
  their verbatim value bytes, and every other line of `tasks.jsonl` stays
  byte-identical (the usual surgery contract, enforced by assertion before the
  write).
- **`sessions` is an ARRAY, replaced wholesale.** `--session A` writes
  `["A"]`; `--session A --session B` writes `["A","B"]` in the order given.
  Setting it REPLACES the row's whole list — the array is never merged
  element-wise, so the row reflects the run(s) recorded last instead of
  accumulating stale ids. `--session=ID` works too, and the flags parse in any
  order (before or after the task id).
- **The board's own style wins.** The array and strings are encoded through the
  same serializer every other field uses, so a compact board stays compact and
  a spaced board stays spaced.
- **`--normalize` refuses them.** `--worktree`, `--branch` and `--session` are
  change flags: `update` needs at least one change flag (or `--normalize`), and
  `--normalize` rejects a combination with any of the three — a usage error
  with nothing written, like its existing change-flag siblings.

No other command needed changing: `validate`, `doctor`, `stats`, `render`,
`list`, `show` tolerate unknown keys (the fields never produce a finding), and
`import` copies exported rows verbatim, so the three fields round-trip with the
row.

### The deferred flag (BT-076)

> **Since v0.1.11.** The `--deferred` flag is in the published v0.1.11
> binary (v0.1.10 rejected it with "flag provided but not defined").

A task row may carry a first-class boolean `deferred` field, distinct from
`blocked` and `complete`: deferral is "the owner parked this on purpose", not
"something is wrong" (blocked) and not "this is done" (complete). A deferral
must name its blocker (DEFER-EVIDENCE): `--deferred` on `create`, and
`--deferred true` on `update`, are REFUSED (exit 1, nothing written) unless
`--defer-reason` is supplied — a deferral without a named blocker is a phantom
row. `--defer-review-by DATE` optionally carries the re-triage date the row
should be picked back up (conventionally an ISO date such as `2026-12-01`;
the write path does not validate the format, so the date is only as good as
the filing lane's discipline — the flags exist so a parked row says WHAT it
is waiting on and WHEN to look again). Write it with
`boardctl create --deferred --defer-reason R` or
`boardctl update <id> --deferred true --defer-reason R` (any
`strconv.ParseBool` spelling is accepted for the value; a non-boolean value
is a usage error with nothing written). A row that already carries a reason
can be re-deferred without retyping it: `update <id> --deferred true` alone
reuses the stored reason. On `update` the two audit flags are also accepted
WITHOUT flipping the row (`update <id> --defer-reason R` stamps the field on
an actionable row); `validate` warns when a NON-deferred row carries
`defer_reason`/`defer_review_by`, so stale reasons stay visible instead of
reading as a deferral. The same nil-untouched discipline as the worktree
fields applies: an omitted flag never creates or changes the key — a row
without `deferred` is not deferred.
An explicit `--deferred false` un-defers by REMOVING `deferred` together with
both audit keys `defer_reason` and `defer_review_by` (DF-BOARDCTL-29 +
DEFER-EVIDENCE): the un-deferred row is byte-identical to a never-deferred
one apart from `updated_at`, and `--deferred false` on a row without the key
is an idempotent no-op (no rewrite, nothing reported as changed).

Deferred rows stay **searchable and retained**: `list`, `show`, `render`, and
`import` return and round-trip them like any other row. What changes is
reporting — `stats` counts them in a **separate `deferred` line** (and a
`deferred` key in `--json`) and **excludes them from the actionable/pending
tally** (`actionable: N`), so a board whose only open row is deferred does not
read as having pending work. Deferred rows still count in `total` and keep
their status in the by-status tally (a deferred `pending` row is still counted
under `pending` there). `validate` warns (never fails) on a hand-edited
non-boolean `deferred` value, which reads as not deferred.

```bash
boardctl -C ~/myproject create --id FEAT-3 --title "Maybe later" \
    --deferred --defer-reason "owner-gated: budget ruling" \
    --defer-review-by 2026-12-01   # (since v0.1.11)
boardctl -C ~/myproject update FEAT-3 --deferred false   # un-defer: removes deferred + both audit keys (since v0.1.11)
boardctl -C ~/myproject stats    # total, actionable, deferred: separate lines
```

### Initiatives — scoping work into scoopable programmes

A board is one **project**. An **initiative** is the sub-program inside it that
several rows belong to: `lane-hooks`, `xml-spec-graph`, `remote-dispatch`. Rows
carry it as a first-class `initiative` key, so "give me everything in this
initiative" is a query instead of a title grep — the thing that was previously
impossible, because the only grouping a caller could express was the id prefix,
and `SCHED-GAP-16964` + `SCHED-GAP-1718` being the same programme was knowledge
that lived only in a human's head.

```bash
boardctl -C ~/proj create --id FEAT-9 --title "arm the leg" --initiative lane-hooks
boardctl -C ~/proj update FEAT-9 --initiative lane-hooks     # scope an existing row
boardctl -C ~/proj update FEAT-9 --clear-initiative          # unscope it again
boardctl -C ~/proj list --initiative lane-hooks --json       # SCOOP: this programme's rows
boardctl -C ~/proj initiatives                               # discover: what initiatives exist?
boardctl -C ~/proj initiatives --json --status pending       # ones with work left
```

**The slug rule is enforced at the write surface**, because a filter that
silently matches nothing is indistinguishable from "no work left" — the most
expensive way to be wrong. Values must be lowercase letters, digits and single
hyphens (`^[a-z0-9]+(-[a-z0-9]+)*$`, max 64). `Lane-Hooks`, `lane_hooks`,
`lane hooks`, `-lane`, `lane-` and `lane--hooks` are all refused with the reason
and a suggested spelling.

**Absence is not a value.** A row with no `initiative` key is *unscoped*, it is
never bucketed under `""`, and it never matches a non-empty `--initiative`
filter. `--clear-initiative` **removes** the key (it does not write an empty
string), so an unscoped row is byte-identical to one that was never scoped
apart from `updated_at`. Passing `--initiative` and `--clear-initiative`
together is a usage error rather than a precedence rule.

`initiatives` rolls up per initiative: `total`, `actionable`, `deferred`, and
the by-status counts. `actionable` excludes `complete`, `failed` and deferred
rows (the same rule `stats` uses), so an initiative whose whole remainder is
deferred correctly reports nothing to scoop. Ordering is total-descending then
slug, so the biggest programmes come first and the output diffs cleanly.

Comparison is case-insensitive on read (a row written a year ago as
`Lane-Hooks` still matches `--initiative lane-hooks`) while writes are
normalised to lowercase so the stored key stays byte-stable.

#### Rolling up across an umbrella repo (BT-093)

A programme that spans repos lives on SEVERAL boards. Aimed at an umbrella
repo (see [Umbrella repos](#umbrella-repos--a-unified-view-over-linked-child-boards-bt-078)),
`initiatives --umbrella` rolls up the totals over this repo's OWN board
plus every child board reachable through the `.coding-hermes/links/` view —
one bucket per initiative slug (the slug is the cross-board identity), each
bucket carrying `total`/`actionable`/`deferred`/`by_status` AND a per-repo
breakdown (`repo` → `total`/`actionable`/`deferred`) named by the same repo
qualifiers the umbrella commands use.

```bash
boardctl -C ~/myproduct initiatives --umbrella
# one line per initiative, repos listed:
# lane-hooks  3  2  1  pending=2 in_progress=1  auth=2 billing=1
boardctl -C ~/myproduct initiatives --umbrella --json
# initiatives[] with repos[] = {repo, total, actionable, deferred, by_status}
boardctl -C ~/myproduct initiatives --umbrella --json --status pending
```

Counting rules match the single-board rollup exactly: `deferred` is
excluded from `actionable`, `complete`/`failed` rows are not actionable,
and unscoped rows (no `initiative` key) are never bucketed on any board.
Ordering is the same — total-descending then slug — and each repo entry is
sorted by its qualifier. A child board that fails to read is reported as a
named ERROR finding on stderr and its rows are ABSENT from the totals while
the healthy boards still aggregate; the command exits 1, so degraded output
never reads as clean success (the fail-closed discipline `umbrella --stats`
ships). `--skip-bad-lines` arms the tolerant read on every board in the
view and the SKIPPED-LINES block rides stderr. Plain `initiatives` is
unchanged: it still rolls up exactly one board.

### Cross-repository initiative refs (BT-092)

An initiative slug groups rows on one board. `initiative_refs` adds ordered locations in sibling repositories using `REPO:PATH#ANCHOR`; REPO, PATH, and ANCHOR are validated before a write.

```bash
boardctl -C ~/proj create --id FEAT-10 --title "cross-repo work" \
  --initiative initiative-tracking \
  --initiative-ref code-factory:internal/board#TaskFilter \
  --initiative-ref hermes-dagger:docs/design.md#Acceptance
boardctl -C ~/proj update FEAT-10 --initiative-ref code-factory:internal/board#TaskFilter
boardctl -C ~/proj update FEAT-10 --clear-initiative-refs
boardctl -C ~/proj list --initiative-ref-repo code-factory --json
boardctl -C ~/proj show FEAT-10
```

`--initiative-ref` is repeatable and preserves order. Omit it to leave the key untouched; `--clear-initiative-refs` removes `initiative_refs` entirely. Invalid repository, path, or anchor input is refused with nothing written. `validate` warns on malformed hand-edited refs.

### Association fields (BT-077)

Task rows can carry three plural association arrays: `pull_requests`,
`branches`, and `worktrees`. Write them with three repeatable flags on
`create` and `update` alike — `--pull-request PR` (a bare PR number
`123` or a GitHub PR URL `https://github.com/owner/repo/pull/123`),
`--assoc-branch B` (a branch name) and `--assoc-worktree PATH` (a
worktree path, stored verbatim; must be non-empty).

- **One dimension per invocation.** A single invocation fills at most
  ONE of the three dimensions. Mixing flags from two dimensions is a
  usage error with nothing written: `--pull-request/--assoc-branch/--assoc-worktree
  apply one dimension per invocation — run a second update for the next
  dimension`. Repeat the SAME flag to add several elements in one go.
- **Merge, never overwrite.** On `update` each element MERGES into its
  dimension's array: elements already on the row survive (a repeated
  element already present is an idempotent no-op reporting no change),
  the other two dimensions survive untouched, and the singular
  `worktree`/`branch` fields are never touched. `create` appends the
  same way onto the fresh row.
- **Malformed values fail with nothing written.** A non-GitHub PR URL,
  a non-positive PR number, or an empty branch/worktree value fails the
  whole update — the error names the dimension and the offending value,
  and the row is unchanged.
- **PR normalization.** A bare number stores `{"number": N}`; a URL
  stores `{"number": N, "url": "..."}`. Branch and worktree elements
  are stored as plain strings.

```bash
# one dimension per invocation — a second update for the next dimension
boardctl -C ~/myproject update FEAT-3 --pull-request 42 --pull-request 43   # (since v0.1.11)
boardctl -C ~/myproject update FEAT-3 --assoc-branch wt/fix-a --assoc-branch wt/fix-b   # (since v0.1.11)
boardctl -C ~/myproject update FEAT-3 --assoc-worktree ~/worktrees/fix-a   # (since v0.1.11)
boardctl -C ~/myproject show FEAT-3   # pull_requests / branches / worktrees arrays on the row
```

## Acceptance criteria (DF-BOARDCTL-50)

`acceptance_criteria` is the row's dispatchability contract: the fleet's
foremen will not dispatch a row that does not carry one. Until DF-BOARDCTL-50
there was no sanctioned write path for the field at all — `create` could not
author it and `update` had no flag for it — so every lane wrote it by editing
`tasks.jsonl` line-wise in raw JSON, which bypasses the id-refusal and shape
guards AND the BT-050 write lock (see [Board topology](#board-topology)). That
bypass is the known source of duplicate-id corruption on fleet boards, so a
required field with no sanctioned door guaranteed the unsanctioned one.

Both verbs accept `--acceptance-criteria TEXT` in the published release
(since v0.2.0; v0.1.11 and earlier reject it with "flag provided but not
defined"), so these examples run as written:

```bash
boardctl -C ~/myproject create --id FEAT-1 --title "Add retry" \
    --acceptance-criteria "1) retry is idempotent; 2) full suite green"
boardctl -C ~/myproject update FEAT-1 \
    --acceptance-criteria "1) retry is idempotent; 2) full suite green; 3) no new deps"
```

- **Free text, multi-line allowed.** The value is one JSON string: embedded
  newlines are JSON-escaped, so the row stays a single physical JSONL line
  and the value reads back byte-exact (newlines included). The same holds for
  quotes, tabs and non-ASCII bytes.
- **Omitted flag = no key at all.** Neither verb writes an empty or `null`
  placeholder: a row created without the flag carries no `acceptance_criteria`
  key, and an `update` that does not name the flag leaves the key exactly as
  it found it. `create` never neutral-mirrors the key from the preceding row
  (the BT-076 `deferred` discipline), so a board whose rows all carry criteria
  cannot stamp the key onto a row that was created without one.
- **`update` replaces the value.** The field is one prose blob, never merged:
  naming the flag overwrites the row's criteria (and appends the key at the
  end of the row's key order when the row does not carry it yet). Every other
  field and every other line of `tasks.jsonl` round-trips byte-identical.
- **A row without criteria is not a validate error.** `validate` exits 0 and
  reports `RESULT: OK`; missing criteria is a dispatchability gap for the
  foreman, not board corruption.

> **Historical (v0.1.11 and earlier):** those assets reject this flag with
> "flag provided but not defined". The published release has accepted it since
> v0.2.0.

The P4 dispatchability policy is unchanged: a row without
`acceptance_criteria` remains a foreman dispatchability gap, not a validation
error.

## Board topology

```
.coding-hermes/board/
  tasks.jsonl     task rows (id, title, status, priority, model assignment, ...)
  events.jsonl    append-only audit/events (explicit MAX(id)+1 sequence)
  board.jsonl     header: project, namespace, tick counters, cooldown, last_commit
  fixtures.jsonl  perpetual fixture tasks (NEVER-DONE, E2E-001, ...)
```

Two tracked topologies are tolerated:
- **A** — all four files tracked in git (current standard)
- **B** — legacy boards where `board.jsonl` is a header object on line 1 of
  `tasks.jsonl` (auto-detected)

Both topologies are FULLY WRITABLE (BT-010): on topology B the header is read
from and rewritten on line 1 of `tasks.jsonl`, task rows are appended after
it, and `validate`/`doctor` check the line-1 header counters the same way
they do on topology A. `init` remains for fresh boards only.

A third, degenerate layout is a **HEADERLESS** board: no `board.jsonl` AND
line 1 of `tasks.jsonl` is not a header object but an ordinary task row. It
has no header, so `header` refuses to read or write one (exit 1, "no header on
this board"), `validate`/`doctor` note it and skip the header counter checks,
and every other command treats line 1 as the task it is. The distinction from
topology B is line 1's SHAPE, and the write path refuses on top of it: a
header key is never written into a row carrying `id`/`title`/`status`.

Writes are append-only for `events.jsonl`; task-row updates rewrite
`tasks.jsonl` preserving each line's original serialization style (detected
per-board: sorted vs insertion-order keys, compact vs spaced separators) so
git diffs stay minimal and byte-stable.

Concurrent writers must go through `boardctl create`/`update` (BT-050): every
write verb takes an exclusive advisory flock on `.coding-hermes/board/.lock`
for its whole check-then-act window, so simultaneous writers cannot interleave
appends, mint duplicate event ids, or double-file the same task id — under the
lock, exactly one concurrent create of a given id wins. The rewrite verbs
(`normalize-board --apply`, `--repair-events`, `dedupe-board --by-id`) hold the
same guard across their whole read/classify/rewrite window, so a row or event
appended while a repair runs is preserved: it queues behind the guard and
appends after the rewrite instead of being overwritten by the repair's stale
snapshot (DF-BOARDCTL-48). The kernel releases the lock if a writer crashes, so
there is no stale-lock cleanup, and readers
(`list`, `show`, `validate`, `doctor`) never take it. Appending rows with your
own JSON serialization bypasses the id-refusal and shape guards AND this lock —
that bypass is the known source of duplicate-id corruption on fleet boards.
Every field a foreman consumes has a sanctioned flag on the published
`create`/`update`; `acceptance_criteria` is included
(`--acceptance-criteria`, DF-BOARDCTL-50; v0.1.11 and earlier predate that
flag). A raw JSONL edit is never the intended workaround.

## Repository layout

| Path | Purpose |
|------|---------|
| `cmd/boardctl/` | CLI entrypoint (`main.go`) |
| `cmd/dedupe-board/` | SG-126 one-shot dedupe backfill (dry-run by default; source-only — `go install github.com/coding-hermes/boardctl/cmd/dedupe-board@latest`) |
| `internal/board/` | Board engine — read/write/validate/doctor/init plus JSONL style handling |
| `docs/board-fingerprint-rules.md` | Finding-fingerprint rule, evidence-over-refile, backfill usage |
| `.coding-hermes/board/` | This repo's own dogfood board (`tasks.jsonl`, `events.jsonl`, `board.jsonl`, `fixtures.jsonl`) |
| `docs/dogfood/` | Dogfood diagnostics and integration notes |
| `skills/boardctl-usage/` | Fleet skill: how agents drive `boardctl` |
| `.github/workflows/ci.yml` | CI (build, vet, gofmt, version-check, spec-check, vendor-check, vuln-check, cover-check, test) |
| `.gitreins/` | GitReins config + `history/<date>/<hash>/` judge verdicts (tracked audit records — keep) |
| `Makefile`, `go.mod` | Build/test/release targets (see [Development](#development)) |
| `LICENSE`, `README.md`, `.gitleaks.toml`, `.gitignore` | Repo metadata and hygiene |

Intentionally not tracked (gitignored, regenerated on demand):

- `bin/`, `dist/` — build and release outputs (`make build`, `make release`); `make clean` removes them
- `dagger.db` (+ `-shm`/`-wal`) — local DAGger cache, recreated when DAGger runs

## Why no database

The board used to carry a DuckDB `board.db` cache. It always lagged the JSONL,
spawned an entire genre of parity-probe/resync/repair ceremony, and produced
false-divergence alarms. Removed 2026-09-03: the JSONL files **are** the board.
Query them with `boardctl`, `jq`, or DuckDB's `read_json_auto()` — no cache to
drift.

A leftover cache can still reappear (a stale local writer, an old checkout).
`doctor` catches it either way: a db/parquet file that got git-tracked is an
ERROR, and one merely sitting UNTRACKED in the board dir is a WARNING naming
it a cache fossil (`untracked-set: … safe to remove`) — doctor stays green,
the fossil becomes visible (DF-BOARDCTL-35).

## Development

```bash
go build ./cmd/boardctl
go vet ./...
go test ./...
make fmt-check        # gofmt gate (CI enforces it too); `make fmt` fixes
make version-check    # README release-pin gate (CI enforces it too)
make vuln-check       # dependency-vulnerability gate (CI enforces it too)
make spec-check       # serve/OpenAPI parity gate (CI enforces it too)
make vendor-check     # vendored-config gate: no .golangci* file under vendor/ (CI enforces it too); `make vendor-strip` fixes
make cover-check      # test-coverage floor gate: total >= 80%, per-package >= 60% (CI enforces it too)
make dep-check        # build-set dependency-currency REPORT (report-only; DEP_STRICT=1 for the strict arm; not CI-enforced)
make release          # cross-compile all targets into dist/ (same asset names + SHA256SUMS the CI cut publishes)
```

### README command/reference drift check (manual-only)

There is no automated `docs-check` or `docs-drift` Make target. This procedure is
manual-only: it inventories the README command/reference surface and compares each
entry with the current CLI help, Makefile, workflow, and repository paths. It does
**not** claim to execute every documented command (the originating inventory had
131 command lines).

From a fresh checkout, copy and run this inventory step:

```bash
set -eu
evidence_dir="${TMPDIR:-/tmp}/boardctl-readme-surface-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$evidence_dir"
printf 'Evidence directory: %s\n' "$evidence_dir" | tee "$evidence_dir/README.txt"
awk '
  /^```(bash|sh|shell)$/ { in_shell=1; next }
  in_shell && /^```$/ { in_shell=0; next }
  in_shell { printf "%d:%s\n", NR, $0 }
' README.md | tee "$evidence_dir/readme-shell-surface.txt"
grep -nE '`[^`]+`|\[[^]]+\]\([^)]+\)' README.md > "$evidence_dir/readme-inline-references.txt"
go run ./cmd/boardctl --help > "$evidence_dir/boardctl-help.txt"
make -qp 2>/dev/null | awk -F: '/^[A-Za-z0-9_.-]+:([^=]|$)/ { print $1 }' | sort -u > "$evidence_dir/make-targets.txt"
git grep -nE '(^|[[:space:]])(make|go|boardctl|gofmt|govulncheck|git|curl|sha256sum|gh)[[:space:]]' -- .github/workflows > "$evidence_dir/workflow-commands.txt" || true
git ls-files > "$evidence_dir/repository-paths.txt"
printf 'Review outputs under %s\n' "$evidence_dir"
```

Review `readme-shell-surface.txt` and `readme-inline-references.txt` line by
line. For each item, record its README line, classification, verification, and
reason in an evidence note under the printed evidence directory. Check executable
CLI commands against `boardctl --help` (the fresh-checkout equivalent above is
`go run ./cmd/boardctl --help`), Makefile commands against `make-targets.txt`,
workflow commands against `workflow-commands.txt`, and repository paths against
`repository-paths.txt` plus the referenced file. Preserve the five existing
local gates in the evidence note and run them exactly as written here:

```bash
make fmt-check
make version-check VERSION_TAG=v0.7.0
make spec-check
make vuln-check
make cover-check
```

Commands that need a populated board, network access or published release assets,
or destructive deployment/install steps are intentionally not run by this
inventory. Classify each one as manual/network-dependent and state why; classify
historical or example-only text the same way. A command is not exempt merely
because it is inconvenient to run.

Result: **PASS** only when every listed command/reference is classified as
executable and verified, intentionally manual/network-dependent with a stated
reason, or historical/example-only. Result: **FAIL** for an undocumented or
missing command, stale flag/target/path, or unexplained exception. A PASS also
requires the evidence note to record the command output and its path under the
printed evidence directory. This is a review procedure, not an automated gate;
re-run it whenever the README command or reference surface changes.

Go's vcs stamping matches only a `.git` **directory** when walking parent
directories, so a build from a linked worktree nested under another repo's
checkout embeds THAT repo's `vcs.revision` with `vcs.modified=true` — and a
build path with no `.git` directory above it stamps nothing at all — while the
version string and every sha256 still check out. Cut releases from a checkout
whose ancestor path contains no other `.git` directory (or from CI, which
provably stamps clean): `make release` verifies the linux/amd64 asset's stamp
(DF-BOARDCTL-16) and fails loudly naming the foreign or missing revision
otherwise.

`make vuln-check` (BT-033) runs `govulncheck` over the module and fails on any
reachable vulnerability, or on a scan that did not complete. A non-zero exit
that is neither 0 (clean) nor 3 (findings) is reported as a `TOOL-ERROR` —
never silently accepted as a pass. Failures name the vulnerability ids and the
version that fixes each one. Local runs need the pinned scanner:

```bash
go install golang.org/x/vuln/cmd/govulncheck@v1.7.0
```

CI installs that same pinned version in its own step, so the check runs (and
never skips) on every push and PR. `GOVULNCHECK=/path/to/binary` overrides the
PATH lookup.

The version pin has a banner-less blind spot: when the resolved binary exists
and its `-version` exits 0 but prints no parsable `Scanner: govulncheck@...`
line (a stub, a reimplementation, or a corrupted install), the default
behavior is a stderr warning and the scan proceeds — the exit-code contract
still decides. To turn that warn-and-proceed into a hard gate refusal, set
`VULNCHECK_STRICT_SCANNER=1` (or `true`/`yes`, case-insensitive). Accepted
values: `1`/`true`/`yes` enable strict mode; `0`/`false`/`no`/`off`/unset
keep the warn-and-proceed default. Malformed values (anything else) print a
stderr warning naming the unrecognized value and stay permissive — they do
not silently disable the safety opt-in. Set it in CI environment or local
shell before running `make vuln-check` to fail the gate on unverified
binaries instead of warning.

### Test-coverage floor gate (BT-085)

`make cover-check` generates a real coverage profile (`go test ./...
-count=1 -short -coverprofile=<tmp>`) and evaluates it with the pure
checker in `internal/covercheck` (via `cmd/covercheck`): the module total
must reach 80% of statements, and every non-exempt package must reach 60%.
Floors compare the unrounded percentage, so a package exactly at the floor
passes; violations fail with exit 1 and findings that name the package and
its percentage. Usage, IO and parse errors exit 2. CI runs the same make
target (the `Coverage` step), so the floors live in the Makefile only and
cannot drift. The checker takes its floors from command-line flags alone —
it reads no environment variable, so no shell or CI job can move a floor
without a reviewable diff. To prove the gate is load-bearing (or to retune
it deliberately), override the make variables:

```bash
make cover-check COVER_MIN_PACKAGE=95   # exits 1, naming each package below 95%
```

A package that emits no profile blocks has zero statements and cannot be
measured. `internal/secretscheck` is that package today: it is a
test-only package that pins the gitleaks regex boundary and ships no code,
so it is exempt by name — on the checker's default `--exempt` list and in
the Makefile/CI invocation. The exemption is never silent: the checker
prints every exempt name that matched no profile package, and an exempt
package that does appear in the profile still contributes its statements
to the module total (exemption waives only the per-package floor). The
suite is run from the make shell, never from inside a test — a gate that
re-ran `go test ./...` from within the suite would recurse.

### Build-set dependency-currency report (BT-89)

`make dep-check` is a REPORT-ONLY gate over the BUILD SET — go.mod's require
block (the non-indirect require lines this binary compiles and vendors). It
runs the checker in `internal/depcheck`: one `go list -mod=mod -m -u all`,
filtered to the require set, printing a `current -> available` line for every
build-set module the proxy has moved past; graph-wide residue is never
reported. The report arm always exits 0 (a currency report must never block
an unrelated commit). `make dep-check DEP_STRICT=1` is the strict arm: it
exits non-zero naming every behind build-set module (and fails on a failed
proxy lookup too — `currency unknown: <error>` is the distinguishable
offline path; it is never a silent "all current"). No CI step runs this
target; the cadence lives in docs/dependency-currency.md — run at every
release cut and refreshed quarterly via a board row. Tests: table-driven
over captured `go list` shapes plus one live arm against the real
toolchain, skipped in `-short` mode.

```bash
make dep-check               # report arm: exit 0, prints the currency report
make dep-check DEP_STRICT=1  # strict arm: exit non-zero naming behind modules
```

### Vendored-config gate (BT-087)

`make vendor-check` is a check-only gate over the vendored tree: it runs the
checker in `internal/vendorcheck` and fails when any file named `.golangci*`
exists anywhere under `vendor/`. A vendored upstream golangci-lint config is
build tooling, not part of the vendored API — but golangci-lint 2.x discovers
the nearest config enclosing each analyzed directory, so when the go_lint arm
lints a vendor package directory a vendored config wins, declares linters
this build does not ship, and the run aborts with a hard "unknown linters"
error (that is what broke every commit carrying a dependency bump that
vendored one). The repo-root `.golangci.yml` is the authoritative config;
this gate keeps a future `go mod vendor` from silently reinstating the
nested ones. A missing `vendor/` directory is an error too — the module
vendors its dependencies, and a vanished `vendor/` is a different breakage
`go build` already reports.

`make vendor-strip` is the remedy companion (the only one of the pair that
writes): `go mod vendor` copies every file the upstream module ships,
including its `.golangci*` configs, and vendor-strip deletes any
`vendor/**/.golangci*` file again. Run it after `go mod vendor` and before
committing — `make vendor-check` fails until you do. The checker itself
never deletes anything.

CI runs the byte-identical command as its `Vendor-check` step in the Build &
Test job — after Spec-check and before the govulncheck install and
Vulnerability-check — so the Makefile, CI, and plain `go test ./...` all
enforce the exact same rule. (The whole-tree lint job is unaffected: the
committed `.golangci.yml` excludes `vendor/`.)

```bash
make vendor-check   # check-only: exits non-zero naming every vendored .golangci* file
make vendor-strip   # deletes every vendor/**/.golangci* file (run after go mod vendor)
```

### Deployment freshness gate (BT-057)

`make build` and `make release` stamp the build commit into every binary via
`-X main.buildCommit=$(git rev-parse HEAD 2>/dev/null)` (a non-git build —
e.g. a source tarball — leaves the stamp empty and the gate silent). At
startup, before dispatching any subcommand, the binary compares that stamp
against the HEAD of the checkout it is running inside (`.git` discovered by
walking up from the launch directory): when the stamp is non-empty, exists in
HEAD's history, and is NOT HEAD itself, it prints ONE warning line to stderr
naming the binary's commit, its commit date, the current HEAD, and how many
commits the binary is behind. This exists because a stale deployed binary can
silently hide fixes that exist only at HEAD. The gate never fails, never
writes to stdout, and never changes the exit code — a release binary run
outside any checkout, a commit rebased away, or a missing git binary all mean
silent skip. Set `BOARDCTL_SKIP_FRESHNESS=1` to suppress the warning (the
warning line itself names this switch).

A delta between the stamp and HEAD that touches NO path outside
`.coding-hermes/` (board-only commits, or empty commits) also stays silent:
`make build` there reproduces the stamped binary byte for byte, so the
rebuild remedy could not change anything (QA-BOARDCTL-013 — most of this
repo's commit history is board-only deltas).

### Go toolchain policy

The toolchain requirement is authoritative in `go.mod`: `go.mod` declares `go 1.26.10`,
which is the patch floor for local builds and CI. GitHub Actions uses
`actions/setup-go` with `go-version-file: go.mod`, so CI reads that same
patch-floor declaration instead of selecting a moving `1.26` range. With
`GOTOOLCHAIN=auto` (the default), Go may download and use the minimum toolchain
required by the `go.mod` directive; `GOTOOLCHAIN=local` instead requires the
locally installed toolchain to satisfy `go 1.26.10`. Do not lower the directive
to silence the gate; raise it to the patched release instead.

This floor matters because Go 1.26.5 shipped reachable advisories (GO-2026-6089
`net/http`, GO-2026-6090 `crypto/tls`, GO-2026-5972 `encoding/asn1`) that 1.26.6
fixed, Go 1.26.9 cleared further advisories GO-2026-6603, GO-2026-6607,
GO-2026-6608, GO-2026-6611, GO-2026-6612, GO-2026-6613 and GO-2026-6617, and
Go 1.26.10 fixes the reachable crypto/x509 advisory GO-2026-6809. The README,
`go.mod`, and CI therefore intentionally agree on the exact patch floor rather
than a moving minor-range selector.

To verify the resolved toolchain and build locally without overriding the
module policy, run:

```bash
go version
go build ./...
```

<!-- ch:trace row=README-010 anchor=go-toolchain-policy wave=boardctl-2026-10-24-14-59-50#README-010 test=go-version-go-build-./... doc=README.md prompt=/tmp/boardctl-README-010-brief.txt evidence=none:reason witness=none:reason verdict=none:pending commit=none:pending memory=none:not-written -->

### Installing the deployed copy (BT-042)

From a checkout, install the release into `~/.local/bin` with:

```bash
# 1. download the release asset + SHA256SUMS (the curl block under Install above)
mkdir -p dist && mv boardctl_linux_amd64 SHA256SUMS dist/
# 2. verify the checksum, then install the verified asset
make install
```

`make install` never builds from the checkout — it installs the RELEASED
asset after `sha256sum -c --ignore-missing dist/SHA256SUMS` passes, and fails
loudly on a missing `dist/`, a checksum mismatch, or an absent asset for this
platform (`make install INSTALL_DIR=<dir>` retargets the install location).

### Deployment drift probe (BT-042)

A deployed binary can silently stop matching the release: a from-HEAD build
reports `dev`, carries `vcs.modified=true`, and (the exact drift BT-042
fixes) can come from a commit unrelated to the release tag. `make
install-check` is the standing probe for the deployed copy — run it any
time, not only during a release audit. It verifies the binary at
`~/.local/bin/boardctl` (`make install-check INSTALL_BIN=<path>` overrides)
against the release. Expected values on the v0.7.0 asset (read from the
published `boardctl_linux_amd64` with `boardctl version`, `boardctl version
--json` and `go version -m`):

| check | probe | expected on-release |
|---|---|---|
| version string | `boardctl version` | `boardctl version v0.7.0` |
| module version | `go version -m` | `mod github.com/coding-hermes/boardctl v0.7.0` |
| dirty flag | `go version -m` | `vcs.modified=false` |
| build revision | `go version -m` | `vcs.revision` is an ancestor of the tag (`fe86ce1…`, `vcs.time=2026-12-01T20:17:54Z`) |

The expected tag is the newest one in the checkout (`git describe --tags
--abbrev=0`, the same resolution `make release` stamps); pin it explicitly
with `make install-check RELEASE_TAG=v0.7.0`. A from-HEAD build fails all
four: `version` prints `dev`, the module version is never the tag,
`vcs.modified=true`, and the revision is not an ancestor of the tag. What
`go version -m` reports for that module line depends on where the build ran:
a checkout AHEAD of the tag yields a pseudo-version such as
`v0.7.1-0.<timestamp>-<sha>+dirty`, while a linked worktree (whose `.git` is
a file) or any path with no `.git` directory above it stamps nothing at all
and the module line reads `(devel)` with no `vcs.*` lines — see the worktree
caveat under [Development](#development). The target exits non-zero, names
every failed check with its observed value, and points at `make install` as
the fix.

When the ancestry check cannot run offline — no `git` on PATH, or the
binary's revision is absent from the local checkout's history (a deploy host
without a checkout) — the target prints `DEGRADED` and enforces the
remaining checks (version string, module version, `vcs.modified=false`),
still failing on any of them.

Cutting a release is one command: push a `vX.Y.Z` tag. The repo's
[`.github/workflows/multiarch.yml`](.github/workflows/multiarch.yml) calls the
org reusable multi-arch workflow (`coding-hermes/.github`), which cross-builds
every published target, writes `SHA256SUMS`, attests build provenance and
creates the GitHub release. `make release` is the offline/local equivalent and
emits the SAME asset names (see the procedure below). Never cut a release by
hand (tag + manual asset upload) without its checksum file — that is how v0.1.1
shipped without one (BT-008).

### Cutting a release (BT-030)

The release identity must flow from the git tag into every shipped binary —
the published v0.1.3 assets stamped `20260915` (a build date) instead of the
release, which is exactly what this procedure prevents. The tag-push CI path is
the primary cut:

1. Move every README release surface to the new tag — the
   `Current release: **vX.Y.Z**` line and every `/releases/download/vX.Y.Z/`
   install URL — then run `make version-check VERSION_TAG=vX.Y.Z`, which
   FAILS naming the drifted value until every surface names that tag (CI
   runs the identical check on every push and PR). `vX.Y.Z` in this procedure
   is the version token: substitute the release version you are cutting for
   it everywhere (concretely, the one you are about to tag in step 2). The
   gate checks agreement, not currency: without `VERSION_TAG` a README that
   consistently names the previous release passes, so pin the tag you are
   about to cut. Commit and push `main`.
2. Tag the release commit and push the tag:
   `git tag vX.Y.Z && git push origin vX.Y.Z` — substitute the tag you are
   cutting; v0.7.0 is the current release, so re-tagging it is exactly the
   re-cut this section forbids. The tag push triggers
   `.github/workflows/multiarch.yml`, whose Release job runs on tag refs only:
   it cross-builds the platform set in the workflow's `platforms:` input
   (`boardctl_<goos>_<goarch>`, `.exe` on windows), writes `SHA256SUMS`,
   attests provenance, and publishes the release. Push the branch too — the
   Release job runs on the tag ref and the tag must point at a pushed commit.
3. Verify the published release: `gh release view vX.Y.Z` lists the seven
   platform binaries plus `SHA256SUMS`; then download per the install block and
   confirm the identity — `./boardctl_linux_amd64 version` prints
   `boardctl version vX.Y.Z`.
4. Offline / local equivalent, when CI cannot publish: `make release` from the
   tagged checkout. VERSION resolves via `git describe --tags --abbrev=0` (a UTC
   date only on checkouts with no tags), and every binary reports it:
   `./dist/boardctl_linux_amd64 version` prints `boardctl version vX.Y.Z`. If
   the repo HAS tags but VERSION resolved to a non-tag, the target FAILS instead
   of silently shipping a date stamp; `make release VERSION=vX.Y.Z` overrides
   deliberately. It writes the same underscore names and `dist/SHA256SUMS` the
   CI job publishes, so publish them verbatim:

   ```bash
   gh release create vX.Y.Z --title vX.Y.Z --generate-notes --verify-tag dist/*
   ```

   Never delete and re-push a tag to re-cut a release: that re-drafts the
   published release.

### Decision record durability (RELDOC_PATH)

A cut is not durable until its decision record is tracked in git. The working
copy lives in `.coding-hermes/audits/` (gitignored by policy), so every release
record is also committed at `docs/releases/` — `RELDOC_PATH`:

`docs/releases/<releng-tick-id>-v<semver>-release.md`

The records keep their `.coding-hermes/audits/` basenames (e.g.
`docs/releases/releng-2026-11-09-04-55-09-v0.3.0-release.md`, which serves the
RELEASE-2026-11-09-01/-02/-03 rows) and are added with a normal `git add` —
never force-added through the ignore rule. Convention and provenance:
[docs/releases/RELDOC.md](docs/releases/RELDOC.md).

Scripts read the identity as JSON: `boardctl version --json` prints
`{"version":"v0.7.0","build":"v0.7.0"}` — `build` is the raw build stamp and
differs from `version` only when a binary was hand-stamped with a non-tag
value while carrying an embedded tag.

## License

MIT
