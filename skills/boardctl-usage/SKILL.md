---
name: boardctl-usage
description: >-
  How to use boardctl — the CLI for coding-hermes JSONL foreman boards
  (tasks/events/board/fixtures under .coding-hermes/board/). Entry points,
  proven commands, error meanings, and pitfalls from a real-use dogfood run.
version: 1.29.0
date: 2026-11-26
category: software-development
---

# boardctl usage

`boardctl` manages a coding-hermes foreman board: four JSONL files under
`.coding-hermes/board/` — `tasks.jsonl` (task rows), `events.jsonl`
(append-only audit), `board.jsonl` (header: project/namespace/tick
counters/last_commit), `fixtures.jsonl` (perpetual fixture tasks). No
database, no caches: what git tracks is the board.

Run-15 (2026-09-24) additions: `sweep-status` + `install` in Proven commands;
`--force` on create does NOT bypass the dangling-dep check (only the id-format
guard). BT-060 (2026-09-25) closed the half-open item: `update` now accepts
`--title`, and `validate` warns when a title's Pn token disagrees with the
row's priority field (the priority field wins; fix via `update --title` or
`update --priority`). Run-16 (2026-09-27) added pitfalls 13-15 from replaying
the release-cut path: Go VCS stamping's nested-repo trap, version-check's
agreement-not-currency scope, and the sha256 zero-match exit-0 note. Run-17
(2026-09-28) added "Gates are real code" below and pitfalls 16-17 from
tamper-probing the internal checker family (fmtcheck, versioncheck, speccheck,
workflowcheck, vulncheck, freshness) — including the one gap found: CI wiring
of three gates is unverified (DF-BOARDCTL-19). Run-18 (2026-09-29) added the
damaged-board recovery section below (validate --repair / --skip-bad-lines,
the DF-BOARDCTL-9 remedy) and pitfalls 18-19: closed-complete rows whose fixes
sit unmerged on wt/ branches, and the vulncheck version pin's banner-less
blind spot.

## Entry points

- Binary: `boardctl` (install: `go install
  github.com/coding-hermes/boardctl/cmd/boardctl@latest`, or a static binary
  from GitHub releases — the zero-dep path, ~4s).
- Source: `cmd/boardctl` (main), `internal/board` (read/write/validate/
  doctor logic). Build: `go build -o bin/boardctl ./cmd/boardctl`.
- Exit codes: `0` ok, `1` validation failure / runtime error, `2` usage
  (unknown command/flag) — and board-not-found also exits `2`, matching the
  README contract (BT-006 fixed the old exit-1 behavior). Script on:
  `0` = proceed, `1` = your input was rejected, `2` = wrong invocation or
  no board at the given path.
- `umbrella` (BT-078): read-only cross-repo view — see Proven commands.
- `hook` (BOARDCTL-HOOK-001): the git-hook intake family
  (`install|uninstall|doctor|dispatch|flush`) that POSTs newly landed board
  rows to crier's webhook ingest — see Proven commands. The post-commit /
  post-merge hook NEVER blocks the commit.
- `ready` (BT-097): graph-aware dispatchability wave view; `direction` is the
  per-initiative reverse view. Both are read-only and use transitive dependencies.
- `comment` (BT-099): append one typed comment event to a row's thread —
  events.jsonl only (tasks.jsonl is never touched, updated_at never moves,
  the header tick counter never bumps). Exactly one of --body/--body-file;
  every refusal exits 1 and appends nothing.
- `decompose` (BT-099): scaffold N child rows from a parent as template —
  default --parallel (independent children; --sequential is the opt-in chain
  and absorbs 1 worker per wave). See Proven commands. CAVEAT (run 32,
  DF-BOARDCTL-063): detail.metadata (expected_files/verify_steps) inherits
  only when the parent has a declared `type`; on untyped parents the children
  silently get no metadata until that row is fixed — re-add per child with
  `update <child> --expected-files … --verify-steps …`.
- `evidence baseline --record`: records current completion debt and enables
  FAIL-on-new-debt completion checks; without a baseline, debt is WARN-only.
- `types`: lists configured ticket types and required metadata; `types --doctor`
  reports the append-only `types.jsonl` configuration health. Authoring a type
  means writing `<boarddir>/types.jsonl` by hand — see the README schema and
  the working shape in "Typed rows
  (BT-098)" below. **After any `--meta` write, re-read `show --json`**: the
  update path nulls stored list values (DF-BOARDCTL-56).


- `next-id` (2026-11-03): `boardctl next-id --family CF` prints the next free
  id (max+1, observed width preserved) without writing anything. `create`
  requires an explicit `--id`, so on a board several lanes work at once
  (code-factory runs five) every lane computed the same next id, one create
  won and the rest aborted on "already exists". It does NOT reserve the id: a
  lost race is a refused create (exit 1), never a duplicate row — re-run
  `next-id` and retry.

## The `-C` flag (read this first)

`-C` resolves the board dir. All three forms work (BT-006 fixed the
`.coding-hermes` case): a repo root (finds `.coding-hermes/board`), the
`.coding-hermes` dir itself, or the board dir itself
(`.coding-hermes/board`). Default (no `-C`) = current directory walked the
same way.

```bash
boardctl -C ~/myrepo stats                 # repo root — exit 0
boardctl -C ~/myrepo/.coding-hermes stats  # .coding-hermes dir — exit 0
boardctl -C ~/myrepo/.coding-hermes/board validate   # board dir — exit 0
boardctl -C ~/does-not-exist list          # exit 2, board-not-found
```

## Proven commands

