// Command boardctl manages coding-hermes JSONL foreman boards (full CRUD).
//
// JSONL is the canonical git-tracked board store; any .db or *.parquet files
// are untracked rebuildable caches and are NEVER written by boardctl.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	"github.com/coding-hermes/boardctl/internal/board"
	"github.com/coding-hermes/boardctl/internal/freshness"
)

// version is stamped at release time via the Makefile release target:
//
//	go build -ldflags "-X main.version=$(VERSION)" ./cmd/boardctl
//
// Unstamped builds (go build / go install) report "dev".
var version = "dev"

// buildCommit is stamped at build time via the Makefile build and release
// targets (BT-057):
//
//	go build -ldflags "-X main.buildCommit=$(git rev-parse HEAD 2>/dev/null)" ./cmd/boardctl
//
// It feeds internal/freshness.Check, which warns (stderr, never fails) when
// the running binary predates the HEAD of the checkout it runs inside.
// Unstamped builds (go build / go install without ldflags) keep "" and the
// gate stays silent.
var buildCommit = ""

const usageText = `boardctl — manage coding-hermes JSONL foreman boards

usage:
  boardctl [-C <repo-or-board-dir>] <command> [flags]

commands:
  init    [-C dir] [--project P] [--namespace NS]   bootstrap a fresh board
  types   [-C dir] [--json] [--doctor]   show declared ticket types, templates and metadata schema
  list    [--status S] [--priority P] [--initiative SLUG] [--initiative-ref-repo REPO] [--actionable] [--json] [--all] [--skip-bad-lines]
  show    <id> [--events] [--json] [--skip-bad-lines]
  next-id --family CF [--width N] [--json]   (prints the next free id; read-only)
  next    [-C dir]   (prints the highest-priority dispatchable row; read-only)
  ready   [-C dir] [--initiative SLUG] [--json] [--blocked] [--skip-bad-lines]
  direction [-C dir] [--json] [--skip-bad-lines]
  create  --id ID --title T [--type SLUG] [--meta k=v]... [--priority P] [--complexity N] [--depends-on a,b]
          [--reasoning R] [--capability-tags a,b] [--deliver platform:chat:thread] [--deliver-mode link|full] [--initiative SLUG] [--initiative-ref REPO:PATH#ANCHOR]... [--status pending] [--force]
          [--acceptance-criteria TEXT] [--evidence-run-id RUN] [--evidence-fingerprint FP] [--evidence-artifact PATH]... [--worktree PATH] [--branch NAME]
          [--session ID]... [--pull-request PR]... [--assoc-branch B]... [--assoc-worktree PATH]... [--deferred] [--defer-reason R] [--defer-review-by DATE] [--parent PARENT-ID] [--expected-files f,g] [--verify-steps STEP]...   (a re-detected finding is REFUSED with exit 2)
  update  <id> --status complete [--type SLUG] [--meta k=v]... [--title T] [--priority P1] [--worker-status S]
          [--commit-hash SHA] [--record-debt] [--guard PASS|FAIL|SKIP] [--ci GREEN|RED|SKIP]
          [--repoint-commit SHA]  (re-judge re-point: replace a COMPLETED row's commit_hash;
          refused on non-complete rows; appends a disclosure note; emits no event)
          [--summary S] [--note S (appends)] [--blocked-reason R] [--completed-at TS]
          [--replace] [--worktree PATH] [--branch NAME] [--session ID]...
          [--acceptance-criteria TEXT]
          [--pull-request PR]... [--assoc-branch B]... [--assoc-worktree PATH]...
          (repeatable; each merges one element into its pull_requests/
          branches/worktrees dimension — existing elements, the other
          dimensions, and the singular worktree/branch fields survive)
          [--evidence-run-id RUN] [--evidence-fingerprint FP] [--evidence-artifact PATH]... [--deferred true|false] [--defer-reason R] [--defer-review-by DATE] [--normalize] [--drop-conflicting-alias] [--force]
          [--initiative SLUG | --clear-initiative] [--initiative-ref REPO:PATH#ANCHOR]... [--clear-initiative-refs] [--parent PARENT-ID] [--expected-files f,g] [--verify-steps STEP]...
          (--initiative scopes the row into a programme and prints/rolls up under
          'initiatives'; --clear-initiative REMOVES the key, leaving no empty
          string to filter on. Together they are a usage error, not a precedence
          rule. Comparison on read is case-insensitive; writes store lowercase.)
          (--status complete REQUIRES --evidence-run-id: a completion without a
          bound run is REFUSED — TR-251; doctor reports the historic debt as
          verified_complete_share)
  event   --type task_created|task_dispatched|task_completed|audit|...
          [--task-id ID] [--actor foreman] [--detail @file | --detail-text '...']
          [--tick N] [--no-tick-write]
  comment <ID> (--body TEXT | --body-file PATH) [--author NAME]
          [--reply-to EVENT-ID] [-C dir]
          append ONE typed comment event (the audit trail IS the feature):
          tasks.jsonl is never touched, updated_at never moves, the header
          tick counter never bumps; --reply-to must name an existing comment
          event on the SAME task; every refusal exits 1 and appends NOTHING.
  decompose <PARENT-ID> --count N [--parallel] [--sequential] [--first-id ID]
          [--title-prefix "string"] [-C dir]
          scaffold N children from the parent as template (priority,
          capability_tags, type + configured detail.metadata inherit; an
          UNTYPED parent's metadata is dropped with a warning — untyped rows
          carry none; each
          child carries parent: <PARENT-ID> and does NOT depend on the
          parent). Default --parallel (independent children — a wave can
          absorb N workers); --sequential chains child_i on child_{i-1} and
          absorbs 1 worker per wave (the cost line prints). Ids auto-mint
          next-id-style or --first-id pins the first; a refusal mid-loop
          keeps the created children (resume with --first-id).
  header  [--json] [--set-ticks-total N] [--set-ticks-idle N] [--set-last-commit SHA] [--set-last-tick TIMESTAMP]
  validate [--skip-bad-lines] [--repair] [--strict-keys] [--fail-on dangling-dep|parent-cycle]
  sweep-status [--apply] [--decide] [--json] [--skip-bad-lines]
           report (and with --apply fix) off-vocabulary task statuses on ONE
           board: known read aliases are normalized to their canonical form;
           unknown statuses (duplicate, parked, ...) are NEVER guessed — they
           are reported with the explicit decision needed. --decide adds the
           machine-checkable decisions: off-vocab guard/ci prose maps by rule
           (first token PASS|OK->PASS, FAIL|ERROR->FAIL, GREEN->GREEN,
           RED->RED; standalone SKIP or N/A -> SKIP; standalone SUCCESS ->
           GREEN on ci / PASS on guard; PENDING, ambiguous PASS+FAIL prose
           and anything unmatched stays explicit), and a status "duplicate"
           WITH an earlier same-id twin closes as superseded-by-earliest
           (--apply only; one audit event quotes the preserved text);
           a "duplicate" with no earlier twin is refused. --decide alone
           never writes; only --decide --apply does.
  normalize-statuses [--apply] [--dry-run] [--json] [-C dir]
           report status aliases and unknown/missing values on ONE resolved board;
           dry-run is the default and never writes; --apply atomically canonicalizes
           known aliases only, while unknown/missing statuses remain refused.
  normalize-board [--apply] [--repair-events] [--json]
           report (and with --apply fix) drifted row SHAPES on ONE board —
           the board-wide twin of 'update --normalize': renames known key
           aliases to their canonical keys, converts string depends_on

           values to arrays where the conversion is unambiguous ("[]" and
           "" -> [], a JSON array string -> the array, one bare id ->
           [id]), and canonicalizes alias statuses (open -> pending). Rows
           needing a human decision are REFUSED and reported: an alias over
           a key the row already carries, an unconvertible depends_on shape
           (number/object/malformed), a status that is absent/null/unknown.
           Rows without created_at are counted and reported — never
           fabricated. DRY-RUN by default: stages the would-be bytes at
           <boarddir>/tasks.normalized.jsonl for review; --apply rewrites
           tasks.jsonl in ONE guarded atomic pass (all repairs or nothing).

  doctor
  evidence baseline --record   record completion debt and enable FAIL-on-new-debt
  version [--json]
  stats   [--json] [--all] [--skip-bad-lines]
  initiatives [--json] [--status S] [--skip-bad-lines] [--umbrella] [-C dir]
          per-initiative rollup: total/actionable/deferred + by-status counts.
          --umbrella (BT-093) aggregates over the umbrella view instead of one
          board: the repo's own board plus every child board under
          .coding-hermes/links/, each bucket carrying the per-repo breakdown
          (REPOS column / JSON repos[].repo). A child board that fails to
          read is reported as an ERROR finding and its rows are ABSENT from
          the totals; the command still exits 1 — degraded totals never read
          as clean success. --skip-bad-lines arms the tolerant read on every
          board in the view.
  render  [-C dir] [-o out.html] [--tz Zone] [--json out.json] [--skip-bad-lines]
  import  <export.json> [--dry-run] [--renumber]
  serve   [-C dir] [--addr 127.0.0.1:8787]
  install [-C repo] [--hook-path P] [--timeout S] [--dry-run]
          [--fleet PAT] [--fleet-root DIR] [--lint-mode enforce|warn]
          install the board-lint pre-commit hook; --fleet rolls out the same
          hook across every git repo under --fleet-root (default ~) matching
          the comma-separated glob-or-path list PAT, one outcome line per
          repo (installed / already present / skipped-no-board /
          skipped-no-binary / skipped / FAILED + why); a worktree checkout
          (.git is a file) is skipped — its hook lives in the main checkout;
          --lint-mode sets the reject-arm behavior on a boardctl validate
          failure: enforce (default) blocks the commit, warn prints the
          same evidence behind a WARN-ONLY banner and allows it (a
          re-install flips the mode in place; --fleet carries the mode
          into every hook it writes)
  hook    install|uninstall|doctor|dispatch|flush
          install --hook <post-commit|post-merge> --crier-url URL --secret-file PATH
          [--source-id ID] [--self BIN] [--hook-path P] [--dry-run];
          uninstall --hook <post-commit|post-merge> [--hook-path P];
          doctor [--probe-timeout 2s];
          dispatch --hook <post-commit|post-merge> [--crier-url URL] [--secret-file PATH]
          [--source-id ID] [--batch-cap N] [--budget 10s] [--dry-run];
          flush [--dry-run]
          git-hook intake for the crier pipeline (BOARDCTL-HOOK-001). install
          appends a delimited managed block to .git/hooks/<hook> (never
          replacing a sibling body); uninstall removes ONLY that block and
          restores the pre-install bytes exactly. dispatch diffs HEAD^..HEAD
          (post-commit) or ORIG_HEAD..HEAD (post-merge), and POSTs each newly
          added/seen pending row to <crier-url>/ingress/webhooks/<source-id>
          signed with X-Crier-Timestamp + sha256=HMAC(secret, timestamp.body)
          and Idempotency-Key boardctl:<row-id>:<content-hash> (the hash
          excludes the row id). It NEVER blocks the commit: every failure exits
          0, undelivered rows spool beside the board and, after 3 attempts,
          become an operator-visible dead-letter record. doctor names every
          failing condition (exit 1); flush drains the spool on demand.
  umbrella [--list|--stats|--validate] [--status s1,s2] [--json] [--strict]
           [--skip-bad-lines] [-C dir]
          read-only unified view over this repo and every child board
          symlinked under .coding-hermes/links/ (one symlink per child
          repo, named after the repo, aimed at <child>/.coding-hermes).
          --status filters the --list task table (comma-separated
          statuses; aliases like done/todo normalize).
          Tasks keep repo provenance; ids are repo-qualified (<repo>/<id>),
          colliding ids stay distinct, and cross-board depends_on refs
          resolve only when unambiguous (AMBIGUOUS is reported, never
          guessed). Broken/looping/out-of-repo links are findings (exit 1),
          never followed. NEVER writes — writes stay single-repo via -C.
          Line-level reads: by default the FIRST unparseable line in any
          board aborts the whole view (exit 1, no partial output);
          --skip-bad-lines degrades instead — every parseable row from
          every healthy board is still counted/listed, each unparseable
          line is reported on stderr as a SKIPPED-LINES block naming its
          board and file:line, and the command exits 1

--skip-bad-lines (list/show/stats/validate/render/umbrella): read the board
tolerantly, keeping every line that parses; unparseable lines are reported on
stderr as a SKIPPED-LINES evidence block and the command exits 1 even though it
produced its normal output. Without the flag the first unparseable line aborts.
For umbrella the block names each skipped line's board + file:line and the
parseable rows of every healthy child board are still counted/listed.
validate --repair: salvage every parseable row into <boarddir>/tasks.rewritten.jsonl
(manual review file — tasks.jsonl is never overwritten).
validate --strict-keys: treat BT-056 key-uniformity drift as an error (exit 1).
validate --fail-on dangling-dep: treat a dangling depends_on reference (a
warning by default) as a failure (exit 1). The pre-commit hook installed by
'boardctl install' passes this flag; plain validate stays exit 0.
Every validate run prints the census line "key uniformity: N/M rows carry only
canon keys" — quote it as evidence of zero drift.

-C resolves the board dir: a repo root (looks for .coding-hermes/board),
.coding-hermes, or the board dir itself. Defaults to the current directory.
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	boardDir := ""
	// Global -C may appear before the subcommand: `boardctl -C dir list ...`
	// and `boardctl -C=dir list ...`. Stop the pre-scan at the first other arg.
	i := 0
	for i < len(args) {
		a := args[i]
		switch {
		case a == "-C" && i+1 < len(args):
			boardDir = args[i+1]
			i += 2
			continue
		case strings.HasPrefix(a, "-C="):
			boardDir = strings.TrimPrefix(a, "-C=")
			i++
			continue
		}
		break
	}
	args = args[i:]
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		return 2
	}
	cmd, rest := args[0], args[1:]

	// BT-057: before dispatching anywhere, tell the operator when the
	// running binary was built from a commit HEAD has moved past. The gate
	// is contract-silent (empty stamp, skip var, no checkout, foreign or
	// rebased-away sha, missing git) — it can never write to stdout, fail,
	// or alter the exit code, so the byte-exact CLI contracts below are
	// untouched. The subcommand args are forwarded unchanged: -C is
	// resolved per subcommand, so the freshness probe uses the LAUNCH
	// directory, matching "the checkout the operator is standing in".
	freshness.Check(buildCommit, "", os.Stderr)

	var err error
	switch cmd {
	case "init":
		err = cmdInit(boardDir, rest)
	case "list":
		err = cmdList(boardDir, rest)
	case "show":
		err = cmdShow(boardDir, rest)
	case "create":
		err = cmdCreate(boardDir, rest)
	case "update":
		err = cmdUpdate(boardDir, rest)
	case "types":
		err = cmdTypes(boardDir, rest)
	case "evidence":
		err = cmdEvidence(boardDir, rest)
	case "next-id":
		err = cmdNextID(boardDir, rest)
	case "next":
		err = cmdNext(boardDir, rest)
	case "ready":
		err = cmdReady(boardDir, rest)
	case "direction":
		err = cmdDirection(boardDir, rest)
	case "event":
		err = cmdEvent(boardDir, rest)
	case "comment":
		err = cmdComment(boardDir, rest)
	case "decompose":
		err = cmdDecompose(boardDir, rest)
	case "header":
		err = cmdHeader(boardDir, rest)
	case "validate":
		err = cmdValidate(boardDir, rest)
	case "sweep-status":
		err = cmdSweepStatus(boardDir, rest)
	case "normalize-statuses":
		err = cmdNormalizeStatuses(boardDir, rest)
	case "normalize-board":
		err = cmdNormalizeBoard(boardDir, rest)
	case "doctor":
		err = cmdDoctor(boardDir, rest)
	case "version":
		err = cmdVersion(rest)
	case "stats":
		err = cmdStats(boardDir, rest)
	case "initiatives":
		err = cmdInitiatives(boardDir, rest)
	case "render":
		err = cmdRender(boardDir, rest)
	case "import":
		err = cmdImport(boardDir, rest)
	case "serve":
		err = cmdServe(boardDir, rest)
	case "install":
		err = cmdInstall(boardDir, rest)
	case "hook":
		err = cmdHook(boardDir, rest)
	case "umbrella":
		err = cmdUmbrella(boardDir, rest)
	case "help", "-h", "--help":
		_, _ = fmt.Fprint(os.Stdout, usageText) // best-effort: usage dump
		return 0
	default:
		fmt.Fprintf(os.Stderr, "boardctl: unknown command %q\n\n%s", cmd, usageText)
		return 2
	}
	if err != nil {
		if errors.Is(err, errNextNoWork) {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 3
		}
		// BT-041: a help request printed its usage to stdout already and
		// must read as success (exit 0) — never as a validation failure.
		if errors.Is(err, errHelpShown) {
			return 0
		}
		// Board-not-found and flag-level usage failures are usage-level
		// failures (README exit-code contract: "2 usage/board-not-found").
		// openBoard wraps ErrBoardNotFound with a hint, so match the chain;
		// serve's non-loopback --addr refusal arrives as errUsage.
		if errors.Is(err, board.ErrBoardNotFound) || errors.Is(err, errUsage) {
			fmt.Fprintf(os.Stderr, "boardctl: %v\n", err)
			return 2
		}
		var dup *board.ErrDuplicateTaskID
		if errors.As(err, &dup) {
			fmt.Fprintf(os.Stderr, "boardctl: %v\n", err)
			return 1
		}
		// SG-126: a suppressed duplicate finding is a DISPATCHER-detectable
		// outcome, not a plain failure — print the machine-readable line bare
		// (no "boardctl:" prefix) and use exit 2 so a lane can branch on it.
		var dupFinding *board.ErrDuplicateFinding
		if errors.As(err, &dupFinding) {
			fmt.Fprintf(os.Stderr, "%v\n", dupFinding)
			return 2
		}
		fmt.Fprintf(os.Stderr, "boardctl: %v\n", err)
		return 1
	}
	return 0
}

// openBoard resolves -C and prints a friendly error when resolution fails.
func openBoard(target string) (*board.Board, error) {
	b, err := board.Resolve(target)
	if err != nil {
		if errors.Is(err, board.ErrBoardNotFound) {
			// BT-026: when the wrap identifies a partial board (a detected
			// tasks.jsonl/events.jsonl whose pair is missing) the generic
			// location hint is noise — the specific diagnosis is the hint.
			if strings.Contains(err.Error(), " is missing)") {
				return nil, err
			}
			return nil, fmt.Errorf("%w\nhint: pass a repo root (-C <repo>), a .coding-hermes dir, or a board dir containing tasks.jsonl+events.jsonl", err)
		}
		return nil, err
	}
	return b, nil
}

// addCFlag registers -C on a subcommand flagset so `boardctl list -C dir`
// also works.
func addCFlag(fs *flag.FlagSet, target *string) {
	fs.StringVar(target, "C", *target, "repo root or board dir")
}

// useSkipBad registers the shared DF-BOARDCTL-9 --skip-bad-lines flag on a
// read-consuming subcommand and returns its value pointer. The flag is OFF by
// default: without it the first unparseable line aborts the command exactly
// as before (exit 1, no rows output).
func useSkipBad(fs *flag.FlagSet) *bool {
	return fs.Bool("skip-bad-lines", false, "degrade with evidence: keep every line that parses, report unparseable lines on stderr (exit stays 1 when anything was skipped)")
}

// armSkipBad flips the board into tolerant-read mode when the flag is set.
func armSkipBad(b *board.Board, skipBad *bool) {
	if skipBad != nil && *skipBad {
		b.SkipBad = true
	}
}

// reportSkipped prints the SKIPPED-LINES evidence block to stderr after a
// tolerant read skipped at least one line. The caller must exit 1 in that
// case: degraded output must never read as success. It returns the exit
// status to use (1 when anything was skipped, 0 otherwise).
func reportSkipped(b *board.Board) int {
	if !b.HasSkipped() {
		return 0
	}
	fmt.Fprint(os.Stderr, b.RenderSkippedLines())
	return 1
}

// exitError maps reportSkipped's exit status to run()'s error return: a nil
// error keeps exit 0, a non-nil one yields exit 1 via the default arm (it is
// neither ErrBoardNotFound/errUsage nor a duplicate-finding sentinel).
func exitError(skipStatus int) error {
	if skipStatus != 0 {
		return fmt.Errorf("board read was degraded: unparseable lines were skipped (see SKIPPED-LINES above)")
	}
	return nil
}

func newFlagSet(cmd string) *flag.FlagSet {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

// parseFlags parses a subcommand's flags and maps BT-041's help contract:
// `-h`/`--help` is a SUCCESSFUL usage query, not a validation failure. The
// flag package prints the subcommand's fs.Usage closure INSIDE Parse (its
// output stream is set by newFlagSet before the outcome is known), so
// parseFlags captures that output and routes it by outcome: a help request
// is re-printed to STDOUT and mapped to errHelpShown; every other parse
// error keeps the old shape — usage + error on stderr, exit 1 via run()'s
// generic error arm.
//
// errHelpShown (not nil) is returned so the subcommand STOPS at the help
// request: returning nil would let it continue past flag parsing (init
// would bootstrap a board, list would resolve one) and exit by accident of
// whatever the command then did. run() maps errHelpShown to exit 0. This is
// the central fix: every subcommand's fs.Parse call goes through here, so
// the decision is made once.
func parseFlags(fs *flag.FlagSet, args []string) error {
	// Capture whatever Parse prints (the Usage closure, a flag-value error)
	// instead of letting it stream straight to stderr.
	buf := &bytes.Buffer{}
	origOut := fs.Output()
	fs.SetOutput(buf)
	err := fs.Parse(args)
	fs.SetOutput(origOut)
	if errors.Is(err, flag.ErrHelp) {
		// BT-041: help is a successful usage query — usage on stdout.
		_, _ = os.Stdout.Write(buf.Bytes()) // best-effort: usage dump
		return errHelpShown
	}
	_, _ = os.Stderr.Write(buf.Bytes()) // best-effort: flag-package usage/error dump
	return err
}

// errHelpShown is parseFlags' sentinel: the usage text for a help request
// has already gone to stdout; run() maps it to exit 0 and nothing else may
// happen (the subcommand must not continue past a help request).
var errHelpShown = errors.New("usage printed")

// reorderArgs moves all flags ahead of positional arguments so commands like
// `boardctl show <id> --events` and `boardctl update <id> --status complete`
// parse correctly (Go's flag package stops at the first non-flag token).
// takesValue reports whether a flag name (without dashes) consumes an
// argument; boolean flags never do.
func reorderArgs(args []string, takesValue func(string) bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				continue
			}
			if takesValue(name) && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

// valueFlags builds a takesValue closure from a set of flag names.
func valueFlags(names ...string) func(string) bool {
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return func(n string) bool { return set[n] }
}

// stringListFlag is a REPEATABLE string flag: each occurrence appends one
// value, so `--session A --session B` collects [A B] instead of overwriting.
// String() renders the collected values comma-joined, which keeps an unset
// flag reading as "" — the normalize-combination gate in cmdUpdate tests
// flags with Value.String() != "".
type stringListFlag []string

func (s *stringListFlag) String() string { return strings.Join(*s, ",") }

func (s *stringListFlag) Set(v string) error {
	v = strings.TrimSpace(v)
	if v == "" {
		return fmt.Errorf("value must not be empty")
	}
	*s = append(*s, v)
	return nil
}

// parseIntFlag validates a CLI int.
func parseIntFlag(name, v string) (int64, error) {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not an integer", name, v)
	}
	return n, nil
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ---------- init ----------

// cmdInit bootstraps a fresh topology-A board (tasks.jsonl + events.jsonl +
// board.jsonl header) so `create` works on a brand-new project. Idempotent
// and no-clobber: existing board files are never overwritten; a fully
// initialized board reports "already initialized" and exits 0. Init writes
// board files only — no git init, no commits.
func cmdInit(dir string, args []string) error {
	fs := newFlagSet("init")
	args = reorderArgs(args, valueFlags("C", "project", "namespace"))
	project := fs.String("project", "", "project name for the board.jsonl header (default: target dir basename)")
	namespace := fs.String("namespace", "", "namespace for the board.jsonl header (default: project)")
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl init [-C dir] [--project P] [--namespace NS]\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("init takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	boardDir, wrote, err := board.Init(dir, board.InitOptions{Project: *project, Namespace: *namespace})
	if err != nil {
		if errors.Is(err, board.ErrAlreadyInitialized) {
			_, _ = fmt.Fprintf(os.Stdout, "already initialized: %s\n", boardDir)
			return nil
		}
		return err
	}
	_, _ = fmt.Fprintf(os.Stdout, "initialized board at %s\n", boardDir)
	for _, p := range wrote {
		_, _ = fmt.Fprintf(os.Stdout, "  wrote %s\n", filepath.Base(p))
	}
	_, _ = fmt.Fprintln(os.Stdout, "next: boardctl create --id TASK-1 --title \"First task\"") // best-effort: init hint
	return nil
}

// ---------- list ----------

func cmdList(dir string, args []string) error {
	fs := newFlagSet("list")
	args = reorderArgs(args, valueFlags("C", "status", "priority", "initiative", "initiative-ref-repo"))
	status := fs.String("status", "", "filter by status")
	priority := fs.String("priority", "", "filter by priority (e.g. P1)")
	initiative := fs.String("initiative", "", "filter to one initiative slug (the scoop query)")
	initiativeRefRepo := fs.String("initiative-ref-repo", "", "filter rows carrying a ref for this repository")
	actionable := fs.Bool("actionable", false, "only rows counted as actionable by stats (pending and not deferred)")
	asJSON := fs.Bool("json", false, "emit JSON array of full rows")
	all := fs.Bool("all", false, "include fixture rows (ids in fixtures.jsonl)")
	skipBad := useSkipBad(fs)
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl list [--status S] [--priority P] [--initiative SLUG] [--initiative-ref-repo REPO] [--actionable] [--json] [--all] [--skip-bad-lines] [-C dir]\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("list takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	armSkipBad(b, skipBad)
	f := board.TaskFilter{All: *all}
	if *status != "" {
		norm := board.NormalizeStatus(*status)
		if !board.StatusVocabulary[norm] {
			return fmt.Errorf("--status %q not in vocabulary {%s} ('completed' accepted as alias)", *status, vocabSet())
		}
		f.Status = norm
	}
	if *priority != "" {
		f.Priority = *priority
	}
	if *initiative != "" {
		f.Initiative = *initiative
	}
	if *initiativeRefRepo != "" {
		if !board.InitiativeRefRepoValid(*initiativeRefRepo) {
			return fmt.Errorf("--initiative-ref-repo %q is not a valid repository name", *initiativeRefRepo)
		}
		f.InitiativeRefRepo = *initiativeRefRepo
	}
	f.Actionable = *actionable
	rows, err := b.ListTasks(f)
	if err != nil {
		return err
	}
	if *asJSON {
		var buf bytes.Buffer
		buf.WriteString("[")
		for i, r := range rows {
			if i > 0 {
				buf.WriteString(",")
			}
			buf.Write(board.RowJSONCompact(r))
		}
		buf.WriteString("]\n")
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, buf.Bytes(), "", "  "); err == nil {
			_, _ = os.Stdout.Write(pretty.Bytes()) // best-effort: report payload
			_, _ = os.Stdout.Write([]byte("\n"))
		} else {
			_, _ = os.Stdout.Write(buf.Bytes())
		}
		return exitError(reportSkipped(b))
	}
	if len(rows) == 0 && !b.HasSkipped() {
		fmt.Fprintln(os.Stderr, "no tasks match")
		return nil
	}
	if len(rows) == 0 {
		// Degraded read with zero salvageable rows: still print the
		// evidence and exit 1 (reportSkipped), not the plain "no tasks
		// match" success.
		return exitError(reportSkipped(b))
	}
	// Aligned text columns: id, priority, status, initiative refs, truncated title.
	_, _ = fmt.Fprintf(os.Stdout, "%-16s %-4s %-11s %-40s %s\n", "ID", "PRI", "STATUS", "INITIATIVE REFS", "TITLE")
	for _, r := range rows {
		title := r.String("title")
		title = truncateRunes(title, 100)
		prio := r.String("priority")
		status := board.NormalizeStatus(r.String("status"))
		refs := strings.Join(board.InitiativeRefsDisplay(r), ",")
		_, _ = fmt.Fprintf(os.Stdout, "%-16s %-4s %-11s %-40s %s\n", r.String("id"), prio, status, refs, title)
	}
	return exitError(reportSkipped(b))
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}

func vocabSet() string {
	return "pending,in_progress,review,blocked,complete,failed"
}

// ---------- show ----------

func cmdShow(dir string, args []string) error {
	fs := newFlagSet("show")
	args = reorderArgs(args, valueFlags("C"))
	withEvents := fs.Bool("events", false, "also print events for the task")
	// QA-BOARDCTL-024: BOTH --json shapes are contracted and distinct.
	// Bare --json is the machine-readable form of the command's primary
	// output: exactly ONE task-row object (top-level "id"), never the comment
	// thread (a thread-only array made an existing row read as []). --json
	// WITH --events keeps the BT-099 thread contract: the comment thread as
	// a stable array, event-id order, [] when the row has no comments.
	asJSON := fs.Bool("json", false, "emit JSON: the task row alone, or the comment thread array with --events")
	skipBad := useSkipBad(fs)
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl show <id> [--events] [--json] [--skip-bad-lines] [-C dir]\n")
		_, _ = fmt.Fprintf(fs.Output(), "  --json shape (alone): one JSON object — the task row itself (top-level \"id\"; no thread, rollup, or event lines)\n")
		_, _ = fmt.Fprintf(fs.Output(), "  --events --json shape: the comment thread as one JSON array — [{event_id, ts, author, body, in_reply_to}], event-id order, [] when the row has no comments\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if dir == "" {
		dir = cdir
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("show requires exactly one task id")
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	armSkipBad(b, skipBad)
	id := fs.Arg(0)
	row, file, err := b.ShowTask(id)
	if err != nil {
		return err
	}
	if row == nil {
		return fmt.Errorf("task %q not found (searched tasks.jsonl and fixtures.jsonl)", id)
	}
	if *asJSON && *withEvents {
		// BT-099 thread contract, restored under --events: the comment thread
		// as ONE stable JSON array ({event_id, ts, author, body, in_reply_to},
		// event-id order). A comment-free row emits [] and still exits 0.
		thread, err := showCommentThread(b, id)
		if err != nil {
			return err
		}
		if thread == nil {
			thread = []commentEntry{}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(thread); err != nil {
			return err
		}
		return exitError(reportSkipped(b))
	}
	if *asJSON {
		// Pin the shape: ONE JSON object — the task row exactly as plain show
		// prints it, with no comment thread, rollup, or event lines appended.
		pretty, err := board.MarshalRowJSON(row)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(os.Stdout, "%s\n", pretty)
		return exitError(reportSkipped(b))
	}
	thread, err := showCommentThread(b, id)
	if err != nil {
		return err
	}
	pretty, err := board.MarshalRowJSON(row)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(os.Stdout, "%s\n", pretty)
	if file != b.TasksPath() {
		fmt.Fprintf(os.Stderr, "note: row found in %s (fixture row)\n", filepath.Base(file))
	}
	// BT-099: the read-time child rollup — computed from the board on every
	// read (never stored on the row), via the ONE shared helper ready and
	// direction also consume, so the surfaces cannot disagree.
	rows, err := b.TaskRows()
	if err != nil {
		return err
	}
	if rollup := board.ComputeParentRollup(id, rows); rollup != nil {
		_, _ = fmt.Fprintf(os.Stdout, "%s\n%s\n", rollup.ChildrenLine(), rollup.DepsLine())
	}
	if *withEvents {
		evs, err := b.EventsForTask(id)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(os.Stdout, "events for %s (%d):\n", id, len(evs))
		for _, e := range evs {
			raw := board.RowJSONCompact(e)
			_, _ = os.Stdout.Write(raw)
			_, _ = os.Stdout.Write([]byte("\n"))
		}
	}
	// BT-099: the comment thread block, after the row body. Computed at read
	// time from the events trail — a comment never rewrote this row.
	if block := renderCommentThread(thread); block != "" {
		_, _ = fmt.Fprint(os.Stdout, "\n"+block)
	}
	return exitError(reportSkipped(b))
}

// showCommentThread loads and parses one task's comment thread (nil when the
// task has no comments yet).
func showCommentThread(b *board.Board, id string) ([]commentEntry, error) {
	evs, err := b.EventsForTask(id)
	if err != nil {
		return nil, err
	}
	thread := buildCommentThread(evs)
	if len(thread) == 0 {
		return nil, nil
	}
	return thread, nil
}

// ---------- create ----------

func cmdCreate(dir string, args []string) error {
	fs := newFlagSet("create")
	args = reorderArgs(args, valueFlags("C", "id", "title", "type", "meta", "status", "priority", "complexity", "depends-on", "reasoning", "capability-tags", "acceptance-criteria", "deliver", "deliver-mode", "initiative", "initiative-ref", "defer-reason", "defer-review-by", "evidence-run-id", "evidence-fingerprint", "evidence-artifact", "worktree", "branch", "session", "pull-request", "assoc-branch", "assoc-worktree", "expected-files", "verify-steps", "parent"))
	id := fs.String("id", "", "task id (required)")
	title := fs.String("title", "", "task title (required)")
	ticketType := fs.String("type", "", "ticket type slug")
	var metadataFlags stringListFlag
	fs.Var(&metadataFlags, "meta", "typed metadata key=value (repeatable)")
	status := fs.String("status", "pending", "status (write vocabulary)")
	// BT-071: the default is lane-dependent — P2 on every non-paperwork
	// lane, P4 on -review and P5 on -docs/-readme (see PaperworkLaneDefault).
	priority := fs.String("priority", "", "priority (default P2; paperwork lanes -review → P4, -docs/-readme → P5)")
	complexity := fs.String("complexity", "", "complexity (default 3)")
	dependsOn := fs.String("depends-on", "", "comma-separated dependency ids")
	reasoning := fs.String("reasoning", "", "reasoning note")
	capTags := fs.String("capability-tags", "", "comma-separated capability tags")
	// CF-530: delivery routing hints. deliver is a platform-agnostic target
	// ("telegram:<chat_id>:<thread_id>"); deliver-mode is link (report URL
	// only, the fleet default) or full (full report body). Omitted flags
	// write NO keys — no placeholders, ever.
	deliver := fs.String("deliver", "", "delivery target platform:chat:thread (routing hint)")
	deliverMode := fs.String("deliver-mode", "", "delivery mode: link or full")
	// DF-BOARDCTL-50: the dispatchability field. Foremen refuse to dispatch
	// a row without acceptance_criteria, and until now the only way to write
	// one was a line-wise JSON edit of tasks.jsonl — the exact bypass that
	// skips the id-refusal and shape guards (and the BT-050 write lock) and
	// produced the duplicate-id corruption that lock exists to stop. Free
	// text, written verbatim: embedded newlines are JSON-escaped, so the
	// value stays one physical JSONL line. Omitted = the key is NOT written
	// at all (no empty placeholder), and an empty value is treated as
	// omitted, like every other string flag here.
	acceptance := fs.String("acceptance-criteria", "", "acceptance criteria the row must satisfy before it can be dispatched (free text; multi-line allowed; omit = write no key)")
	initiative := fs.String("initiative", "", "initiative slug this row belongs to (lowercase letters/digits/hyphens; the query key for scooping one programme of work; omit = write no key)")
	var initiativeRefs stringListFlag
	fs.Var(&initiativeRefs, "initiative-ref", "cross-repository initiative location REPO:PATH#ANCHOR (repeatable; preserves order)")
	evidenceRunID := fs.String("evidence-run-id", "", "run identifier recorded as evidence (SG-126)")
	evidenceFingerprint := fs.String("evidence-fingerprint", "", "64-hex GitReins tree digest recorded as evidence (BT-82)")
	var evidenceArtifacts stringListFlag
	fs.Var(&evidenceArtifacts, "evidence-artifact", "evidence artifact path or identifier (repeatable; requires --evidence-fingerprint)")
	// BT-037: build-location + session audit fields. Omitted flags write
	// NOTHING (no empty worktree/branch, no empty sessions array) — a row
	// built in the main checkout simply carries no worktree/branch keys.
	worktree := fs.String("worktree", "", "absolute path of the git worktree this task is built in (omit = main checkout)")
	branch := fs.String("branch", "", "git branch of --worktree, e.g. wt/cht-031")
	var sessions stringListFlag
	fs.Var(&sessions, "session", "Hermes session id that worked this task (repeatable: --session A --session B records the ordered array)")
	// BT-077: the plural association dimensions, create-side. Each
	// repeatable flag appends ONE element to ONE dimension (merge
	// semantics — create builds a fresh row, so this is plain append);
	// the singular worktree/branch above are untouched. Values are
	// validated here before the board is opened: a malformed element
	// (a non-GitHub PR URL, "bad id!", an empty branch) is a usage
	// failure with nothing written. Takes values, so all three join the
	// reorderArgs valueFlags list.
	var prFlags, brFlags, wtFlags stringListFlag
	fs.Var(&prFlags, "pull-request", "associate a GitHub PR (repeatable; bare number 123 or PR URL https://github.com/owner/repo/pull/123; appends to pull_requests)")
	fs.Var(&brFlags, "assoc-branch", "associate a git branch (repeatable; appends to branches)")
	fs.Var(&wtFlags, "assoc-worktree", "associate a git worktree path (repeatable; appends to worktrees)")
	// BT-076: bool flag — a deferred row stays searchable but is excluded
	// from the actionable/pending tally (stats). Takes no value, so it must
	// NOT join the reorderArgs valueFlags list (same as --force).
	deferred := fs.Bool("deferred", false, "file the task as deferred (stays searchable; excluded from actionable counts)")
	// DEFER-EVIDENCE: a deferral must name its blocker — create refuses
	// --deferred without --defer-reason (nothing written), the same
	// discipline as --status complete without --evidence-run-id.
	deferReason := fs.String("defer-reason", "", "why the task is deferred (REQUIRED with --deferred; the next tick acts on or re-triages this)")
	deferReviewBy := fs.String("defer-review-by", "", "date the deferral should be re-triaged (ISO date, e.g. 2026-11-14)")
	force := fs.Bool("force", false, "write the id even if it violates the fleet id format (also files a duplicate finding as a variant)")
	// BT-099: decomposition metadata + the subtask link. --expected-files is
	// a comma list -> the detail.metadata.expected_files array;
	// --verify-steps is repeatable -> the verify_steps array (panel
	// amendment 1: inside the typed detail.metadata container, NOT top-level
	// canon keys). --parent links the row under an open parent row.
	var expectedFiles stringListFlag
	fs.Var(&expectedFiles, "expected-files", "files the task expects to touch, comma-separated (stored as the detail.metadata.expected_files array)")
	var verifySteps stringListFlag
	fs.Var(&verifySteps, "verify-steps", "one verification step (repeatable: --verify-steps A --verify-steps B records the ordered detail.metadata.verify_steps array)")
	parent := fs.String("parent", "", "subtask link: the open parent row's id (refused on self-parent, missing parent, complete parent, or a link that closes a parent cycle)")
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl create --id ID --title T [--type SLUG] [--meta k=v]... [--status S] [--priority P] [--complexity N] [--depends-on a,b] [--reasoning R] [--capability-tags tags] [--deliver platform:chat:thread] [--deliver-mode link|full] [--initiative SLUG] [--initiative-ref REPO:PATH#ANCHOR]... [--acceptance-criteria TEXT] [--evidence-run-id id] [--evidence-fingerprint FP] [--evidence-artifact PATH]... [--worktree PATH] [--branch NAME] [--session ID]... [--pull-request PR]... [--assoc-branch B]... [--assoc-worktree PATH]... [--deferred] [--defer-reason R] [--defer-review-by DATE] [--expected-files FILES] [--verify-steps STEP]... [--parent PARENT-ID] [--force] [flags] [-C dir]\n")
		_, _ = fmt.Fprintf(fs.Output(), "\n          --acceptance-criteria is free text and may span lines (embedded\n")
		_, _ = fmt.Fprintf(fs.Output(), "          newlines are JSON-escaped into the one physical row line). It is\n")
		_, _ = fmt.Fprintf(fs.Output(), "          the dispatchability field: a foreman will not dispatch a row\n")
		_, _ = fmt.Fprintf(fs.Output(), "          without it. Omit the flag and NO acceptance_criteria key is\n")
		_, _ = fmt.Fprintf(fs.Output(), "          written (never an empty placeholder).\n")
		_, _ = fmt.Fprintf(fs.Output(), "\n          --priority defaults to P2, EXCEPT on paperwork lanes:\n")
		_, _ = fmt.Fprintf(fs.Output(), "          -review → P4, -docs/-readme → P5. An explicit --priority\n")
		_, _ = fmt.Fprintf(fs.Output(), "          always wins (BT-071).\n")
		_, _ = fmt.Fprintf(fs.Output(), "\n          --parent links the row under an OPEN parent row (refused on\n")
		_, _ = fmt.Fprintf(fs.Output(), "          self-parent, missing parent, complete parent, or a link that\n")
		_, _ = fmt.Fprintf(fs.Output(), "          closes a parent cycle). --expected-files is ONE comma list\n")
		_, _ = fmt.Fprintf(fs.Output(), "          (stored as detail.metadata.expected_files); --verify-steps is\n")
		_, _ = fmt.Fprintf(fs.Output(), "          repeatable and order-bound (detail.metadata.verify_steps).\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("create takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	meta := map[string]string{}
	for _, item := range metadataFlags {
		key, value, ok := strings.Cut(item, "=")
		if !ok || key == "" {
			return fmt.Errorf("--meta must be key=value")
		}
		if _, exists := meta[key]; exists {
			return fmt.Errorf("--meta %q given twice — one value per field", key)
		}
		meta[key] = value
	}
	spec := board.TaskRowSpec{
		ID:                   *id,
		Title:                *title,
		Type:                 *ticketType,
		Metadata:             meta,
		HasType:              *ticketType != "",
		Status:               *status,
		Priority:             *priority,
		Reasoning:            *reasoning,
		HasDependsOn:         *dependsOn != "",
		HasTags:              *capTags != "",
		Force:                *force,
		EvidenceRunID:        *evidenceRunID,
		EvidenceFingerprint:  *evidenceFingerprint,
		EvidenceArtifacts:    []string(evidenceArtifacts),
		HasEvidenceArtifacts: len(evidenceArtifacts) > 0,
	}
	if spec.HasDependsOn {
		spec.DependsOn = splitCSV(*dependsOn)
	}
	if spec.HasTags {
		spec.CapabilityTags = splitCSV(*capTags)
	}
	// CF-530: delivery routing hints — validated here so a bad mode can never
	// reach a row (link = report URL only, the fleet-wide owner ruling;
	// full = full report body). deliver must name a platform prefix.
	if *deliverMode != "" && *deliverMode != "link" && *deliverMode != "full" {
		return fmt.Errorf("create --deliver-mode: must be \"link\" or \"full\" (got %q)", *deliverMode)
	}
	if *deliver != "" && !strings.Contains(*deliver, ":") {
		return fmt.Errorf("create --deliver: expected platform:chat[:thread] (got %q)", *deliver)
	}
	if *deliver != "" {
		spec.Deliver = deliver
	}
	if *deliverMode != "" {
		spec.DeliverMode = deliverMode
	}
	if *worktree != "" {
		spec.Worktree = worktree
	}
	if *branch != "" {
		spec.Branch = branch
	}
	// --initiative: validated at the write surface so a non-slug can never
	// reach a row and quietly become an initiative nobody can query.
	if *initiative != "" {
		if err := board.ValidateInitiativeSlug(*initiative); err != nil {
			return fmt.Errorf("create --initiative: %v", err)
		}
		spec.Initiative = initiative
	}
	if len(initiativeRefs) > 0 {
		refs, err := board.ParseInitiativeRefStrings([]string(initiativeRefs))
		if err != nil {
			return fmt.Errorf("create --initiative-ref: %v", err)
		}
		spec.InitiativeRefs = &refs
	}
	if len(sessions) > 0 {
		list := []string(sessions)
		spec.Sessions = &list
	}
	if len(prFlags) > 0 || len(brFlags) > 0 || len(wtFlags) > 0 {
		// BT-077 create-side association flags. Create builds a fresh
		// row, so each dimension appends once; a single create carries
		// ONE dimension's elements (the merge machinery takes one
		// dimension per call) — the CLI validates every element up
		// front and rejects a mixed-dimension create with a named
		// error instead of silently dropping flags.
		dims := 0
		for _, n := range []int{len(prFlags), len(brFlags), len(wtFlags)} {
			if n > 0 {
				dims++
			}
		}
		if dims > 1 {
			return fmt.Errorf("create: --pull-request/--assoc-branch/--assoc-worktree apply one dimension per invocation — run a second create or update for the next dimension")
		}
		switch {
		case len(prFlags) > 0:
			for _, v := range prFlags {
				if _, err := board.ValidateAssociationValue(board.PullRequestsKey, v); err != nil {
					return err
				}
			}
			spec.AssocDim = board.PullRequestsKey
			spec.AssocValues = []string(prFlags)
		case len(brFlags) > 0:
			for _, v := range brFlags {
				if _, err := board.ValidateAssociationValue(board.BranchesKey, v); err != nil {
					return err
				}
			}
			spec.AssocDim = board.BranchesKey
			spec.AssocValues = []string(brFlags)
		default:
			for _, v := range wtFlags {
				if _, err := board.ValidateAssociationValue(board.WorktreesKey, v); err != nil {
					return err
				}
			}
			spec.AssocDim = board.WorktreesKey
			spec.AssocValues = []string(wtFlags)
		}
	}
	if *deferred {
		spec.Deferred = deferred
	}
	// DEFER-EVIDENCE: wire the deferral's audit keys. An empty flag is the
	// omitted sentinel (same discipline as --acceptance-criteria) — the row
	// then carries no key rather than an empty one.
	if *deferReason != "" {
		spec.DeferReason = deferReason
	}
	if *deferReviewBy != "" {
		spec.DeferReviewBy = deferReviewBy
	}
	// DF-BOARDCTL-50: an empty --acceptance-criteria is the omitted sentinel
	// (same discipline as --reasoning/--worktree above) — the row then
	// carries no acceptance_criteria key at all rather than an empty one.
	if *acceptance != "" {
		spec.AcceptanceCriteria = acceptance
	}
	// BT-099: --parent links the row under an open parent (write-time
	// validated inside Create); an empty flag writes no parent key.
	if *parent != "" {
		spec.Parent = parent
	}
	// BT-099: decomposition metadata into detail.metadata (panel amendment
	// 1). --expected-files is ONE comma list (splitCSV, so spaces around
	// commas are tolerated); --verify-steps is repeatable and order-bound.
	if len(expectedFiles) > 0 {
		spec.ExpectedFiles = splitCSV(strings.Join(expectedFiles, ","))
	}
	if len(verifySteps) > 0 {
		spec.VerifySteps = []string(verifySteps)
	}
	if *complexity != "" {
		n, err := parseIntFlag("--complexity", *complexity)
		if err != nil {
			return err
		}
		spec.Complexity = &n
	}
	created, err := b.Create(spec)
	if err != nil {
		return err
	}
	// DF-BOARDCTL-58: render create-side metadata warnings (undeclared
	// --meta key) the same way update does, so the write-time warning is
	// visible on both surfaces.
	renderMetadataWarnings(b)
	_, _ = fmt.Fprintf(os.Stdout, "created task %s (appended to %s)\n", created, b.TasksPath())
	return nil
}

// ---------- update ----------

func cmdUpdate(dir string, args []string) error {
	fs := newFlagSet("update")
	args = reorderArgs(args, valueFlags("C", "type", "meta", "title", "status", "worker-status", "commit-hash", "repoint-commit", "guard", "ci", "summary", "note", "blocked-reason", "completed-at", "deferred", "defer-reason", "defer-review-by", "initiative", "initiative-ref", "acceptance-criteria", "worktree", "branch", "session", "priority", "evidence-run-id", "evidence-fingerprint", "evidence-artifact", "record-debt", "pull-request", "assoc-branch", "assoc-worktree", "parent", "expected-files", "verify-steps"))
	ticketType := fs.String("type", "", "new ticket type slug (atomic re-validation)")
	var metadataFlags stringListFlag
	fs.Var(&metadataFlags, "meta", "typed metadata key=value (repeatable)")
	status := fs.String("status", "", "status (write vocabulary)")
	// BT-060: create has always accepted --title; update could only rewrite
	// the title by hand-editing the row. Same shape as every other optional
	// field: omitted = untouched.
	title := fs.String("title", "", "task title (free text; omitted = leave untouched)")
	workerStatus := fs.String("worker-status", "", "worker_status")
	commitHash := fs.String("commit-hash", "", "commit_hash")
	// DF-DIGEST-068: the re-judge re-point door. Takes a value, so it
	// joins the reorderArgs valueFlags list above. Refusals (non-complete
	// row, unresolvable sha, --status/--commit-hash combination) live in
	// the library so every caller surface inherits them.
	repointCommit := fs.String("repoint-commit", "", "re-judge re-point: replace a COMPLETED row's commit_hash with a resolvable full sha (refused on non-complete rows; appends a disclosure note; emits no event)")
	recordDebt := fs.Bool("record-debt", false, "record a debt commit in the completion evidence baseline")
	guard := fs.String("guard", "", "guard_result: PASS|FAIL|SKIP")
	ci := fs.String("ci", "", "ci_result: GREEN|RED|SKIP")
	summary := fs.String("summary", "", "worker_summary")
	note := fs.String("note", "", "foreman_note (appends to the existing note; --replace overwrites)")
	// BT-68: bool flag — --replace opts back into the pre-BT-68 behaviour
	// (foreman_note is overwritten instead of appended to). Takes no value,
	// so it must NOT join the reorderArgs valueFlags list (same as
	// --normalize/--force). An omitted --note makes it a no-op either way.
	replace := fs.Bool("replace", false, "with --note: overwrite foreman_note instead of appending")
	blockedReason := fs.String("blocked-reason", "", "blocked_reason")
	completedAt := fs.String("completed-at", "", "completed_at timestamp")
	// DF-BOARDCTL-50: the update-side door for the dispatchability field
	// (create's --acceptance-criteria twin). Omitting it leaves the row's
	// key untouched and never creates one; naming it REPLACES the value,
	// appending the key at the end of the row's order when absent. Free
	// text: embedded newlines are JSON-escaped into the one physical line.
	acceptance := fs.String("acceptance-criteria", "", "acceptance criteria (free text; multi-line allowed; REPLACES the value; omitted = leave untouched, never an empty key)")
	initiative := fs.String("initiative", "", "set this row's initiative slug (validated; omitted = leave untouched)")
	var initiativeRefs stringListFlag
	fs.Var(&initiativeRefs, "initiative-ref", "cross-repository initiative location REPO:PATH#ANCHOR (repeatable; replaces refs in order)")
	clearInitiative := fs.Bool("clear-initiative", false, "remove the initiative key entirely, returning the row to unscoped")
	clearInitiativeRefs := fs.Bool("clear-initiative-refs", false, "remove initiative_refs entirely")
	// BT-037: build-location + session audit fields. An omitted flag leaves
	// the row's key untouched (and never creates it); --session REPLACES the
	// whole sessions array with the ids given here, in order.
	worktree := fs.String("worktree", "", "absolute path of the git worktree this task is built in (omit = leave untouched)")
	branch := fs.String("branch", "", "git branch of --worktree, e.g. wt/cht-031")
	var sessions stringListFlag
	fs.Var(&sessions, "session", "Hermes session id that worked this task (repeatable; REPLACES the row's sessions array with the ids given)")
	// DF-BOARDCTL-13: priority + SG-126 run evidence, mirroring create's
	// flags (create line ~598/603). Omitted = the field is untouched; junk
	// priority is rejected by the same write-time gate create uses.
	priority := fs.String("priority", "", "priority (P0-P5; bare 0-5 and case variants are normalized; omitted = leave untouched)")
	evidenceRunID := fs.String("evidence-run-id", "", "run identifier recorded as evidence on the existing row's detail (SG-126)")
	evidenceFingerprint := fs.String("evidence-fingerprint", "", "64-hex GitReins tree digest recorded as evidence (BT-82)")
	var evidenceArtifacts stringListFlag
	fs.Var(&evidenceArtifacts, "evidence-artifact", "evidence artifact path or identifier (repeatable; requires --evidence-fingerprint)")
	// BT-076: value flag taking true|false (strconv.ParseBool spellings),
	// NOT a bare bool — un-deferring needs the explicit false, which a bare
	// bool flag cannot express. Omitted = the row's deferred key is
	// untouched. Takes a value, so it MUST join the reorderArgs valueFlags
	// list.
	deferred := fs.String("deferred", "", "deferred true|false (a deferred row stays searchable but is excluded from actionable counts; omitted = leave untouched)")
	// DEFER-EVIDENCE: the deferral's audit keys. --defer-reason is
	// REQUIRED when --deferred true (the update is refused otherwise);
	// --defer-review-by is the optional re-triage date.
	deferReason := fs.String("defer-reason", "", "why the task is deferred (required with --deferred true)")
	deferReviewBy := fs.String("defer-review-by", "", "date the deferral should be re-triaged (ISO date)")
	// BT-077: the plural association dimensions. Each repeatable flag
	// appends ONE element to ONE dimension — merge semantics, never a
	// sibling overwrite: existing PRs/branches/worktrees (and the singular
	// worktree/branch fields and sessions) all survive. A value that
	// fails validation (a non-GitHub PR URL, "bad id!", an empty branch)
	// fails the update with NOTHING written. Takes values, so all three
	// join the reorderArgs valueFlags list.
	var prFlags, brFlags, wtFlags stringListFlag
	fs.Var(&prFlags, "pull-request", "associate a GitHub PR (repeatable; bare number 123 or PR URL https://github.com/owner/repo/pull/123; MERGES into pull_requests, never overwrites)")
	fs.Var(&brFlags, "assoc-branch", "associate a git branch (repeatable; MERGES into branches, never overwrites)")
	fs.Var(&wtFlags, "assoc-worktree", "associate a git worktree path (repeatable; MERGES into worktrees, never overwrites)")
	// BT-099: subtask link + decomposition metadata. --parent "" removes the
	// link (the child becomes a standalone row); --expected-files /
	// --verify-steps REPLACE their arrays inside detail.metadata.
	parent := fs.String("parent", "", "set or re-point the subtask link to this open parent row (empty string removes the link; refused on self-parent, missing parent, complete parent, cycles)")
	var expectedFiles stringListFlag
	fs.Var(&expectedFiles, "expected-files", "REPLACE the detail.metadata.expected_files array (comma-separated files)")
	var verifySteps stringListFlag
	fs.Var(&verifySteps, "verify-steps", "REPLACE the detail.metadata.verify_steps array (repeatable, order-bound)")
	// BT-025: bool flag — rewrite status/guard_result/ci_result on the row
	// to their canonical forms (read-alias fix path). Takes no value, so it
	// must NOT join the reorderArgs valueFlags list.
	normalize := fs.Bool("normalize", false, "rewrite status/guard_result/ci_result to canonical forms (read-alias fix path)")
	// BT-111: bool flag, meaningful ONLY with --normalize — resolves the
	// dual-key dead-end (a legacy alias key beside its already-present
	// canonical key, e.g. acceptance + acceptance_criteria) by DROPPING the
	// legacy alias key; the canonical key keeps its value and position.
	// Takes no value, so it must NOT join the reorderArgs valueFlags list.
	dropConflictingAlias := fs.Bool("drop-conflicting-alias", false, "with --normalize: drop the legacy alias key on a dual-key row (the canonical key keeps its value and position)")
	force := fs.Bool("force", false, "allow updating rows whose id violates the fleet id format")
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl update <id> [--status complete] [--type SLUG] [--meta k=v]... [--title T] [--priority P1] [--worker-status S] [--commit-hash SHA] [--record-debt]\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--guard PASS|FAIL|SKIP] [--ci GREEN|RED|SKIP] [--summary S] [--note S (appends)]\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--repoint-commit SHA]  re-judge re-point: replace a COMPLETED row's commit_hash (DF-DIGEST-068;\n")
		_, _ = fmt.Fprintf(fs.Output(), "                                  refused on non-complete rows; appends a disclosure note; emits no event)\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--replace] [--blocked-reason R] [--completed-at TS] [--deferred true|false] [--defer-reason R] [--defer-review-by DATE] [--acceptance-criteria TEXT]\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--initiative SLUG | --clear-initiative] [--initiative-ref REPO:PATH#ANCHOR]... [--clear-initiative-refs] (each ref is REPO:PATH#ANCHOR; clear removes the array)\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--worktree PATH] [--branch NAME]\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--pull-request PR]... [--assoc-branch B]... [--assoc-worktree PATH]... (repeatable; each MERGES one element into its dimension — pull_requests/branches/worktrees — never overwriting existing elements or the other dimensions)\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--parent PARENT-ID] [--expected-files FILES] [--verify-steps STEP]...  (--parent \"\" removes the link; --expected-files/--verify-steps REPLACE their detail.metadata arrays, BT-099)\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--session ID]... [--evidence-run-id RUN] [--evidence-fingerprint FP] [--evidence-artifact PATH]... [--normalize] [--drop-conflicting-alias] [--force] [flags] [-C dir]\n")
		_, _ = fmt.Fprintf(fs.Output(), "\n          --acceptance-criteria is free text and may span lines (embedded\n")
		_, _ = fmt.Fprintf(fs.Output(), "          newlines are JSON-escaped into the one physical row line). It\n")
		_, _ = fmt.Fprintf(fs.Output(), "          replaces the row's criteria, so a foreman can dispatch the row;\n")
		_, _ = fmt.Fprintf(fs.Output(), "          an omitted flag leaves the key untouched (never an empty one).\n")
		_, _ = fmt.Fprintf(fs.Output(), "\n          --drop-conflicting-alias (BT-111) requires --normalize: when a row\n")
		_, _ = fmt.Fprintf(fs.Output(), "          carries BOTH a legacy alias key (e.g. \"acceptance\") and its\n")
		_, _ = fmt.Fprintf(fs.Output(), "          canonical key (\"acceptance_criteria\"), plain --normalize refuses\n")
		_, _ = fmt.Fprintf(fs.Output(), "          (two values, one slot); this flag resolves the clash by DROPPING\n")
		_, _ = fmt.Fprintf(fs.Output(), "          the legacy alias key — the canonical key keeps its value and\n")
		_, _ = fmt.Fprintf(fs.Output(), "          position. Alone or with any change flag it is a usage error.\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if dir == "" {
		dir = cdir
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("update requires exactly one task id")
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	// BT-025: --normalize is the sanctioned read-alias fix path — it owns
	// the whole command when present, because it already rewrites exactly
	// the fields (status, guard_result, ci_result) an explicit combination
	// would target, and mixing it with e.g. --status would make the outcome
	// order-dependent. Any other change flag alongside it is a usage error;
	// --normalize alone satisfies the change-flag gate and needs no --force
	// beyond the fleet-id escape hatch.
	// BT-111: --drop-conflicting-alias is a normalize POLICY, not a change
	// of its own — without --normalize it is a usage error, and the
	// change-flag gate below covers it too (it changes how a normalize
	// resolves a dual-key row, never what the command is allowed to touch).
	if *dropConflictingAlias && !*normalize {
		return fmt.Errorf("--drop-conflicting-alias requires --normalize (it only decides how normalize resolves a row carrying both a legacy alias key and its canonical key)")
	}
	if *normalize {
		for _, f := range []string{"title", "status", "worker-status", "commit-hash", "repoint-commit", "guard", "ci", "summary", "note", "blocked-reason", "completed-at", "deferred", "defer-reason", "defer-review-by", "acceptance-criteria", "worktree", "branch", "session", "priority", "evidence-run-id", "parent", "expected-files", "verify-steps"} {
			if fs.Lookup(f).Value.String() != "" {
				return fmt.Errorf("--normalize cannot be combined with --%s (it already canonicalizes status/guard_result/ci_result)", f)
			}
		}
		// BT-111: the drop policy is a named entry point, not a silent
		// default — the flag selects the method that resolves a dual-key
		// clash by discarding the legacy alias key. Exactly one normalize
		// runs, so the rewrite stays atomic and the report complete.
		normalizeFn := b.NormalizeTask
		if *dropConflictingAlias {
			normalizeFn = b.NormalizeTaskDropConflictingAlias
		}
		changes, err := normalizeFn(fs.Arg(0), *force)
		if err != nil {
			return err
		}
		if len(changes) == 0 {
			_, _ = fmt.Fprintf(os.Stdout, "task %s already canonical — nothing to rewrite (file untouched)\n", fs.Arg(0))
			return nil
		}
		for _, ch := range changes {
			_, _ = fmt.Fprintf(os.Stdout, "normalized task %s: %s %q -> %q\n", fs.Arg(0), ch.Field, ch.Old, ch.New)
		}
		return nil
	}
	ptr := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	// DF-BOARDCTL-13: an empty --priority is the "untouched" sentinel (same
	// nil-untouched discipline as every other optional field) — mirror
	// create's default-P2 is deliberately NOT applied here: update repairs
	// existing rows, it never invents a default.
	meta := map[string]string{}
	for _, item := range metadataFlags {
		key, value, ok := strings.Cut(item, "=")
		if !ok || key == "" {
			return fmt.Errorf("--meta must be key=value")
		}
		if _, exists := meta[key]; exists {
			return fmt.Errorf("--meta %q given twice — one value per field", key)
		}
		meta[key] = value
	}
	var typePtr *string
	if *ticketType != "" {
		typePtr = ticketType
	}
	var metaPtr *map[string]string
	if len(meta) > 0 {
		metaPtr = &meta
	}
	spec := board.UpdateSpec{
		Type:          typePtr,
		Metadata:      metaPtr,
		Status:        ptr(*status),
		Title:         ptr(*title),
		WorkerStatus:  ptr(*workerStatus),
		CommitHash:    ptr(*commitHash),
		Guard:         ptr(*guard),
		CI:            ptr(*ci),
		Summary:       ptr(*summary),
		Note:          ptr(*note),
		NoteReplace:   *replace,
		BlockedReason: ptr(*blockedReason),
		CompletedAt:   ptr(*completedAt),
		// DF-BOARDCTL-50: empty value = flag omitted for every other string
		// flag, and the same ptr() discipline applies here — an untouched
		// row never gains an empty acceptance_criteria key.
		AcceptanceCriteria:   ptr(*acceptance),
		Force:                *force,
		InitiativeRefs:       nil,
		EvidenceFingerprint:  *evidenceFingerprint,
		EvidenceArtifacts:    []string(evidenceArtifacts),
		HasEvidenceArtifacts: len(evidenceArtifacts) > 0,
		RecordDebt:           *recordDebt,
		RepointCommit:        *repointCommit,
	}
	if *priority != "" {
		spec.Priority = priority
	}
	if *evidenceRunID != "" {
		spec.EvidenceRunID = *evidenceRunID
	}
	// BT-076: --deferred true|false via strconv.ParseBool — the contract's
	// parse rule. Any non-boolean spelling ("yes", "1" is accepted by
	// ParseBool and fine; "maybe") fails the update as a usage error with
	// NOTHING written. An omitted flag stays nil (the key is untouched).
	if *deferred != "" {
		dv, err := strconv.ParseBool(*deferred)
		if err != nil {
			return fmt.Errorf("--deferred: %q is not a boolean (valid: true, false; strconv.ParseBool spellings accepted: 1, t, T, TRUE, 0, f, F, FALSE)", *deferred)
		}
		spec.Deferred = &dv
	}
	// DEFER-EVIDENCE: wire the deferral's audit keys. An empty flag is the
	// omitted sentinel — the row's keys are untouched.
	if *deferReason != "" {
		spec.DeferReason = deferReason
	}
	if *deferReviewBy != "" {
		spec.DeferReviewBy = deferReviewBy
	}
	// BT-099: --parent set / re-point / remove. An EXPLICIT flag naming the
	// empty string is the remove form — the omitted sentinel and the
	// explicit empty string are different inputs here, and fs.Visit is the
	// only thing that distinguishes them (an empty flag value reads the same
	// as an unset one through the value's String()).
	explicitParent := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "parent" {
			explicitParent = true
		}
	})
	if explicitParent {
		v := strings.TrimSpace(*parent)
		spec.Parent = &v
	}
	// BT-099: decomposition metadata replacement inside detail.metadata.
	if len(expectedFiles) > 0 {
		list := splitCSV(strings.Join(expectedFiles, ","))
		spec.ExpectedFiles = &list
	}
	if len(verifySteps) > 0 {
		list := []string(verifySteps)
		spec.VerifySteps = &list
	}
	// --initiative / --clear-initiative: set or remove the grouping key.
	// Both together is a usage error, not a silent precedence rule.
	if *initiative != "" && *clearInitiative {
		return fmt.Errorf("update: --initiative and --clear-initiative are mutually exclusive")
	}
	if *initiative != "" {
		if err := board.ValidateInitiativeSlug(*initiative); err != nil {
			return fmt.Errorf("update --initiative: %v", err)
		}
		spec.Initiative = initiative
	}
	if *clearInitiative {
		empty := ""
		spec.Initiative = &empty
	}
	if len(initiativeRefs) > 0 && *clearInitiativeRefs {
		return fmt.Errorf("update: --initiative-ref and --clear-initiative-refs are mutually exclusive")
	}
	if len(initiativeRefs) > 0 {
		refs, err := board.ParseInitiativeRefStrings([]string(initiativeRefs))
		if err != nil {
			return fmt.Errorf("update --initiative-ref: %v", err)
		}
		spec.InitiativeRefs = &refs
	}
	if *clearInitiativeRefs {
		emptyRefs := []string{}
		spec.InitiativeRefs = &emptyRefs
	}
	if *worktree != "" {
		spec.Worktree = worktree
	}
	if *branch != "" {
		spec.Branch = branch
	}
	if len(sessions) > 0 {
		list := []string(sessions)
		spec.Sessions = &list
	}
	// BT-077: the association dimensions go through one shared merge arm —
	// the FIRST dimension with a flag occurrence wins the spec slot, so
	// mixed dimensions are applied one update per dimension (a single
	// update cannot name two dimensions at once; the CLI documents that
	// explicitly rather than silently dropping). Every value is validated
	// HERE, before the board is even opened, so a malformed element is a
	// pure usage failure with nothing written.
	assocSet := func(dim string, vals stringListFlag) error {
		for _, v := range vals {
			if _, err := board.ValidateAssociationValue(dim, v); err != nil {
				return err
			}
		}
		return nil
	}
	switch {
	case len(prFlags) > 0 && (len(brFlags) > 0 || len(wtFlags) > 0):
		return fmt.Errorf("update: --pull-request/--assoc-branch/--assoc-worktree apply one dimension per invocation — run a second update for the next dimension")
	case len(brFlags) > 0 && len(wtFlags) > 0:
		return fmt.Errorf("update: --pull-request/--assoc-branch/--assoc-worktree apply one dimension per invocation — run a second update for the next dimension")
	}
	if len(prFlags) > 0 {
		if err := assocSet(board.PullRequestsKey, prFlags); err != nil {
			return err
		}
		spec.AssocDim = board.PullRequestsKey
		spec.AssocValues = []string(prFlags)
	}
	if len(brFlags) > 0 {
		if err := assocSet(board.BranchesKey, brFlags); err != nil {
			return err
		}
		if spec.AssocDim != "" {
			return fmt.Errorf("update: only one association dimension per invocation (--pull-request/--assoc-branch/--assoc-worktree)")
		}
		spec.AssocDim = board.BranchesKey
		spec.AssocValues = []string(brFlags)
	}
	if len(wtFlags) > 0 {
		if err := assocSet(board.WorktreesKey, wtFlags); err != nil {
			return err
		}
		if spec.AssocDim != "" {
			return fmt.Errorf("update: only one association dimension per invocation (--pull-request/--assoc-branch/--assoc-worktree)")
		}
		spec.AssocDim = board.WorktreesKey
		spec.AssocValues = []string(wtFlags)
	}
	result, err := b.UpdateTaskDetailed(fs.Arg(0), spec)
	if err != nil {
		return err
	}
	changes := result.Changed
	if result.CompletionAlreadyRecorded {
		fmt.Fprintf(os.Stderr, "completion already recorded for %q — duplicate status transition collapsed to a no-op (BOARD-GUARD-003); other supplied fields applied; no second task_completed event", fs.Arg(0))
		if len(changes) == 0 {
			fmt.Fprint(os.Stderr, "; nothing changed")
		}
		fmt.Fprintln(os.Stderr)
	}
	renderCompletionWarnings(b)
	renderMetadataWarnings(b)
	_, _ = fmt.Fprintf(os.Stdout, "updated task %s: %s\n", fs.Arg(0), strings.Join(changes, ", "))
	return nil
}

// ---------- event ----------

func cmdEvent(dir string, args []string) error {
	fs := newFlagSet("event")
	args = reorderArgs(args, valueFlags("C", "type", "task-id", "actor", "detail", "detail-text", "tick", "evidence-run-id", "evidence-fingerprint", "evidence-artifact"))
	etype := fs.String("type", "", "event_type (required; no default)")
	taskID := fs.String("task-id", "", "task_id")
	actor := fs.String("actor", "", "actor (default foreman)")
	detailFile := fs.String("detail", "", "detail JSON payload: @/path/file.json")
	detailText := fs.String("detail-text", "", "detail plain text")
	tick := fs.String("tick", "", "tick_number")
	evidenceRunID := fs.String("evidence-run-id", "", "run identifier recorded in the event evidence")
	evidenceFingerprint := fs.String("evidence-fingerprint", "", "64-hex GitReins tree digest recorded in the event detail (BT-82)")
	var evidenceArtifacts stringListFlag
	fs.Var(&evidenceArtifacts, "evidence-artifact", "evidence artifact path or identifier (repeatable; requires --evidence-fingerprint)")
	noTickWrite := fs.Bool("no-tick-write", false, "with --tick: skip the header ticks_total rewrite (board keeps its bytes; counter may go stale)")
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl event --type task_created|task_dispatched|task_completed|audit|...\n")
		_, _ = fmt.Fprintf(fs.Output(), "          [--task-id ID] [--actor foreman] [--detail @file | --detail-text '...'] [--tick N] [--evidence-run-id RUN] [--evidence-fingerprint FP] [--evidence-artifact PATH]... [flags] [-C dir]\n")
		_, _ = fmt.Fprintf(fs.Output(), "\n")
		_, _ = fmt.Fprintf(fs.Output(), "          --tick N also rewrites the board header's ticks_total counter\n")
		_, _ = fmt.Fprintf(fs.Output(), "          (board.jsonl, or tasks.jsonl on legacy boards) to max(old, N);\n")
		_, _ = fmt.Fprintf(fs.Output(), "          each actual rewrite prints a notice to stderr naming the file\n")
		_, _ = fmt.Fprintf(fs.Output(), "          and the old -> new value. Pass --no-tick-write to append the\n")
		_, _ = fmt.Fprintf(fs.Output(), "          event without touching the header (the counter may then go\n")
		_, _ = fmt.Fprintf(fs.Output(), "          stale and fail the next `doctor` drift check).\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("event takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	// BT-041: an omitted --type is a REFUSAL, not a default. Falling through
	// to the write path's "audit" default silently appended an event nobody
	// asked for into the append-only trail (exit 0). The gate fires BEFORE
	// the board is even opened, so a refusal can never append a row; the
	// message names the required flag and renders the write path's own
	// enforced vocabulary (one source of truth — it cannot drift from the
	// set AppendEvent actually enforces). An explicit --type keeps the
	// write-path vocabulary check as the single enforcement point.
	if *etype == "" {
		// Sorted from the write path's own enforced set (no second list to
		// drift); the deterministic render mirrors board.write's renderer.
		types := make([]string, 0, len(board.EventTypeVocabulary))
		for k := range board.EventTypeVocabulary {
			types = append(types, k)
		}
		sort.Strings(types)
		return fmt.Errorf("event: --type is required (no default; allowed event_type values: %s)", strings.Join(types, ","))
	}
	if *detailFile != "" && *detailText != "" {
		return fmt.Errorf("--detail and --detail-text are mutually exclusive")
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	spec := board.EventSpec{Type: *etype, TaskID: *taskID, Actor: *actor}
	// REVIEW-BOARDCTL-008: every ACTUAL header rewrite the append performs
	// is announced on stderr — the file named and the counter's old -> new
	// value — so `event --tick` is never a silent board.jsonl write.
	spec.Report = func(n board.TickWriteNotice) {
		fmt.Fprintf(os.Stderr, "boardctl: notice: rewriting %s ticks_total %d -> %d\n", n.Path, n.Old, n.New)
	}
	if *detailFile != "" {
		// TrimPrefix no-ops without the prefix, so an unconditional trim
		// replaces the guarded branch (REVIEW staticcheck S1017).
		p := strings.TrimPrefix(*detailFile, "@")
		content, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("--detail: %w", err)
		}
		if !json.Valid(bytes.TrimSpace(content)) {
			return fmt.Errorf("--detail: %s does not contain valid JSON", p)
		}
		spec.Detail = content
	}
	if *detailText != "" {
		spec.DetailText = detailText
	}
	if *evidenceFingerprint != "" {
		if err := board.ValidateEvidenceFingerprint(*evidenceFingerprint); err != nil {
			return err
		}
		payload := map[string]any{"tree_fp": *evidenceFingerprint, "run_id": *evidenceRunID}
		if len(evidenceArtifacts) > 0 {
			payload["artifacts"] = []string(evidenceArtifacts)
		}
		enc, _ := json.Marshal(payload)
		spec.Detail = enc
	} else if len(evidenceArtifacts) > 0 {
		return fmt.Errorf("--evidence-artifact requires --evidence-fingerprint")
	} else if *evidenceRunID != "" {
		// QA-BOARDCTL-029: --detail-text and --evidence-run-id together used
		// to silently drop the text body (the run-id payload overwrote
		// spec.DetailText, which the board-layer detail switch never sees).
		// Merge instead: the text rides beside the run id in one payload, in
		// either flag order. DetailText is cleared because appendEventLocked
		// gives spec.Detail precedence over spec.DetailText.
		payload := map[string]string{"run_id": *evidenceRunID}
		if *detailText != "" {
			payload["text"] = *detailText
			spec.DetailText = nil
		}
		enc, _ := json.Marshal(payload)
		spec.Detail = enc
	}
	if *tick != "" {
		n, err := parseIntFlag("--tick", *tick)
		if err != nil {
			return err
		}
		spec.Tick = &n
		spec.NoTickWrite = *noTickWrite
	}
	id, err := b.AppendEvent(spec)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(os.Stdout, "event id %d appended to %s\n", id, b.EventsPath())
	return nil
}

// ---------- header ----------

func cmdHeader(dir string, args []string) error {
	fs := newFlagSet("header")
	args = reorderArgs(args, valueFlags("C", "set-ticks-total", "set-ticks-idle", "set-last-commit", "set-last-tick"))
	asJSON := fs.Bool("json", false, "emit header as JSON")
	setTotal := fs.String("set-ticks-total", "", "set ticks_total counter")
	setIdle := fs.String("set-ticks-idle", "", "set ticks_idle counter")
	setCommit := fs.String("set-last-commit", "", "set last_commit sha")
	setLastTick := fs.String("set-last-tick", "", "set last_tick timestamp")
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl header [--json] [--set-ticks-total N] [--set-ticks-idle N] [--set-last-commit SHA] [--set-last-tick TIMESTAMP] [-C dir]\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("header takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	writing := *setTotal != "" || *setIdle != "" || *setCommit != "" || *setLastTick != ""
	// BT-010: no topology special case — HeaderRow reads board.jsonl (A) or
	// line 1 of tasks.jsonl (B), and SetHeader rewrites whichever carries
	// the header. Both read and write work identically on either topology.
	row, err := b.HeaderRow()
	if err != nil {
		return err
	}
	if !writing {
		if *asJSON {
			_, _ = os.Stdout.Write(board.RowJSONCompact(row))
			_, _ = os.Stdout.Write([]byte("\n"))
			return nil
		}
		pretty, err := board.MarshalRowJSON(row)
		if err != nil {
			return err
		}
		_, _ = os.Stdout.Write(pretty)
		_, _ = os.Stdout.Write([]byte("\n"))
		return nil
	}
	u := board.HeaderUpdate{}
	if *setTotal != "" {
		n, err := parseIntFlag("--set-ticks-total", *setTotal)
		if err != nil {
			return err
		}
		u.TicksTotal = &n
	}
	if *setIdle != "" {
		n, err := parseIntFlag("--set-ticks-idle", *setIdle)
		if err != nil {
			return err
		}
		u.TicksIdle = &n
	}
	if *setCommit != "" {
		u.LastCommit = setCommit
	}
	if *setLastTick != "" {
		u.LastTick = setLastTick
	}
	changed, err := b.SetHeader(u)
	if err != nil {
		return err
	}
	where := "line 1 of board.jsonl"
	if b.Topology != "A" {
		where = "line 1 of tasks.jsonl"
	}
	_, _ = fmt.Fprintf(os.Stdout, "header updated (%s): %s\n", where, strings.Join(changed, ", "))
	return nil
}

// ---------- validate ----------

func cmdValidate(dir string, args []string) error {
	fs := newFlagSet("validate")
	args = reorderArgs(args, valueFlags("C"))
	skipBad := useSkipBad(fs)
	repair := fs.Bool("repair", false, "salvage every parseable row into <boarddir>/tasks.rewritten.jsonl (manual review file — tasks.jsonl is never modified)")
	strictKeys := fs.Bool("strict-keys", false, "promote BT-056 key-uniformity drift from a warning to an error (exit non-zero)")
	// BT-054-R: --fail-on promotes ONE named warning class to an error (exit
	// 1) while the report text stays a warn. The value is an allow-list, not
	// free text: today only "dangling-dep" (a depends_on reference to a
	// nonexistent task id) is recognized. The pre-commit hook installed by
	// `boardctl install` calls validate with --fail-on dangling-dep so a
	// commit that bakes a dangling ref into the board is REJECTED, while a
	// human running plain `boardctl validate` still sees the warning and a
	// clean exit (legacy boards carry dangling refs that must not fail
	// interactive reads).
	failOn := fs.String("fail-on", "", "promote a warning class to an error (exit 1): dangling-dep, parent-cycle")
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl validate [--skip-bad-lines] [--repair] [--strict-keys] [--fail-on dangling-dep|parent-cycle] [-C dir]\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if dir == "" {
		dir = cdir
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	armSkipBad(b, skipBad)
	// DF-BOARDCTL-9 Part 2: --repair re-reads the board tolerantly and
	// writes the salvageable rows to tasks.rewritten.jsonl for manual
	// review. It exits 0 on a successful rewrite-to-review-file even when
	// rows were dropped — the review file IS the deliverable — and names
	// the dropped line numbers in its output.
	if *repair {
		res, err := b.Repair()
		if err != nil {
			return err
		}
		_, _ = fmt.Fprint(os.Stdout, res.RenderRepairText()) // best-effort: report payload
		return nil
	}
	rep, err := b.Validate()
	if err != nil {
		return err
	}
	// BT-056: the check is a warning by default so a legacy board still
	// validates (keys drift is a shape defect, not corruption), and
	// --strict-keys is the switch that makes it a gate.
	if *strictKeys && rep.Keys.DriftRows() > 0 {
		rep.Add("error", "key-uniformity drift: %s (promoted by --strict-keys)", rep.Keys.Summary())
	}
	// BT-054-R: --fail-on promotes a named warning class to an error so the
	// hook path can block on it. The warn findings STAY in the report (the
	// text still says "warn" — the hook's stderr output reads like the plain
	// report); only the EXIT flips. Unknown class names fail the command
	// (usage-level) rather than silently doing nothing: a hook calling with
	// a misspelled class must never degrade to a no-op gate.
	switch *failOn {
	case "":
	case "dangling-dep":
		if n := rep.CountDanglingDepWarns(); n > 0 {
			rep.Add("error", "%d dangling depends_on warning(s) promoted to a failure by --fail-on dangling-dep", n)
		}
	case "parent-cycle":
		// BT-099: parent cycles are already error-level findings (a
		// hand-edited board state the write paths refuse); --fail-on
		// parent-cycle names the class explicitly for callers that want the
		// promotion line in the report, mirroring dangling-dep's shape.
		if n := rep.CountFindingsByClass("parent-cycle", "error"); n > 0 {
			rep.Add("error", "%d parent cycle(s) promoted to a failure by --fail-on parent-cycle", n)
		}
	default:
		// Usage-level refusal (exit 2): a hook calling with a misspelled
		// class must never degrade to a no-op gate.
		return fmt.Errorf("validate: unknown --fail-on class %q (recognized: dangling-dep, parent-cycle): %w", *failOn, errUsage)
	}
	_, _ = fmt.Fprint(os.Stdout, rep.RenderText()) // best-effort: report payload
	if b.HasSkipped() {
		// Tolerant mode: the salvageable rows were validated and itemized
		// (each skipped line carries its own error finding naming the
		// parse failure); the SKIPPED-LINES evidence block still goes to
		// stderr per the degrade-with-evidence contract.
		fmt.Fprint(os.Stderr, b.RenderSkippedLines())
	}
	if rep.HasErrors() {
		return errors.New("validation failed")
	}
	return exitError(reportSkipped(b))
}

// ---------- sweep-status ----------

// cmdSweepStatus runs the REVIEW-BOARDCTL-001 status sweep on ONE board.
// Dry-run by default: without --apply it classifies and reports only, writing
// nothing. With --apply it canonicalizes the KNOWN-ALIAS rows through
// NormalizeTask (the BT-025 machinery — no hand-rolled rewriting) and leaves
// every unknown-status row untouched (refuse-to-guess is the house rule).
// --decide adds the machine-checkable decisions (help text documents the
// exact table); --decide --apply writes them; --decide alone still writes
// nothing.
// Exit stays 0 in both modes: the report IS the product, and an off-vocab
// census is a finding, not a failure (validate owns exit semantics).
func cmdSweepStatus(dir string, args []string) error {
	fs := newFlagSet("sweep-status")
	args = reorderArgs(args, valueFlags("C"))
	apply := fs.Bool("apply", false, "canonicalize the known-alias rows (default: dry-run, nothing is written)")
	decide := fs.Bool("decide", false, "also re-classify explicit rows by machine-checkable decision rules (report; with --apply write them)")
	asJSON := fs.Bool("json", false, "emit the report as JSON")
	skipBad := useSkipBad(fs)
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl sweep-status [--apply] [--decide] [--json] [--skip-bad-lines] [-C dir]\n")
		_, _ = fmt.Fprintf(fs.Output(), "\n--decide re-classifies off-vocabulary rows by machine-checkable rules:\n")
		_, _ = fmt.Fprintf(fs.Output(), "  %s\n", board.ResultDecideRuleDoc)
		_, _ = fmt.Fprintf(fs.Output(), "  a status \"duplicate\" WITH an earlier same-id twin closes as superseded-by-earliest\n")
		_, _ = fmt.Fprintf(fs.Output(), "  (with --apply): status=complete, superseded_by set, one audit event quoting the preserved text;\n")
		_, _ = fmt.Fprintf(fs.Output(), "  a \"duplicate\" with NO earlier twin, PENDING results, and every unmatched value\n")
		_, _ = fmt.Fprintf(fs.Output(), "  stay explicit decisions. --decide alone never writes; only --decide --apply does.\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("sweep-status takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	armSkipBad(b, skipBad)
	rep, err := b.StatusSweepDecide(*apply, *decide)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return err
		}
		return exitError(reportSkipped(b))
	}
	_, _ = fmt.Fprintf(os.Stdout, "board: %s\n", rep.BoardPath)
	_, _ = fmt.Fprint(os.Stdout, rep.RenderText())
	if !*apply {
		_, _ = fmt.Fprintln(os.Stdout, "DRY-RUN — no files written (pass --apply to normalize the alias rows)")
	}
	return exitError(reportSkipped(b))
}

// ---------- normalize-board ----------

// cmdNormalizeBoard runs the DF-BOARDCTL-36 drift normalization on ONE
// board: the board-wide twin of `update --normalize`, covering every
// mechanical row-shape repair (key aliases, string depends_on -> array,
// alias statuses) in one classified pass. Dry-run by default: nothing on
// the board is written; the would-be bytes are staged at
// <boarddir>/tasks.normalized.jsonl for review. --apply rewrites
// tasks.jsonl in ONE guarded atomic pass. Exit stays 0 in both modes: the
// report IS the product, and drift is a finding, not a failure (validate
// owns exit semantics).
func cmdNormalizeBoard(dir string, args []string) error {
	fs := newFlagSet("normalize-board")
	args = reorderArgs(args, valueFlags("C"))
	apply := fs.Bool("apply", false, "rewrite tasks.jsonl with every mechanical repair in one atomic pass (default: dry-run, stages tasks.normalized.jsonl only)")
	asJSON := fs.Bool("json", false, "emit the report as JSON")
	repairEvents := fs.Bool("repair-events", false, "repair descending event ids in events.jsonl (extends NormalizeBoard)")
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl normalize-board [--apply] [--repair-events] [--json] [-C dir]\n")
		_, _ = fmt.Fprintf(fs.Output(), "\nmechanical repairs (applied together on --apply):\n")
		_, _ = fmt.Fprintf(fs.Output(), "  key aliases  -> canonical keys via the BT-056 table (why -> reasoning, acceptance -> acceptance_criteria, ...)\n")
		_, _ = fmt.Fprintf(fs.Output(), "  depends_on   -> array from a string value when unambiguous: \"[]\" and \"\" -> [], '[\"A\"]' -> the array, one bare id -> [id]\n")
		_, _ = fmt.Fprintf(fs.Output(), "  status       -> canonical form of a known read alias (open -> pending, done -> complete)\n")
		_, _ = fmt.Fprintf(fs.Output(), "  event ids    -> renumber descending ids to ascending order (DF-BOARDCTL-38)\n")
		_, _ = fmt.Fprintf(fs.Output(), "refused rows are reported, never mutated: an alias over a key the row already carries, an unconvertible\n")
		_, _ = fmt.Fprintf(fs.Output(), "depends_on shape (number/object/malformed), a status that is absent, null, or unknown. Rows without\n")
		_, _ = fmt.Fprintf(fs.Output(), "created_at are counted and reported — never fabricated. --apply rewrites tasks.jsonl in ONE guarded\n")
		_, _ = fmt.Fprintf(fs.Output(), "atomic pass (all repairs or nothing); no audit event is appended (spelling/shape repair, not a transition).\n")
		_, _ = fmt.Fprintf(fs.Output(), "an UNPARSEABLE tasks.jsonl line REFUSES the whole command (file + line number named) and nothing is\n")
		_, _ = fmt.Fprint(fs.Output(), "written: this repair never degrades. The remedy is printed on the refusal itself:\n  ", board.NormalizeBoardRepairHint, "\n\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("normalize-board takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	rep, err := b.NormalizeBoard(*apply)
	if err != nil {
		return err
	}
	// Apply events repair: --repair-events is the switch; --apply controls dry-run vs write.
	// When --apply is set, we actually rewrite events.jsonl. When unset, dry-run only.
	if *repairEvents {
		eventRep, err := b.RepairEvents(!*apply)
		if err != nil {
			return err
		}
		// Merge event repair info into the task report for --json output.
		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(rep); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(os.Stdout, "\n=== events.jsonl repair ===\n")
			enc.SetIndent("", "  ")
			if err := enc.Encode(eventRep); err != nil {
				return err
			}
			return exitError(reportSkipped(b))
		}
		// For text output, print both reports.
		_, _ = fmt.Fprint(os.Stdout, rep.RenderText())
		if !*apply && len(rep.Changes) > 0 {
			_, _ = fmt.Fprintln(os.Stdout, "DRY-RUN — no board file written (pass --apply to rewrite tasks.jsonl)")
		}
		_, _ = fmt.Fprintln(os.Stdout)
		_, _ = fmt.Fprint(os.Stdout, eventRep.RenderText())
		return exitError(reportSkipped(b))
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return err
		}
		return exitError(reportSkipped(b))
	}
	_, _ = fmt.Fprint(os.Stdout, rep.RenderText())
	if !*apply && len(rep.Changes) > 0 {
		_, _ = fmt.Fprintln(os.Stdout, "DRY-RUN — no board file written (pass --apply to rewrite tasks.jsonl)")
	}
	return exitError(reportSkipped(b))
}

// ---------- doctor ----------

func cmdDoctor(dir string, args []string) error {
	fs := newFlagSet("doctor")
	args = reorderArgs(args, valueFlags("C"))
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() { _, _ = fmt.Fprintf(fs.Output(), "boardctl doctor [-C dir]\n") }
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("doctor takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	rep, err := b.Doctor()
	if err != nil {
		return err
	}
	_, _ = fmt.Fprint(os.Stdout, rep.RenderText())
	if rep.HasErrors() {
		return errors.New("doctor found errors")
	}
	return nil
}

// ---------- version ----------

// moduleVersionRe matches exactly a released semver tag (v0.1.3). It
// deliberately rejects the OTHER shapes buildinfo carries: pseudo-versions
// (`v0.1.4-0.<date>-<sha>+dirty`, what a plain `go build` embeds — they are
// semver-prefixed but are not release tags), "(devel)", date stamps, and ""
// (`go test` binaries and file-path builds carry no main module).
var moduleVersionRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// moduleVersion reads the main module version the Go toolchain embeds at
// link time (the same one `go version -m` reports), verbatim: "" when the
// build carries no main module at all. It is a package-level var so tests
// can stub it; CLASSIFICATION happens in releaseVersion via moduleVersionRe,
// so a stub can never smuggle a non-tag shape past the gate.
var moduleVersion = func() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return bi.Main.Version
}

// releaseVersion returns the release identity to report, by precedence:
// an explicit tag-shaped stamp (make release VERSION=vX.Y.Z on a tagged
// checkout — the acceptance override) wins; else the toolchain-embedded
// module tag (a tagged-checkout build or `go install pkg@vX.Y.Z`); else the
// explicit stamp as-is (the date from an untagged checkout); else "dev".
func releaseVersion() string {
	if moduleVersionRe.MatchString(version) {
		return version
	}
	if mv := moduleVersion(); moduleVersionRe.MatchString(mv) {
		return mv
	}
	if version != "" && version != "dev" {
		return version
	}
	return "dev"
}

// cmdVersion prints the release identity. The Makefile release target
// injects it via -ldflags "-X main.version=..." (a vX.Y.Z tag on a tagged
// checkout, a UTC date on an untagged one); unstamped builds fall back to
// the toolchain-embedded module version when it is a real vX.Y.Z (so
// `go install ...@v0.1.3` reports v0.1.3), and to "dev" otherwise.
//
// --json emits {"version": <identity>, "build": <main.version stamp>} for
// scripts; the human line adds "(build <stamp>)" only when the build stamp
// differs from the reported identity, so the unstamped path keeps its
// single-value output.
func cmdVersion(args []string) error {
	fs := newFlagSet("version")
	asJSON := fs.Bool("json", false, "emit version info as JSON")
	fs.Usage = func() { _, _ = fmt.Fprintf(fs.Output(), "boardctl version [--json]\n") }
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("version takes no positional args (got %q)", fs.Arg(0))
	}
	v := releaseVersion()
	if *asJSON {
		b, err := json.Marshal(struct {
			Version string `json:"version"`
			Build   string `json:"build"`
		}{Version: v, Build: version})
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(os.Stdout, "%s\n", b)
		return nil
	}
	// The parenthetical only appears when the raw stamp adds information
	// beyond the identity (e.g. "v0.1.3 (build 20260915)"); when the stamp
	// IS the identity — or absent — the line stays single-value.
	if version != "" && version != "dev" && version != v {
		_, _ = fmt.Fprintf(os.Stdout, "boardctl version %s (build %s)\n", v, version)
		return nil
	}
	_, _ = fmt.Fprintf(os.Stdout, "boardctl version %s\n", v)
	return nil
}

// ---------- stats ----------

func cmdStats(dir string, args []string) error {
	fs := newFlagSet("stats")
	args = reorderArgs(args, valueFlags("C"))
	asJSON := fs.Bool("json", false, "emit stats as JSON")
	all := fs.Bool("all", false, "include fixture rows")
	skipBad := useSkipBad(fs)
	var cdir string
	addCFlag(fs, &cdir)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "boardctl stats [--json] [--all] [--skip-bad-lines] [-C dir]\n")
	}
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("stats takes no positional args (got %q)", fs.Arg(0))
	}
	if dir == "" {
		dir = cdir
	}
	b, err := openBoard(dir)
	if err != nil {
		return err
	}
	armSkipBad(b, skipBad)
	st, err := b.ComputeStats(board.TaskFilter{All: *all})
	if err != nil {
		return err
	}
	if *asJSON {
		out, err := json.MarshalIndent(st, "", "  ")
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(os.Stdout, string(out))
		return exitError(reportSkipped(b))
	}
	_, _ = fmt.Fprint(os.Stdout, st.RenderText())
	return exitError(reportSkipped(b))
}