```bash
# umbrella repos (BT-078): READ-ONLY unified view over this repo + every
# child board symlinked under .coding-hermes/links/ (one symlink per child
# repo, NAMED after the repo, aimed at <child>/.coding-hermes). Tasks keep
# repo provenance; identity across the view is <repo>/<id> so colliding ids
# stay distinct. Cross-board depends_on refs resolve only when unambiguous —
# AMBIGUOUS is reported with its candidate repos, never guessed. Broken /
# looping / out-of-repo links are findings (exit 1), never followed.
# NEVER writes through child symlinks: writes stay single-repo via -C.
mkdir -p ~/myproduct/.coding-hermes/links
ln -s ~/services/auth/.coding-hermes    ~/myproduct/.coding-hermes/links/auth
ln -s ~/services/billing/.coding-hermes ~/myproduct/.coding-hermes/links/billing
boardctl -C ~/myproduct umbrella            # census: one line per board + task counts
boardctl -C ~/myproduct umbrella --list     # unified task table (REPO column)
boardctl -C ~/myproduct umbrella --list --status pending,in_progress
                                            # --list only: filter by status —
                                            # comma-separated OR list, aliases
                                            # (done/todo) normalize; unknown =
                                            # exit 2
boardctl -C ~/myproduct umbrella --stats    # per-repo stats + grand totals
boardctl -C ~/myproduct umbrella --validate # per-board validate + dep resolution
boardctl -C ~/myproduct umbrella --json     # machine-readable census
boardctl -C ~/myproduct umbrella --strict   # warnings also fail (exit 1)
boardctl -C ~/myproduct initiatives --umbrella
                                            # per-initiative rollup across the
                                            # WHOLE view (BT-093): one bucket
                                            # per slug + per-repo breakdown; a
                                            # child that fails to read is an
                                            # ERROR finding (rows excluded,
                                            # exit 1)

# graph-aware dispatch (BT-097): what can a wave start NOW?
boardctl -C R ready [--initiative SLUG] [--blocked] [--json]
                                            # dispatchable rows (pending, not
                                            # deferred, TRANSITIVE deps complete)
                                            # grouped by initiative; each group
                                            # says how many workers it could absorb;
                                            # a missing slug says no rows carry it
boardctl -C R direction [--json]            # per-initiative remaining / ready
                                            # now / wave projection
boardctl -C R next                          # one highest-priority row using the same
                                            # graph-aware dispatchability predicate

# subtasks + comments (BT-099): break one row into steps, discuss on the board
boardctl -C R decompose BT-099 --count 3 --first-id BT-101
                                            # scaffold 3 children of BT-099 (ids
                                            # BT-101..BT-103). DEFAULT --parallel:
                                            # independent children (a wave can
                                            # absorb N workers). Each child
                                            # inherits priority, capability_tags,
                                            # type + detail.metadata
                                            # (expected_files/verify_steps ride
                                            # it) and carries parent: BT-099 but
                                            # NEVER depends on the parent. The
                                            # parent gets ONE decomposed_into
                                            # audit event listing the ids.
boardctl -C R decompose BT-099 --count 3 --sequential
                                            # opt-in dep chain: child_i depends on
                                            # child_{i-1}; prints "wave absorbs 1
                                            # worker (sequential chain — use
                                            # --parallel for N)" so the cost is
                                            # visible at scaffold time. A refusal
                                            # mid-loop (duplicate id) keeps the
                                            # created children — append-only;
                                            # re-run with --first-id to resume.
boardctl -C R show BT-099                   # CHILDREN: 2/3 open (complete 1, pending 2)
                                            # CHILD DEPS (union): BT-098  — read-time
                                            # rollups, never stored on the row
boardctl -C R comment BT-101 --body "split BT-098's validator first" --author bane
                                            # append ONE comment event to the row's
                                            # thread (events.jsonl only; the row and
                                            # the header never move)
boardctl -C R comment BT-101 --body-file ./notes.txt --reply-to 4179
                                            # reply: --reply-to must name an
                                            # existing comment event on the SAME
                                            # task; --author defaults to foreman;
                                            # both/neither of --body/--body-file
                                            # and an empty-after-trim body all
                                            # refuse (exit 1, nothing appended)
boardctl -C R show BT-101 --json            # the thread as a stable JSON array
                                            # [{event_id, ts, author, body,
                                            # in_reply_to}] ordered by event id
boardctl -C R ready                         # a parent whose open children are ready
                                            # is WITHHELD ("children first"): ready
                                            # lists the children and prints
                                            # "WITHHELD (open children ready):
                                            # BT-099 — dispatch BT-101, BT-102 first";
                                            # next never picks the withheld parent
boardctl -C R create --id BT-104 --title "step 4" --parent BT-099 \
  --expected-files a.go,b.go --verify-steps "go test ./..." --verify-steps "prove the fix"
                                            # link a NEW row under an OPEN parent
                                            # WITHOUT decompose: --parent refuses
                                            # self-parent, missing parent, complete
                                            # parent, or a link closing a cycle;
                                            # --expected-files is one comma list,
                                            # --verify-steps repeatable/order-bound
                                            # (both write detail.metadata). update:
                                            # --parent <ID> re-points, --parent ""
                                            # removes the link.

# read
boardctl -C R stats [--json] [--all]       # counts by status/priority
boardctl -C R list --initiative-ref-repo REPO --json  # rows referencing REPO
boardctl -C R initiatives [--json] [--status S]  # per-initiative rollup:
                                           # total/actionable/deferred
                                           # (--umbrella: across the whole
                                           # umbrella view, per-repo breakdown)
boardctl -C R list [--status pending] [--priority P1] [--initiative SLUG] [--actionable] [--json] [--all]
boardctl -C R show <ID> [--events] [--skip-bad-lines]  # searches tasks AND
                                                       # fixtures; --skip-bad-lines
                                                       # keeps a parseable row
                                                       # readable on a damaged
                                                       # board (SKIPPED-LINES
                                                       # block on stderr, exit
                                                       # still 1)
boardctl -C R header --json
boardctl -C R validate                     # shape: JSONL parse, header, ids.
                                           # Flags: --repair (salvage every
                                           # parseable row into
                                           # tasks.rewritten.jsonl for manual
                                           # review — tasks.jsonl is NEVER
                                           # modified, exits 0 even when rows
                                           # were dropped), --strict-keys
                                           # (promote BT-056 key-uniformity
                                           # drift from warn to error), and
                                           # --fail-on dangling-dep (promote
                                           # ONE named warning class to exit-1
                                           # error; unknown class = exit 2.
                                           # The pre-commit hook installs this
                                           # so a dangling depends_on blocks
                                           # the commit)
boardctl -C R doctor                       # validate + git tracked-set (no
                                           # .db/.parquet), counter drift,
                                           # fixture orphans — run this FIRST
                                           # on any board you didn't create

# write (foreman loop)
boardctl -C R create --id FEAT-1 --title "T" --priority P1 \
    --complexity 2 --depends-on A,B --reasoning "why" \
    --capability-tags go,cli
boardctl -C R types                # configured ticket types + required metadata fields
boardctl -C R create --id REL-1 --type release --meta channel=stable --meta source_commit=abc
# --type SLUG and repeatable --meta k=v are explicit filing controls; explicit
# --title/--priority/--acceptance-criteria values always beat type templates.
boardctl -C R update FEAT-1 --status complete \
    --commit-hash <full-40-or-64-hex-sha> --guard PASS --ci GREEN --summary "done (+80/-12)" \
    --evidence-run-id <gitreins-run-id>
# TR-251: completions REQUIRE --evidence-run-id. BOARD-GUARD-003 refuses
# abbreviated/symbolic hashes and refuses a hash that does not RESOLVE in this
# repo; the run id must resolve under .gitreins/history/ and its verdict.json
# must grade THIS task and THIS commit.
boardctl -C R update FEAT-1 --title "renamed: retry with backoff"  # BT-060

# cross-repository initiative refs (BT-092): ordered REPO:PATH#ANCHOR locations
boardctl -C R create --id FEAT-10 --title "cross-repo work" \
    --initiative-ref code-factory:internal/board#TaskFilter \
    --initiative-ref hermes-dagger:docs/design.md#Acceptance
boardctl -C R update FEAT-10 --clear-initiative-refs
boardctl -C R list --initiative-ref-repo code-factory --json
# REPO matches ^[a-z0-9][a-z0-9._-]*$, PATH is normalized repo-relative with no .. segment,
# and ANCHOR matches ^[A-Za-z0-9._:-]+$. Invalid refs are refused before writing;
# validate warns on malformed hand-edited refs.

# worktree / branch / Hermes session audit trail (first-class row fields).
# Omitted flag = NO key written (main-checkout work has no worktree);
# --session is repeatable and REPLACES the row's sessions array, in order.
boardctl -C R create --id FEAT-2 --title "T" \
    --worktree /home/me/wt/ft-2 --branch wt/ft-2 \
    --session <hermes-session-id> --session <second-session-id>
boardctl -C R update FEAT-2 --worktree /home/me/wt/ft-2 --branch wt/ft-2 \
    --session <hermes-session-id>
# update metadata: --worker-status is separate from task --status;
# --note appends; --blocked-reason records the blocking explanation;
# --completed-at sets the completion timestamp (use the board timestamp format);
# --deferred parks a row as not-yet-actionable. At HEAD (DEFER-EVIDENCE,
# 1cda136) a deferral MUST name its blocker: `--deferred` without
# `--defer-reason` is REFUSED and nothing is written. --defer-review-by carries
# the re-triage date. `--deferred false` REMOVES `deferred` + both audit keys.
boardctl -C R create --id FEAT-3 --title "T" --deferred \
    --defer-reason "owner-gated: budget ruling" --defer-review-by 2026-11-30
boardctl -C R update FEAT-2 --worker-status complete \
    --completed-at "2026-10-10 19:30:00"
boardctl -C R update FEAT-2 --note "Verified on the staging board"
boardctl -C R update FEAT-2 --status blocked \
    --blocked-reason "Waiting for release authorization"
boardctl -C R update FEAT-3 --deferred false          # un-defers: key removed
boardctl -C R event --type audit --tick 42 --detail-text "..."   # or --detail @file;
                                            # --tick N ALSO bumps the header
                                            # ticks_total to max(old,N) (stderr
                                            # notice; legacy topology-B boards:
                                            # line 1 of tasks.jsonl)
boardctl -C R event --type audit --tick 43 --no-tick-write       # event appends,
                                            # header NOT rewritten -> counter
                                            # can go stale and doctor FAILS
                                            # ("ticks_total < max events
                                            # tick_number"); escape hatch for
                                            # boards/tools that own the header
boardctl -C R header --set-ticks-total 42 --set-last-commit <sha>
boardctl init --project myproject          # bootstrap a fresh board: writes
                                           # tasks/events/board/fixtures.jsonl
                                           # + the NEVER-DONE seed row
boardctl version                           # release tag on release builds
                                           # (e.g. "v0.1.3"), "dev" otherwise;
                                           # --json for scripts

# status sweep (run 15, v0.1.8+, REVIEW-BOARDCTL-001)
boardctl -C R sweep-status                 # census of off-vocabulary statuses:
                                           # X/Y rows, N fixable --normalize,
                                           # M need explicit decision.
                                           # EXITS 0 IN BOTH MODES — the census
                                           # is a finding, not a failure. DRY
                                           # RUN by default; --apply in-place
                                           # normalizes ONLY alias rows
                                           # (todo/done/open/... -> canon) via
                                           # the BT-025 byte-preserving path;
                                           # explicit rows (duplicate/parked/
                                           # retired) are NEVER touched.
boardctl -C R sweep-status --decide        # machine-checkable re-classification
                                           # of off-vocab rows (REVIEW-BOARDCTL-001,
                                           # see README "sweep-status --decide"):
                                           # guard/ci_result values are decided by
                                           # rule (PASS|OK->PASS, FAIL|ERROR->FAIL,
                                           # GREEN, RED, standalone SKIP/N/A->SKIP,
                                           # SUCCESS->GREEN, else stays explicit);
                                           # a "duplicate" WITH an earlier same-id
                                           # twin closes as superseded-by-earliest.
                                           # --decide ALONE never writes; only
                                           # --decide --apply does. PENDING and
                                           # unmatched values stay explicit
                                           # decisions.

# status alias normalization, one resolved board (BT-081)
boardctl -C R normalize-statuses --dry-run --json
                                           # dry-run is the default and leaves
                                           # tasks.jsonl byte-identical; --apply
                                           # atomically canonicalizes known
                                           # aliases only. Unknown/missing
                                           # statuses are refused, never guessed.
                                           # Fleet-wide apply and canonical-set
                                           # policy changes remain owner-gated.

# drifted row SHAPES, board-wide (DF-BOARDCTL-36)
boardctl -C R normalize-board              # classify + stage tasks.normalized.jsonl:
                                           # key aliases -> canon (BT-056 table),
                                           # string depends_on -> array when
                                           # unambiguous ("[]"/"" -> [], a JSON
                                           # array string -> the array, one bare
                                           # fleet id -> [id]), alias statuses ->
                                           # canon. AMBIGUOUS rows are REFUSED and
                                           # listed (alias over a present key,
                                           # number/object/malformed depends_on,
                                           # absent/null/unknown status) — decide
                                           # those by hand. Rows without
                                           # created_at are counted, NEVER
                                           # fabricated. DRY RUN by default;
                                           # --apply rewrites tasks.jsonl in ONE
                                           # guarded atomic pass. EXITS 0 in both
                                           # modes (validate owns exit semantics).

# drifted EVENT IDS, events.jsonl (DF-BOARDCTL-38, in v0.1.11)
boardctl -C R normalize-board --repair-events
                                           # renumbers descending event ids to
                                           # ascending (running max + 1), stages
                                           # events.jsonl.renumbered.jsonl in
                                           # dry-run; --apply rewrites the file.
                                           # PROVEN on a 700-event board: 473
                                           # fixed, validate 418 err -> 11, 0
                                           # descend. DF-BOARDCTL-44: the repair
                                           # is now byte-level surgery — ONLY the
                                           # id value token changes; key order,
                                           # separator spacing, double spaces in
                                           # string values and ints >2^53 stay
                                           # verbatim (see README). Still lacks
                                           # duplicate lookahead (DF-BOARDCTL-45).

# pre-commit board lint (run 15, v0.1.8+, BT-054)
boardctl -C R install [--hook-path P] [--timeout S] [--dry-run]
       [--fleet PAT] [--fleet-root DIR] [--lint-mode enforce|warn]
                                           # writes .git/hooks/pre-commit (or
                                           # --hook-path P) with a managed
                                           # `boardctl validate` block.
                                           # --timeout S caps validate at S
                                           # seconds (default 30, min 1): a
                                           # slow/missing/wedged boardctl
                                           # SKIPS (never wedges commits);
                                           # timeout(1) required. --dry-run
                                           # prints the hook block (useful to
                                           # inspect an existing install's
                                           # chaining). Chained installs
                                           # (gitreins + board-lint) honor
                                           # BOTH exit statuses.
                                           # --fleet PAT rolls out the same
                                           # hook to every repo under
                                           # --fleet-root (default $HOME)
                                           # matching PAT (comma-separated
                                           # globs/paths); fleet mode REFUSES
                                           # -C/--hook-path, honors the rest.
                                           # --lint-mode warn makes a validate
                                           # failure print a WARN-ONLY banner
                                           # and ALLOW the commit (default
                                           # enforce blocks); the mode is
                                           # written into every hook, unknown
                                           # values are a usage error.

# crier git-hook intake (BOARDCTL-HOOK-001, spec CRIER-GITHOOK-DISPATCH.md)
boardctl -C R hook install --hook post-commit --crier-url URL \
       --secret-file ~/.config/crier/boardctl.secret [--source-id boardctl]
                                           # appends a delimited managed block
                                           # to .git/hooks/post-commit (never
                                           # rewrites a sibling body; placed
                                           # BEFORE a trailing top-level exit
                                           # so it is reachable). The secret
                                           # file must be 0600 and is re-read
                                           # per dispatch; it is never in the
                                           # hook body and never logged.
boardctl -C R hook install --hook post-merge ... --dry-run
                                           # print the exact block, write nothing
boardctl -C R hook doctor                   # per hook: installed / marker
                                           # present / marker reachable /
                                           # crier reachable / secret 0600,
                                           # plus spool depth, last delivery
                                           # and the dead-letter census.
                                           # exit 1 names every failure.
boardctl -C R hook dispatch --hook post-commit
                                           # post-commit diffs HEAD^..HEAD,
                                           # post-merge diffs ORIG_HEAD..HEAD;
                                           # each ADDED/SEEN pending non-fixture
                                           # row POSTs signed (X-Crier-Timestamp
                                           # + sha256=HMAC(secret, timestamp.body))
                                           # with Idempotency-Key
                                           # boardctl:<id>:<content-hash>.
                                           # ALWAYS exits 0: failures spool;
                                           # after 3 attempts a row becomes a
                                           # dead-letter record (never silent).
boardctl -C R hook flush [--dry-run]        # drain the spool on demand
boardctl -C R hook uninstall --hook post-commit
                                           # removes ONLY the managed block;
                                           # the sibling body is restored
                                           # byte-identically. A second
                                           # uninstall exits 1.

# report surface (BT-020..022 — details + pitfalls in "Report surface" below)
boardctl -C R render -o report.html        # self-contained HTML report:
                                           # read-only, zero external assets
boardctl -C R import r.json --dry-run      # import a report export into the
                                           # board; --dry-run first, always
boardctl serve --addr 127.0.0.1:8787       # loopback-only report uploader
                                           # (non-loopback --addr refused,
                                           # exit 2)
```

## Write vocabularies (all enforced since BT-007)

- `--status`: `failed, pending, in_progress, review, blocked, complete` —
  anything else rejected with exit 1. (Reads: `dispatched` is tolerated as a
  non-writable scheduler state on live boards — `list`/`show`/`stats` pass it
  through and finding-fingerprint dedupe counts it as an OPEN row, while
  `validate` still reports it off-vocabulary. It is never a legal write.)
- `--guard`: `{PASS,FAIL,SKIP}`; `--ci`: `{GREEN,RED,SKIP}` — junk values
  rejected at write (BT-007 closed the old accept-anything hole; trust
  these fields on boards written by recent binaries).
- `--priority`: `P0..P5` — bare `0`–`5` are normalized to `P0`–`P5`
  automatically; `P9`-style out-of-vocab values are rejected. CREATE-side
  default is lane-dependent (BT-071): paperwork lanes default BELOW the
  operational ones — `-review` → P4, `-docs`/`-readme` → P5, everything
  else (primary, `-qa`, `-pm`, `-sync`) → P2. An explicit `--priority`
  always wins; `update` never invents a default.
- `--depends-on`: every referenced id must already exist as a task, or the
  create/update aborts (create the dependency task first).
- Header counters (`--set-ticks-total`, `--set-ticks-idle`, ...): negative
  values rejected — counters must be `>= 0`.
- `--worktree` / `--branch` / `--session` (create and update): free-form
  values — `--worktree` is the absolute path of the git worktree the task is
  built in, `--branch` its branch, `--session` the Hermes session id that
  worked the row (repeatable; the array is REPLACED wholesale, never merged).
  They are change flags for `update` and are refused in combination with
  `--normalize`.
- `--normalize` (update, key drift): renames a known alias key to canon
  (`why` -> `reasoning`). On a dual-key row (alias + canonical both present)
  it refuses; the named remedy `--normalize --drop-conflicting-alias`
  (BT-111, shipped v0.9.0) drops the legacy alias key while the canonical
  key keeps its value and position.
- `--title` (create and update, BT-060): free text, no vocabulary. On update
  an omitted `--title` leaves the row untouched; a title rewrite appends the
  `task_updated` event. If `validate` warns that a title's Pn token
  disagrees with the row's `priority` field, the priority FIELD wins — fix
  with `update <id> --title ...` (or `--priority` if the field is the stale
  half) instead of hand-editing tasks.jsonl.
- `--acceptance-criteria` (create and update, DF-BOARDCTL-50): the
  dispatchability field — foremen will not dispatch a row without it. Free
  text; multi-line values stay ONE JSON string on one physical row line.
  Omitted = the key is NOT written (no empty/null placeholder, and `create`
  never neutral-mirrors it from the preceding row); on `update` a named flag
  REPLACES the row's criteria. This is the sanctioned path for the field —
  do not hand-edit tasks.jsonl for it.
- `event --type`: must be one of the 18 enumerated event types (DOC-27 —
  the complete vocabulary, alphabetical; the CLI refuses unknown values
  with `not in vocabulary {…}`):
  - Board lifecycle: `board_bootstrap`, `board_init`, `board_migration`
  - Task lifecycle: `task_added`, `task_created`, `task_dispatched`,
    `task_started`, `task_updated`, `task_evidence`, `task_completed`,
    `task_verified`
  - Operational: `audit`, `tick`, `idle`, `dogfood`, `e2e_verified`,
    `spec_created`, `worker_dispatched`

  Legacy free-form `event_type` rows already on a board are not flagged by
  `validate`; only new writes are restricted.
- `event --tick N` / `--no-tick-write`: by default the tick also rewrites
  the header `ticks_total` to `max(old, N)`; `--no-tick-write` skips that
  rewrite, so the counter can go stale and `doctor` fails its drift check
  until `header --set-ticks-total` catches up.

## Gates are real code (run 17)

The repo's quality gates are Go packages under `internal/`, not shell
incantations — run them, don't re-implement them:

```bash
make fmt-check                           # gofmt conformance over cmd/ + internal/
make version-check                       # README release-pin agreement
VERSION_TAG=vX.Y.Z make version-check    # ... plus CURRENCY vs the tag being cut
make spec-check     # docs/muster/openapi.yaml == serve wiring (BT-062)
make vuln-check     # govulncheck exit contract: 0 clean / 3 findings / else TOOL-ERROR
                      # VULNCHECK_STRICT_SCANNER=1 turns banner-less -version into a hard fail
go test ./internal/workflowcheck         # Makefile PLATFORMS == CI platforms, order counts
make build          # stamps main.buildCommit -> freshness gate at CLI runtime
```

Tamper-proven 2026-09-28 (run 17): a misformatted file fails fmtcheck on all
surfaces naming the file; a stale README pin fails currency mode quoting each
stale surface; a renamed operationId or a deleted path block fails speccheck
naming both sides + the regen command; a platform swap fails workflowcheck
with both lists; a broken scan (non-0/3 exit) fails vulncheck as TOOL-ERROR,
never a pass; a stale binary warns on every CLI call until rebuilt (silence
switch: `BOARDCTL_SKIP_FRESHNESS=1`). `go run ./cmd/gendocs` regenerates the
OpenAPI spec deterministically — after any serve/describe change; never
hand-edit the yaml.

## Damaged-board recovery — `--skip-bad-lines` and `validate --repair` (run 18)

One unparseable line makes every default read of a board exit 1 (correct: a
silent partial board is worse than a loud one). `show` joins the tolerant-read
surface (`--skip-bad-lines`, run 21): add the flag to read one row off the
damaged board — its line prints when it parses while the `SKIPPED-LINES`
evidence block rides stderr and the exit stays 1 until the board is repaired.
The recovery loop, proven
end-to-end on synthetic damage replicating all three historical fleet dialects
(helios raw-newline split rows, consensus truncated rows, ring-runner banner
lines):

```bash
boardctl -C R show <ID> --skip-bad-lines   # read one row off a damaged board:
                                           # its line prints when it parses,
                                           # every skipped line a SKIPPED-LINES
                                           # block on stderr (file, 1-based
                                           # line, parse error, snippet);
                                           # exit stays 1 while anything was
                                           # skipped — degraded output must
                                           # not read as success. The damaged
                                           # line itself yields no row (show
                                           # reports task not found for it);
                                           # compose with --events freely
boardctl -C R validate --skip-bad-lines   # census: salvageable rows validated,
                                          # each skipped line an [error] with the
                                          # parse error + 120-rune snippet + line
                                          # number; SKIPPED-LINES block on stderr;
                                          # exit 1 (degraded data must not read as
                                          # success)
boardctl -C R validate --repair           # re-serializes every salvageable row
                                          # into <boarddir>/tasks.rewritten.jsonl,
                                          # proves tasks.jsonl byte-identical,
                                          # prints salvaged/dropped counts with
                                          # dropped line numbers, exit 0
diff R/.coding-hermes/board/tasks.jsonl R/.coding-hermes/board/tasks.rewritten.jsonl
# read the dropped-line numbers; if it looks right, swap BY HAND:
cp R/.coding-hermes/board/tasks.rewritten.jsonl R/.coding-hermes/board/tasks.jsonl
boardctl -C R validate                    # expect RESULT: OK
```

Rules that are real (verified live + on a fresh bunker box with the published
v0.1.9 binary):

- `tasks.jsonl` is NEVER modified by `--repair`; the original board is
  byte-identical before/after (sha256-checked in the run).
- A row SPLIT across lines by a raw newline is dropped, not rejoined — each
  half is its own skipped line. Repair is conservative; rebuild split rows by
  hand from the two snippets.
- Banner lines and truncated rows drop cleanly with their line numbers; the
  evidence block is usually enough to identify the damage cause.
- `--repair` is absent from the README (REVIEW-BOARDCTL-011) — the
  SKIPPED-LINES error names it; this skill section is the full documentation
  until the README lands it.
- Fleet state 2026-09-29: zero unparseable lines on every enabled board — the
  09-22 damage population (helios/consensus/ring-runner) is repaired; treat
  any new damaged board as fresh damage, not legacy debt.

## Common pitfalls

1. **Bootstrap with `boardctl init` (BT-005, four files since BT-016).**
   `boardctl init --project X` in an empty repo writes `tasks.jsonl` +
   `events.jsonl` + `board.jsonl` + `fixtures.jsonl` (with the fleet
   NEVER-DONE perpetual fixture row) under `.coding-hermes/board/` and
   exits 0. Re-running is a no-clobber no-op (exit 0). `create` on the
   empty board works too and emits the full default row schema — no
   copying files from other boards, no hand-seeding needed.
2. **Task ids are machine keys — writes enforce the fleet format (fixed after
   BT-023).** `create --id "bad id!"` exits 1 (`^[A-Z][A-Z0-9]+(-[A-Z0-9]+)+$`);
   `--force` writes it anyway for legacy junk. `validate` stays silent about
   ids already on a board (legacy boards must not newly fail); `doctor`
   itemizes them as warnings. NEVER recycle an id across cycles: QA lanes
   that refile `QA-X-1` each cycle instead of advancing produce boards with
   6 DISTINCT findings under one id (asce, ai_plays_poke, hivemind-work,
   dexdat-memory, speclang, 2026-09-22) — validate errors, and dedupe-board
   correctly refuses to collapse them because fingerprints are over text,
   not ids. Always mint a fresh id for a new finding.
3. **`update --commit-hash` stays on the task row (BT-024 fixed).** The
   header's `last_commit` drift pointer moves only via
   `header --set-last-commit`; keep the two apart when writing tooling.
4. **`validate` enforces a status vocabulary the fleet doesn't fully
   speak (BT-025).** Real foreman rows with `todo`/`done`/`open` produce
   ERRORs (exit 1) — on boards with legacy statuses, treat validate's
   status errors as an alias-policy question, not data corruption.
5. **tasks.jsonl-only boards refuse with a precise error (BT-026 fixed).**
   The message names the missing events.jsonl and the exit is 2. Treat it
   as board-not-found (the board is not a board without its audit trail).
   Related, CORRECTED 2026-09-22: the old note here claimed the legacy
   pretty-printed boards were "valid-on-disk, jq-readable". They are NOT —
   jq fails on all of them (helios: raw newlines inside strings; consensus:
   truncated rows; ring-runner: a bunker banner pasted mid-row). All-or-
   nothing parse failure on one bad line is correct; never rewrite those
   boards by hand (fleet law) — wait for a repair path (DF-BOARDCTL-9).
   A duplicate-id row makes EVERY read of the board exit 1 until the ids
   are fixed — no flag skips it (by design).
6. **`create` mirrors the LAST row's schema.** On boards with legacy rows your
   new row inherits their key style — that's a feature (byte-stable diffs),
   but check `stats` output for `(none)` status groups after creating on
   odd boards. Exception: `deferred` and `acceptance_criteria` are NEVER
   neutral-mirrored — when the flag is omitted those keys are absent from the
   new row, whatever the mirrored row carried.
7. **Topology B (header on line 1 of tasks.jsonl) is fully writable
   (BT-010).** `create` appends after the header line, `update` rewrites the
   row and bumps the header's `last_commit`, events append normally. The
   old stale-`board.db` write dead-end is gone. Migrating to topology A
   (splitting line 1 into `board.jsonl`) is now an optional manual step,
   not a requirement. Note: `init` still refuses on an existing topology-B
   board (it's for fresh boards only) — and tells you topology B is
   writable when it does.
8. **Prefer `create`/`update` over hand-editing tasks.jsonl.** `update` also
   writes the audit event and keeps `updated_at` coherent; hand edits skip
   the event trail and can mix serialization styles.
9. **`doctor` is your preflight.** It catches tracked `.db`/`.parquet` caches,
   header counter drift, and fixture orphans in ~0.02s on real fleet boards.
   And never `git add -A` a board COPY — an untracked `board.db` rides
   along and doctor (correctly) fails the copy.
10. **After a DUPLICATE-SUPPRESSED refusal, remediate via CREATE, not
    update.** `--evidence-run-id RUN` exists on `create` only — re-running
    the same create with it appends a task_evidence event on the existing
    row (exit 0). `update` rejects the flag (README wording fixed by
    DF-BOARDCTL-11). `--force` files a deliberate fingerprinted variant.
11. **Fleet-wide sweeps are free — run them.** validate across all ~53 live
    fleet boards costs ~624ms total (v0.1.7, 2026-09-22); per-board cost is
    ~1ms/100 rows and process startup dominates. A sweep is the cheapest
    integrity ritual available and it found real debt on day one.
12. **dedupe-board dry-run groups=[] can be the CORRECT answer.** Same id on
    N rows with different titles/reasoning = different findings (fingerprint
    is sha over normalized title+reasoning). Never force it; fix the lane that
    recycled the id (see pitfall 2).
13. **`version`'s tag string is not provenance — check `go version -m` before
    trusting a locally-built or offline-cut binary (run 16, DF-BOARDCTL-16).**
    On hosts where the build path is nested under another git repo (here: a
    `.git` directory at `$HOME`), Go stamps binaries built from linked
    worktrees with the OUTER repo's HEAD + `vcs.modified=true`; sha256 and
    the `version` string still pass. After any offline `make release`, run
    `make install-check RELEASE_TAG=<tag>` — it is the only gate that reads
    build provenance (module version, vcs.modified, revision ancestry).
    Builds from the main checkout stamp correctly; CI stamps clean.
14. **`version-check` enforces README *agreement*, not *currency* (run 16,
    DF-BOARDCTL-17).** The gate has no input for the tag you are cutting, so
    moving the README surfaces before `make version-check` is procedure, not
    enforcement — skipping it leaves every gate green while the install URLs
    keep fetching the previous release. (Drift fails loudly once present.)
15. **`sha256sum -c --ignore-missing` exits 0 when zero files matched (run 16,
    DF-BOARDCTL-18).** "no file was verified" is exit 0, not an error —
    `make install` stays sound only because its exact-asset-name pre-check
    runs before the checksum. If you re-implement the gate, count OK lines.
    (Run-17 note: the zero-match hole is now hardened in the Makefile — the
    gate fails loudly when the checksum step verifies ZERO files.)
16. **speccheck's parity scope is routes/operationIds/servers[].url — not
    prose (run 17).** Editing an operation's `summary` in openapi.yaml passes
    the gate by design (matches its doc comment). Structural drift — a
    renamed operationId, a deleted path block — fails loudly naming both
    sides and the regen command. Summary-level parity would be a new gate,
    not a bug in this one.
17. **CI wiring of fmtcheck/versioncheck/speccheck is unverified (run 17,
    DF-BOARDCTL-19).** vulncheck asserts its ci.yml step (govulncheck pin)
    and workflowcheck parses the workflow — but nothing fails when the
    Gofmt / Version-check / Spec-check steps are deleted from ci.yml (proven:
    `go test ./...` and all make targets stay green with the steps gone).
    Until DF-BOARDCTL-19 closes, "the CI runs it" is a README claim for those
    three gates — check the workflow file when gate coverage matters.
    Related (run 17, DF-BOARDCTL-20): a local `make vuln-check` never checks
    WHICH govulncheck version is on PATH — only CI's install step is pinned.

18. **A row marked `complete` means the fix is claimed, not that main has it
    (run 18, DF-BOARDCTL-22).** The overnight wave closed DF-BOARDCTL-19/20,
    BT-064 and REVIEW-BOARDCTL-009 via a board-only commit while all three
    fixes sat unmerged on `wt/` branches — every original probe still failed
    at the commit main served. Verify a closure at the commit MAIN actually
    serves (`git rev-parse origin/main`), re-running the row's original
    probe; the probes are cheap (a 20-line tamper script, two curls, a stub
    on PATH). Also: a board-only closure commit can carry a misleading
    message ("removed duplicate rows" = 4 status flips) — read the numstat,
    not the subject. And a wave can RE-DISPATCH ids that already read
    complete, double-booking workers on closed rows.
19. **The vulncheck version pin has a banner-less blind spot (run 18,
    DF-BOARDCTL-23).** `CheckVersion` (wt/BT-064) refuses a parseable wrong
    version (`Scanner: govulncheck@v0.0.9` -> gate fails, message names
    expected/actual/fix) but SKIPS a binary whose `-version` output lacks the
    `Scanner:` line — a stub or reimplementation defeats the pin by staying
    silent. Real govulncheck prints the line; treat silent `-version` output
    from any wrapper as unverified. (Applies once BT-064 merges; today even
    the parseable case is unenforced on main.)
20. **Umbrella aggregates trust per-board stats blindly (run 22,
    DF-BOARDCTL-34).** `umbrella --stats` sums `st.Priority` with no
    vocabulary re-check, so a corrupt embedded-JSON priority on any child
    board becomes its own bucket in the per-repo AND grand-total maps
    (`P1","source":"qa-dagger  1`). Read `--stats` buckets as advisory;
    cross-check odd keys against `umbrella --validate` warnings.
    `--list` takes no `--status` either (DF-BOARDCTL-37) — filter with jq
    over `--json` when you need "pending across all boards".
21. **Doctor's tracked-set check guards git history, not disk truth (run 22,
    DF-BOARDCTL-35).** It switches over `git ls-files` output only; an
    UNTRACKED `board.db` regenerated by a local writer sits invisible while
    README says the JSONL are the board. Grep for cache fossils by hand
    (`ls .coding-hermes/board/`) until the untracked-warning lands.
22. **Expect the child board's dialect, not yours (run 22, DF-BOARDCTL-36).**
    A 369-row board speaking its own key/status dialect yields ~600 validate
    warnings under `umbrella --validate` — exit still OK, all warn-level.
    Skim the summary line (`drift N row(s)`), don't read every warning.

## Report surface — `render`, `serve`, `import`

Added BT-020..022; dogfooded 2026-09-20 and found rough. Use it, but know its
shape before you trust a number.

```bash
boardctl -C R render -o report.html                 # self-contained HTML, no network
boardctl -C R render -o r.html --tz America/Bogota  # --tz: report timezone (IANA name);
                                                    # default machine local; pin for
                                                    # reproducible output
boardctl -C R render -o r.html --json r.json        # ALSO emit the payload
boardctl render -C R -o -                           # -o - writes HTML to stdout
boardctl serve --addr 127.0.0.1:8787                # loopback-only uploader
boardctl serve --addr 127.0.0.1:8787 -C ~/myrepo    # -C board prepended to every report
boardctl -C R import r.json --dry-run               # report -> board, plan only
boardctl -C R import r.json --renumber              # same-id-DIFFERENT-content rows are
                                                    # appended under the next free
                                                    # fleet-style id instead of skipped
                                                    # (preview with --dry-run --renumber)
```

BT-075 added a read-only web UI inside `serve` (added 2026-10-02):

- `GET /ui` — one self-contained page listing every loaded board: rows,
  validation findings (pill + verbatim census), analytics, event timeline.
  Everything shown is a SNAPSHOT (loaded at `-C` resolve or upload); file
  edits after load do not show until a re-upload or restart. Zero write
  surfaces — repairs stay CLI (`update --normalize`, `sweep-status --apply`).
- `GET /api/boards` — loaded boards (+ additive `validate_pill`,
  `loaded_at`); `GET /api/board/{slug}` — one board's full read model;
  `GET /api/events/{slug}` — event rows with the detail ladder already
  applied (JSON-string and base64-wrapped details arrive DECODED). Unknown
  slug: JSON 404. The route set is exactly `GET /`, `POST /`,
  `GET /api/boards`, `GET /ui`, `GET /api/board/{slug}`,
  `GET /api/events/{slug}`; docs/muster/openapi.yaml describes all six
  operations (regenerate with `go run ./cmd/gendocs` after serve changes).

Rules that are real (verified):

- `render` is **read-only** and **self-contained** — sha256 of the board files is
  unchanged after render + serve upload, and the HTML has zero external
  `src`/`href` (no CDN, no fonts, no chart libs).
- `serve` refuses any non-loopback `--addr` with **exit 2** (no auth, no TLS — it
  must never leave the machine).
- `import` refuses a **board-name mismatch** (`export is for board "X"; target
  board is "Y"`) and is a no-op when rows are identical. Always `--dry-run` first.
- Fixture rows (`NEVER-DONE`, `fixtures.jsonl` membership, `perpetual:true`) are
  **excluded** from the report's counts — so report `tasks` is one less than
  `wc -l tasks.jsonl` when the perpetual fixture exists. That is correct, not drift.

**Pitfalls that will burn you (measured 2026-09-20, rows DF-BOARDCTL-1..6):**

- **Read the report's charts with suspicion.** `derived.burndown` ships as
  `{window, open}` while `derived.burnup` ships as `{window, days, cum}`; the
  template asks both for `.days`, so the **burndown panel shows "no tasks yet" on
  every report**, even a 42-task board. Check `--json` output, not the picture.
  (DF-BOARDCTL-1)
- **`velocity` can under-report by 2x.** It counts row timestamps only
  (`completed_at`, else `updated_at`); completions recorded only as a
  `task_completed` event are invisible to it. crier: 391 complete rows vs 199 in
  velocity. Never read velocity as "work delivered" without cross-checking
  `derived.complete_count`. (DF-BOARDCTL-4)
- **The data-quality footnote is not per-board in `serve` reports.**
  `completed_no_done_ids` is a payload-level union across every uploaded board,
  so a multi-board report shows another board's ids under one board's view.
  (DF-BOARDCTL-5)
- **`serve` accumulates uploads for the life of the process.** Re-uploading the
  same zip duplicates boards in the report, the compare table and `/api/boards`;
  there is no reset short of restarting. Upload once, or restart between runs.
  The `-C` board also appears twice even before any upload. (DF-BOARDCTL-2)
- **The `-0500` timestamp dialect is written but not read.** `internal/board`
  detects and preserves `2026-09-18T03:47:31-0500`, while the report parser's
  layout list accepts only `Z`/`+00:00` forms — those rows land in
  `parse_warnings.timestamp_excluded` and drop out of every time metric. Check
  `timestamp_excluded` before trusting any time series on a board you did not
  create. (DF-BOARDCTL-3)
- `boardctl <cmd> --help` exits **1** (only the bare `help`/`--help` exits 0).

**Verify a report before quoting it:** render with `--json`, then check that
`derived.complete_count` and the velocity total agree, and that
`parse_warnings.timestamp_excluded` is 0 (or explain it). Two numbers describing
the same board that disagree means one of them is lying.

## Minimal task-row schema (reference only)

`init` and `create` handle bootstrapping (BT-005), so hand-seeding is no
longer needed — kept here as a reference for what a minimal row looks like:

```json
{"id":"FIRST-1","title":"First task","status":"pending","priority":"P2","created_at":"2026-09-04 09:00:00"}
```

Plus empty `events.jsonl` and a one-line `board.jsonl`:
`{"project":"p","namespace":"ns","version":1,"ticks_total":0,"ticks_idle":0,"cooldown_s":21600,"last_commit":""}`

## CI

The repo has a GitHub Actions workflow since BT-004: build + vet + test on
every push/PR (recent runs green). `boardctl validate` is fast and strict
enough to gate any PR that touches `.coding-hermes/` — a malformed board
fails the workflow.

## Performance envelope (measured 2026-09-04, re-verified 2026-09-22 on v0.1.7)

0.01–0.04s for stats/list/validate/doctor on the largest real fleet boards
(259–1163 rows; 43.0ms ± 1.8 validate on the 1163-row hermes-dagger board).
Render of a 53-task board: 13.6ms ± 0.8. Full 53-board fleet sweep: ~624ms.
Boards are tiny; there is no need to batch or cache.

### Run-20 lessons (2026-10-09, BT-076/077/UI surface)

- `create --deferred` / `update --deferred true|false` are HEAD-only until the next
  release; the README quickstart's Current-release pin (v0.1.10) rejects both flags.
  On any checkout, verify flag availability against `boardctl <cmd> --help`, not the
  README. **Superseded at HEAD by run 28:** a bare `--deferred` is now REFUSED —
  the flag requires `--defer-reason` (DEFER-EVIDENCE, 1cda136); the recipe above
  this section is the working one.
- Plural association flags (`--pull-request`, `--assoc-branch`, `--assoc-worktree`)
  merge ONE dimension per invocation; combining dimensions in a single update is a
  usage error. Repeatable: each flag instance appends/merges one element; duplicate
  elements are kept once; singular worktree/branch and other dimensions survive.
- `update --deferred false` REMOVES the `deferred` key entirely (DF-BOARDCTL-29,
  commit 4ab5527); the row is byte-identical to one that was never deferred.
- Hand-edited non-boolean `deferred` values validate as WARN (treated as not
  deferred) — the report parser flags unparseable created_at/timestamps the same
  way; validate does NOT warn on unparseable created_at (gap filed DF-BOARDCTL-27).
- `serve` takes `--addr 127.0.0.1:PORT`, not `--port`. Verify the port you curl is
  actually boardctl's (`ss -ltnp`) — shared dev hosts carry foreign listeners.
- `serve /ui` is the fastest integrity cross-check for a board: upload the folder or
  zip, read the parse-warning notes panel, and compare TASKS/OPEN/COMPLETE against
  an independent `jq` census before trusting any report number.

### Run-21 lessons (2026-10-12, dedupe-board --by-id surface)

- `dedupe-board --by-id --apply` is verified correct end-to-end: closes exactly
  the later duplicate lines (status=complete, `superseded_by`, worker_summary
  naming the kept LINE number), one audit event per closed line, terminal
  later lines untouched, untouched lines byte-identical, idempotent on re-run.
  Apply it to a SCRATCH copy first anyway — validate stays red after the
  repair (DF-BOARDCTL-31), so you cannot use validate to confirm the repair.
- The repair does NOT clear validate's duplicate-id errors — a later duplicate
  carrying `superseded_by` still fails `duplicate task id` (DF-BOARDCTL-31).
  Until that lands, a repaired board still fails an enforce-mode board-lint
  hook; treat validate's duplicate-id errors on a repaired board as resolved
  by checking `superseded_by` yourself (grep the board).
- `recycled ids: N` in the summary counts ids with duplicate LINES, not
  actionable groups. `N` then `nothing to do` is the all-already-terminal
  case (bunker board: 4 recycled, 0 groups) — not a contradiction in the
  engine, but read `--json` groups to see what would actually close
  (DF-BOARDCTL-32).
- `--json` reports per-id `already_terminal_lines` only inside actionable
  groups; ids whose later lines are ALL terminal never appear in `groups` —
  the 4-vs-1 gap on lore (3 recycled ids invisible) is that omission
  (DF-BOARDCTL-32).
- The `--lanes` refusal exits 0 in text mode, 2 in JSON mode (DF-BOARDCTL-33).

### Run-23 lessons (2026-10-16, repair-chain re-proof at HEAD + composition)

- The 10-14 fixes are all live and verified under real use: `--by-id` census now
  says "20 recycled id(s), all later lines already terminal (no files written)"
  after apply (DF-BOARDCTL-32); `--lanes` refusal exits 2 in BOTH modes
  (DF-BOARDCTL-33); `superseded_by`-carrying later duplicates grade as WARN
  naming the closed line, exit 0 — validate can confirm a by-id repair again
  (DF-BOARDCTL-31); umbrella `--list --status a,b` works with aliases and exit 2
  on unknown status (DF-BOARDCTL-37); umbrella --stats excludes off-vocabulary
  embedded-JSON priorities (DF-BOARDCTL-34).
- COMPOSITION recipe for a foreign dialect board (proven on a real 395-row
  task-router board): `dedupe-board --by-id --apply` (closes actionable dup
  lines) → `boardctl normalize-board` dry-run (10 mechanical repairs offered,
  6 REFUSED with reasons — never guess a status) → `normalize-board --apply` →
  `boardctl validate` and READ THE ERROR CLASSES: terminal duplicate-id lines
  stay by scope, "superseded" statuses need a human decision, and legacy
  events.jsonl id-descend errors had NO repair verb at that time (DF-BOARDCTL-38
  — since shipped as `normalize-board --repair-events`, proven in run 25) — a
  red validate after a correct chain is classified, not a failure of the chain.
- normalize-board's default pass touches tasks.jsonl only; event-id drift is
  repaired by the SAME command with `--repair-events` (see the run-25 lessons
  below — DF-BOARDCTL-38 shipped and is in v0.1.11, so the old "event ids are
  out of scope for every verb" line is no longer true).
- RELEASE TRAP — RESOLVED as of v0.1.11 (2026-10-18), keep the habit: the
  README's "Current release" line must name an asset that actually carries the
  verb you are about to drive. Run 25 verified v0.1.11 ships `normalize-board`
  and `--repair-events`; the run-20/23 gap (v0.1.10 rejected them) is closed.
  Still check `boardctl version` against the README pin before driving a
  newly-documented verb — the risk is now cut cadence, not stale docs.
- Exit-code capture: probe exit codes with a single direct command and `$?` —
  capture indirection through leg scripts has read rc=0 off an unknown-command
  failure. (DF-BOARDCTL-40 was closed as premise-false for this reason: v0.1.10
  does exit 2 on an unknown command.) In scripts, check output text, not exit
  code, for the refusal — or pass `--json`.

### Run-25 lessons (2026-10-23, `--repair-events` under real use)

- `--repair-events` WORKS and its staging contract holds: on a real 700-event
  board (473 descending ids) the dry-run wrote only `events.jsonl.renumbered.jsonl`,
  `--apply` landed bytes identical to the staged file, and validate went from
  418 errors (407 descend) to 11 (0 descend) with the residual class untouched.
- **But renumbered lines are re-serialized, so non-id fields move
  (DF-BOARDCTL-44).** Every number on the line becomes a float64
  (`9007199254740993` → `9007199254740992`), keys re-sort alphabetically, and a
  `bytes.ReplaceAll("  ", " ")` style fix collapses double spaces INSIDE string
  values — a recorded `detail` command and a `title` both came out changed.
  If the audit trail's byte fidelity matters to you: keep a copy of
  `events.jsonl` before `--apply`, and diff field-by-field, not by eye. This is
  a live artifact-level defect in v0.1.11 too, not a HEAD-only one.
- Renumbering has no lookahead (DF-BOARDCTL-45): `runningMax+1` can equal an id
  a later line already carries, the report still prints `duplicate ids: 0`
  (it counted the input), and validate only warns. Re-run `validate` after apply
  and read the duplicate warnings, not the census.
- One unparseable line blocks the repair verbs (DF-BOARDCTL-46/47): with a
  duplicate-key row present, `normalize-board` aborts without naming a remedy,
  and `normalize-board --skip-bad-lines` degrades and then refuses to write.
  (The run-25 line "`umbrella` has NO `--skip-bad-lines`" is stale — the flag
  has since shipped, DF-BOARDCTL-47.) `umbrella` has two explicit line-level
  modes: DEFAULT is fail-closed — the FIRST unparseable line in ANY child
  board aborts the whole view with that board's file and line (exit 1, no
  partial output) — while `umbrella --skip-bad-lines` degrades with evidence:
  every parseable row from every healthy board is still counted/listed, each
  unparseable line is reported on stderr as a SKIPPED-LINES block (<repo>,
  file, line, parse error, snippet), and the command still exits 1, so a
  degraded view never reads as clean success. The path that works for
  repairing the damaged row itself is unchanged: `validate --repair` →
  review `tasks.rewritten.jsonl` → swap by hand → re-run normalize-board.
- Timings (warm p50, 700-event board, loaded host): validate 84.6 ms, stats
  55.9 ms, list 56.1 ms, show 72.5 ms, repair-events dry-run 93.0 ms; cold on a
  fresh box 87.5 ms. Fast enough that no perf work is warranted.
- The audit event preserves title+reasoning verbatim; finding text stored in a
  custom row field (e.g. lore's `releng_note`) is preserved on the closed ROW
  but NOT quoted into the event log. If a lane's finding text lives outside
  title/reasoning, capture it before applying (DF-BOARDCTL-31 scope note).
- Install (fresh box, verified): source-only entrypoint — stage the module
  tree (go.mod/go.sum + cmd/ + internal/), `go install ./cmd/dedupe-board`.
  Cold: 21.7s including a Go toolchain download; the binary alone is ~2MB of
  source, stdlib-only.

### Run-25b lessons (2026-10-23, rewrites vs a live board)

- **Rewrite verbs hold the write lock for their whole window (fixed).**
  `normalize-board --apply`, `normalize-board --repair-events --apply` and
  `dedupe-board --by-id` used to read and plan the whole file and take the
  write lock only for the final write, so anything appended in between was
  discarded by the rewrite (DF-BOARDCTL-48/49: 160/160 concurrent creates
  lost, 5/5 appended events lost, both binaries). They now classify INSIDE
  the guard, and `--repair-events` replaces `events.jsonl` atomically
  (temp file + rename) instead of `os.WriteFile`. An append issued while a
  repair runs queues on the guard and lands after the rewrite — it survives.
  Binaries built before this fix (including v0.1.11) still lose it: check
  `boardctl version` before repairing a board a lane is writing.
- **The loss was invisible while it existed.** `validate` and `doctor` return
  rc=0 even on a board a pre-fix rewrite damaged — the vanished row leaves an
  orphan `task_created` event and nothing reconciles it. If you repaired a
  board with a pre-fix binary while a lane was writing, reconcile the event
  trail against the rows afterwards; a green validate proves nothing there.
  Pre-fix fallback: copy the board to a scratch dir, repair there, and swap
  the file while writers are frozen.
- **The window is proportional to board size** (measured: 16 ms at 1k rows,
  84 ms at 10k, 346 ms at 50k). That is why a big board made the pre-fix race
  easy to hit — and why the repair now holds the guard for that whole stretch
  (writers wait; readers never do).
- **You cannot author `acceptance_criteria` with the CLI** (DF-BOARDCTL-50): no
  `--acceptance-criteria` on `create`/`update`, so a dispatchable row is written
  by hand-editing `tasks.jsonl` — the bypass that produces duplicate ids. When
  you do it, edit exactly the target line, keep every other line byte-identical,
  and re-run `validate` + a duplicate-id census afterwards.
- **Documented surface and release parity are clean as of v0.1.11**: 61
  documented commands give identical exit codes/output on the released asset and
  a HEAD build, and `render -o x.html --json x.json` + `import --renumber`
  round-trips as written. Don't re-chase a docs-vs-artifact gap that this pass
  closed — check the release tag first.


## Run-27 (2026-10-29; tick boardctl-dogfood-2026-10-29-14-26-36) — current HEAD real-use and fresh-machine battery

- Build the probe from a clean clone of the target HEAD before trusting CLI output; the installed binary may be stale and emits a freshness warning.
- The real-user path is: `init` → `create --acceptance-criteria` → `update --evidence-run-id` → `show --events` → `event --tick` → `stats --json` → `validate` → `doctor`. On a fresh scratch board, all returned rc=0 and `validate` reported 0 warnings.
- The current fresh-machine battery can install from source and pass the act CI/resource/error legs while still failing upgrade and network-cut cells. Grade each cell independently; an install OK is not an aggregate battery pass.
- `stats --json` was single-digit milliseconds (7.693 ms cold, 7.512 ms warm p50 over 10 runs on three records), below a user-noticeable threshold; no performance finding was warranted.

## Run-28 (2026-11-08; tick boardctl-dogfood-2026-11-08-04-06-52) — DEFER-EVIDENCE and BOARD-GUARD-003 under real use

Target `1cda136f85e753ea1de006ca79e3966ba9db5034`, HEAD build. Rows filed: DF-BOARDCTL-52..55.

- **A deferral now owes a reason.** `--deferred` on `create`, and `--deferred true` on `update`, are
  REFUSED unless a `--defer-reason` is supplied — nothing is written, rc=1. `--defer-review-by DATE` is
  optional and is NOT validated (any string lands). Un-deferring removes `deferred` + both audit keys.
  Re-deferring a row that already carries a reason works without retyping it.
- **The reason can be set without the deferral.** `create --defer-reason R` (no `--deferred`) succeeds
  and leaves an ACTIONABLE row carrying a reason + re-triage date; `stats` counts it actionable and
  `validate` says nothing. Treat "reason present" as advisory, never as parked — ask `deferred == true`.
  Filed DF-BOARDCTL-55.
  **Superseded at HEAD (post-run 28, see Run-31):** `create --defer-reason` without `--deferred` is
  now REFUSED (rc=1, `--defer-reason and --defer-review-by require --deferred`). On `update` the
  reason alone is still accepted (stamps the field on an actionable row; `validate` warns on
  non-deferred rows carrying the keys).
- **Completion provenance: only the HEX FORMAT is enforced.** `--commit-hash HEAD` and `abc1234` are
  refused, but any 40/64-hex string is accepted — including 40 zeros — and `--evidence-run-id` accepts a
  run id that exists nowhere under `.gitreins/history/`. Verified at HEAD on a real clone: both
  completed rc=0. Do not treat a completed row's `commit_hash` or `evidence` as proof; resolve the sha
  (`git cat-file -e <sha>^{commit}`) and the run dir yourself. Filed DF-BOARDCTL-52.
  **Superseded at HEAD (post-run 28, see Run-31):** the write path now ALSO enforces resolvability
  (`git rev-parse --verify <hash>^{commit}`) and requires the `--evidence-run-id` to name an existing
  `.gitreins/history/` run whose verdict grades this task and this commit. A fabricated 40-hex string
  is now refused on a real clone.
- **Closeout retries are safe.** Repeating `update --status complete …` exits 0 and collapses the
  duplicate status transition without a second completion event, with or without `--force`. Other
  supplied fields are still applied. For a field repair, omit `--status`, for example
  `update <id> --evidence-run-id <run>` or `update <id> --commit-hash <sha>`.
- **Docs lag the guards.** `README:136` still shows `--commit-hash abc1234` and `README:1365` still
  shows a bare `--deferred`; neither DEFER-EVIDENCE flag appears anywhere in README/`docs/`. Run the
  fence you are copying before quoting it (DF-BOARDCTL-54; this skill's own recipe was corrected in the
  same commit).
- **Fresh-machine battery is now green on the cells that used to fail**: upgrade (v0.1.11 → HEAD) and
  network-cut both OK on `bunker-mvp`; `lint` stays INFO because `golangci-lint` is absent on the agent,
  which is NOT a lint pass.
- **Perf still a non-issue**: `stats` 24.5 ms / `list --json` 32.4 ms / `initiatives` 22.9 ms on this
  228-row board; `validate` 182 ms on the 1443-row hermes-dagger board (hyperfine warm). No PERF row.

## Run-29 (2026-11-11; tick boardctl-dogfood-2026-11-11-04-58-53)

- A source-built binary drove a fresh board through `init`, `create`, deferred `create`, `list`, `stats`, `show --events`, `update --note`, `next`, `ready --json`, `direction --json`, `validate`, `doctor`, `render`, and `version --json`; every command exited 0. Deferred work stayed out of `ready` and `actionable` while remaining visible in list/stats.
- The README's literal `--commit-hash abc1234` and bare `--deferred` examples are refused by current guards; both remain covered by DF-BOARDCTL-54 rather than being re-filed.
- Fresh-install source build was proven on bunker-mvp, but the host's shared network namespace/open egress means the install result is isolation-UNVERIFIED. A direct probe observed 21 agent-side rows, including ci-act UNVERIFIED on the vulnerability-check step, but the wrapper's local evidence file retained only two launch rows before teardown; the complete ledger was not persisted. Destroy completed and `info` returned `not_found`.
- `stats --json` completed at 0.00s displayed precision under warm and isolated-HOME arms; the operation was below a user-noticeable threshold, so no PERF row was warranted.

## Typed rows (BT-098) — authoring, filing, and the `--meta` hazard (run 30)

**Declaring a type.** Write `<boarddir>/types.jsonl`, one JSON object per line
(no `boardctl` verb creates it; `init` does not):

```json
{"slug":"release","display":"Release","rev":1,"template":{"title_prefix":"[RELEASE] ","default_priority":"P1","ac_skeleton":"- [ ] artifact built and signed\n- [ ] rollback path verified"},"metadata":[{"name":"channel","type":"enum","required":true,"values":["stable","beta","nightly"],"description":"release channel"},{"name":"source_commit","type":"string","required":true},{"name":"signoffs","type":"list","required":false},{"name":"approval_ticket","type":"ref","ref":"task_id","required":false}]}
```

`slug`, `display` and `metadata[].name` are required; `rev` defaults to 1 and a
repeated slug keeps the LAST line (with a `types --doctor` warning). Field types
are `enum` (needs `values`), `string`, `list`, `ref` (needs `ref`, currently only
`task_id`). A malformed line makes every board verb refuse with
`types.jsonl line N: … — fix the file and re-run (nothing written)`.

**Filing.** `create --id REL-1 --title 1.2.0 --type release --meta channel=stable
--meta source_commit=abc1234 --meta signoffs=a@x,b@x` — the template supplies the
`[RELEASE] ` prefix, priority P1 and the acceptance-criteria skeleton; explicit
`--title/--priority/--acceptance-criteria` win. Lists take ONE comma-separated
value and are stored as JSON arrays. `boardctl types` shows every field, its
type and its required flag. Every conformance gate fires at write time with a
remedy and writes nothing: missing required, enum outside `values`, `ref` to a
non-existent task id, unknown slug, and `update --type` retag that would leave
the row non-conformant (all rc=1).

**The hazard (DF-BOARDCTL-56, open P1).** A later `update <id> --meta <other>=x`
on that row rewrites `detail.metadata` and drops any stored value that is not a
JSON string — `signoffs:["a@x","b@x"]` becomes `signoffs:null`, rc=0, no warning,
and `validate` still says OK. The old value is in neither `tasks.jsonl` nor
`events.jsonl` (task_updated events record only `{"status":…}`), so it is gone.
Cause: `internal/board/write.go:1225-1231` decodes stored metadata through
`map[string]string` and discards the JSON error; `encodeMetadata` then writes
every declared field. Until the fix: set ALL metadata in the create pass, do not
edit metadata afterwards, and re-read `show --json` after any `--meta` write.
`update --status` and `update --note` alone preserve the array byte-for-byte.

**Warning asymmetry (DF-BOARDCTL-58, open P3).** An undeclared `--meta` key
warns at write time only on types that declare at least one field; on a bare
builtin type (`bug`, `task`) the same write is silent and `validate` reports
`BT-098: row … has undeclared metadata key` later.

## Run-30 (2026-11-17; tick boardctl-dogfood-2026-11-17-10-20-34)

- BT-098 typed rows driven end to end on a scratch board (HEAD `0179f5b`, parity
  0/0): template application, list metadata, and all five write-time conformance
  refusals behave as the code promises. Filed: DF-BOARDCTL-56 (P1, `--meta`
  nulls stored lists), -57 (P2, `types` missing from `--help`, types.jsonl
  schema documented only in testdata), -58 (P3, silent undeclared-key write on
  metadata-less types), -59 (P2, coverage floor red + self-contradictory message).
- **`make cover-check` is RED at HEAD**: `total 80.0% of statements (floor 80.0%)`
  then `FAIL total coverage 80.0% is below floor 80.0%`; the raw number is
  79.986683% (10513 statements / 8409 covered) and `%.1f` rounds it up to the
  floor it fails (`internal/covercheck/covercheck.go:258/263`). The same step is
  red on a fresh JIT agent (act, 15.1s) while the identical tree is green on
  GitHub — the floor sits exactly on the achieved value. Read the total from the
  profile with awk, never from the printed line.
- Perf non-finding: `stats` 33.9 ms ± 8.9, `ready --json` 48.8 ms, `validate`
  82.9 ms, `types` 5.6 ms on the 274-row board; on the 546-row task-router board
  0.04–0.08 s wall; flamegraph not justified, no PERF row.
- Install leg on `bunker-mvp` agent `b11919a8` (24 rows, destroyed, key removed):
  fresh-install OK, tests OK, upgrade v0.4.0→HEAD OK, chaos-disconnect OK,
  chaos-resource PASS, chaos-errorpath OK, **ci-pass FAIL (coverage)**, ci-act
  UNVERIFIED, lint INFO, ui INFO, docker/shutdown SKIPPED by the safety gate,
  corruption N/A. Grade install-proven / isolation-UNVERIFIED (net shared).
- Trap: the collector's `.logs` directory can exist but be EMPTY while its ledger
  line claims per-cell logs were saved — pull `qa-logs-*/<cell>.log` with
  `bunker --server <host> exec <agent> -- cat <abs path>` BEFORE destroy.

## Run-31 (2026-11-22; DF-BOARDCTL-54) — the run-28 completion/deferral gaps are closed at the write layer, and the README is machine-checked

- **Completion provenance is now fully enforced.** On a real clone (board outside `os.TempDir()`,
  so the test-environment carve-out does not apply): a fabricated 40-hex `--commit-hash` is REFUSED
  (`is not a resolvable commit: fatal: Needed a single revision`), a completion whose
  `--evidence-run-id` names no `.gitreins/history/` directory is REFUSED, and a run whose
  `verdict.json` grades another task is REFUSED (`evidence run … graded task …`). Do not trust
  `commit_hash`/`evidence` without resolving them — but the write path now refuses the classic
  fabrications up front.
- **The deferral asymmetry flipped on `create`.** `create --defer-reason R` without `--deferred` is
  refused (rc=1); `update --defer-reason R` without flipping the row still succeeds (validate warns
  on non-deferred rows carrying the keys). `update --deferred true` requires `--defer-reason` unless
  the row already stores one (reuse without retyping).
- **The README recipes run.** The two DF-BOARDCTL-54 drifts are fixed at the source: the headline
  completion example stamps `--commit-hash "$(git rev-parse HEAD)"` (a resolvable full hash) and the
  deferred example carries `--defer-reason`/`--defer-review-by`. A mechanical gate
  (`TestREADMEFences` in `cmd/boardctl`, also `make readme-fences`) parses every README fence,
  executes each `boardctl` command against a throwaway git+board environment, and FAILS on any
  non-zero exit that is not an explicitly allowlisted, commented refusal — so README recipe drift
  now breaks `go test ./...` instead of waiting for the next dogfood run.

## Run-31 dogfood (2026-11-23; tick boardctl-dogfood-2026-11-23-14-28-25) — v0.6.0 first-touch

Numbering note: the section above ("Run-31", 2026-11-22, DF-BOARDCTL-54) borrowed the next
label without a dogfood-log entry; this lane's actual run 31 is THIS section (the log's last
numbered run was 30d).

- **`--initiative` program scoping works, but its key is outside the canon (DF-BOARDCTL-061, P2).**
  `create/update --initiative SLUG` writes a singular `initiative` key that
  `internal/board/keys.go` does not sanction (only `initiative_refs`, BT-092). Result: `validate`
  permanently warns `{initiative} outside the declared canon` with `0 fixable`, and
  `update --normalize` answers "already canonical — nothing to rewrite". The product's own board
  warns on BT-091..095 — the rows that implemented the feature. Until fixed: ignore those warnings
  (do NOT hand-rename the key; every reader resolves this spelling) or add `initiative` to
  `sanctionedExtras`.
- **`--repoint-commit` (DF-DIGEST-068) is exactly as advertised.** Refused on a non-complete row
  (rc=1, "nothing written"); on a complete row it rewrites `commit_hash`, appends a disclosure
  note to `foreman_note`, and emits NO event — so a row closeout that leans on events will not
  show a repoint; read the row's note tail instead.
- **Import round-trip is same-board only (DF-BOARDCTL-062, P3).** The README's "round-trips a
  report into another board" sentence contradicts the README-026 mismatch gate: importing an
  export into a board whose identity differs is REFUSED (rc=1, no override flag). The supported
  round-trip is back into the same board (or another copy of the same board), plan-first,
  idempotent (identical rows → 0 written).
- **`make dep-check` is the dependency-currency surface (BT-89).** Report arm rc=0, build-set
  only ("1 of 2 build-set module(s) behind" names the module); `DEP_STRICT=1` exits non-zero.
  Never read graph-wide `go list -m -u all` residue as this repo's debt.
- **Evidence-gate carve-out.** On a /tmp (test-env) board, `--status complete --evidence-run-id
  <fake>` is accepted with only a WARN — documented behavior, not a hole
  (`evidence_gate.go:281-296`); on a real git+gitreins board the same write is refused, and an
  EXISTING run must carry a verdict grading this task and commit (INFRA-LORE-045).
- **Install path (v0.6.0).** `make install` without staged `dist/` assets refuses loudly and
  prints the staging commands (RELEASE-2026-11-16-02) — it never builds from the checkout. With
  assets it sha256-verifies then installs; `make install-check` proves the deployed identity.
- **Perf envelope 2026-11-23 (295-row board, load 12.7/16):** warm 23–44 ms (stats 26.3, list
  28.5, validate 43.6, initiatives 23.1, ready 24.9), cold first-run 0.02–0.03 s. Sub-noticeable;
  no profile. Gzip serve verified on all three routes with `Vary: Accept-Encoding`
  (69.4 KB → 18.8 KB on /ui).

## Run-32 dogfood (2026-11-26; tick boardctl-dogfood-2026-11-26-15-03-41) — BT-099 subtasks/comments first-touch

Measured at HEAD `c6924e7` (HEAD build) beside deployed v0.6.0. Full record:
`docs/dogfood/2026-11-26-run32-bt099-subtasks-integration.md`. Findings: DF-BOARDCTL-063/064/065.

- **Subtask flow that works end-to-end**: create parent (optionally with
  `--expected-files a.go,b.go --verify-steps "go test ./..."` — flags are real but absent
  from `--help`/README, DF-BOARDCTL-065) → `decompose <id> --count N [--first-id X]` →
  children carry `parent`, never depend on it; parallel default, `--sequential` prints the
  wave-cost line → `comment <id> --body … [--reply-to <event-id>]` threads append-only
  (tasks.jsonl md5-identical, no tick bump) → `show <parent>` rollups
  (`CHILDREN: n/m open`, `CHILD DEPS (union)`) are read-time, never stored → `ready`
  prints `WITHHELD (open children ready)` and `next` never picks the parent; the parent
  re-enters `ready` when its last child completes.
- **Untyped parents lose decomposition metadata through decompose** (DF-BOARDCTL-063,
  P2): inheritance is gated on a declared `type` (`internal/board/decompose.go:203-207`).
  Typed parent → all `detail.metadata` keys inherit byte-identical; untyped → children
  get nothing, rc=0, silent. Workaround until fixed: declare a type, or re-add
  `--expected-files`/`--verify-steps` per child with `update`.
- **`create --meta` on an untyped row is a silent no-op** (DF-BOARDCTL-064, P2): rc=0,
  nothing stored, no warning — while `update --meta` on the same row refuses rc=1
  (`row type "" is not configured`). Do not pass `--meta` to untyped creates expecting
  storage; verify with `jq '.detail'` after the write.
- **decompose id minting is next-id-consistent**: it skips occupied ids and uses min
  width 3 (`CH-8` first-id with `CH-9` present mints `CH-010`, `CH-011`; `next-id
  --family CH` says `CH-012`). Not drift — the allocation rule.
- **`show --json` on a row emits ONLY the comment-thread array** (`{event_id, ts, author,
  body, in_reply_to}`), replacing the row body — by its flag definition. For the row in
  machine form use `list --json` or plain `show`.
- **validate owns hand-edited parent damage**: dangling `parent` and cycles are errors
  naming ids, and the cycle message carries the remedy (`update <id> --parent ""`);
  `--fail-on parent-cycle` promotes to rc=1.
- **Re-proofs at this HEAD**: `update --meta` preserves stored lists byte-for-byte
  (DF-BOARDCTL-56 fix holds on the new arrays); `task_completed` events carry
  `evidence_run_id` (BT-105); singular `initiative` validates clean (DF-BOARDCTL-061).
- **Release boundary**: v0.6.0 refuses `comment`/`decompose` (unknown command, rc=2) —
  BT-099 ships in the v0.7.0 cut (candidate verified READY by RELEASE-2026-11-26-01).
- **Perf envelope 2026-11-26 (load 18.3/16 = upper bounds):** real 300-row board warm
  validate 99 ms / stats 82 / ready 33 / list --json 61; 5,001-row parent/child board
  validate 124 / ready 93 / next 152; depth-999 chain next 184 ms worst case; comment 23;
  decompose-5 68; cold 32–55 ms. 16.7× rows ≈ 1.3–1.5× time. Sub-noticeable; no PERF row.
