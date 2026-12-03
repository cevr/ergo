#!/bin/sh
# land.sh: the orchestrator's lander. It lands a group of heads on main: a
# candidate branch at main in the batch lane, a --no-ff merge of each head,
# the derived-file tools and currency checks, the heads' Light verify and the
# always-checks, the regenerate commit, then under one lock: the candidate to
# the hub, a fast-forward of the hub's main, origin's main, the work base.
#
#   land.sh precheck --head BRANCH=HASH...   pre-check heads; one OK or HOLD line each
#   land.sh run --group G --mode ordinary|bump --head BRANCH=HASH... [--verify CMD]...
#                                            land the heads (log: $LAND_LOG_DIR/gG.log)
#   land.sh status                           the begun landing, if any, and whether it runs
#   land.sh resume                           finish a landing whose process died, from a clean candidate
#   land.sh abandon                          end a dead landing: clean lane, lease ended at main
#
# Every host fact is a parameter (defaults: bite-cristian-hel, 32 threads,
# Ergo's alone):
#   LAND_HUB          the main checkout, the hub   (/home/exedev/Developer/personal/ergo)
#   LAND_BASE         the work base                (/workspaces/ergo)
#   LAND_LANE         the batch lane               (/workspaces/.work/ergo/wf10-batch-25)
#   LAND_LOG_DIR      logs gG.log                  ($HOME/.cache/baton/wf10/batch-22/logs)
#   LAND_STATE_DIR    landing.state and records    ($LAND_LOG_DIR)
#   LAND_LOCK         the landing lock             (/tmp/opencode/land.lock)
#   LAND_ORIGIN       the hub's origin remote      (origin)
#   LAND_STORE        the ledger store; never made here ($HOME/.local/state/orchestrate/ledger.db)
#   LAND_ORCHESTRATE  the ledger binary            (orchestrate)
#   LAND_REPO LAND_RUN LAND_ACTOR                  (ergo, wf10, opencode-root)
#   LAND_GOMAXPROCS   (16)   LAND_NICE (none)   LAND_CORES, a taskset list (none)
#   LAND_MEMORY_MAX   each tool's systemd scope cap (24G; empty: no scope)
#   LAND_WORK         work, for the rows and lines merge drivers (work)
#   LAND_BRANCH_PREFIX the hub's candidate branches (wf10/batch-)
#   LAND_VERIFY_TIMEOUT, LAND_AGREE_TIMEOUT  seconds per Light verify command (600; nb2agree 1200)
#   LAND_UNREACHABLE_MAX the Unreachable ratchet (empty: main's own count)
#   LAND_AFTER        a command run with the landed main's hash once the base is
#                     fast-forwarded, detached: the landing never waits on it and its
#                     exit is a line in $LAND_LOG_DIR/after.log, never the landing's
#                     (sh <this folder>/../verify-runner/trigger.sh --local: the deep
#                     runner; empty: none; a dry run must set it)
# The dry run's (scripts/land/dry.sh), honoured only when LAND_DRY_ROOT holds
# every path above and the origin: LAND_TOOLS=skip (tools and Go checks are
# logged, not run) and LAND_KILL_AT=STEP (the lander kills itself there).
#
# A landing writes landing.state as it goes (group, mode, main at its start,
# step reached, candidate, lease attempt) and holds run.lock while it, or a
# tool it started, lives. A call that finds the state with run.lock free says
# so; resume restarts it from a clean candidate, or finishes a landing that
# died after the hub or origin moved, so nothing is pushed twice.
set -u

HERE=$(cd "$(dirname "$0")" && pwd)
HUB=${LAND_HUB:-/home/exedev/Developer/personal/ergo}
BASE=${LAND_BASE:-/workspaces/ergo}
LANE=${LAND_LANE:-/workspaces/.work/ergo/wf10-batch-25}
LOGS=${LAND_LOG_DIR:-$HOME/.cache/baton/wf10/batch-22/logs}
STATE_DIR=${LAND_STATE_DIR:-$LOGS}
LOCK=${LAND_LOCK:-/tmp/opencode/land.lock}
ORIGIN=${LAND_ORIGIN:-origin}
STORE=${LAND_STORE:-$HOME/.local/state/orchestrate/ledger.db}
ORCH=${LAND_ORCHESTRATE:-orchestrate}
REPO=${LAND_REPO:-ergo}
RUN=${LAND_RUN:-wf10}
ACTOR=${LAND_ACTOR:-opencode-root}
LEASE_SECONDS=${LAND_LEASE_SECONDS:-3600}
PROCS=${LAND_GOMAXPROCS:-16}
NICE=${LAND_NICE:-}
CORES=${LAND_CORES:-}
MEMORY=${LAND_MEMORY_MAX-24G}
WORKBIN=${LAND_WORK:-work}
PREFIX=${LAND_BRANCH_PREFIX:-wf10/batch-}
VERIFY_TIMEOUT=${LAND_VERIFY_TIMEOUT:-600}
AGREE_TIMEOUT=${LAND_AGREE_TIMEOUT:-1200}
UNREACHABLE_MAX=${LAND_UNREACHABLE_MAX:-}
AFTER=${LAND_AFTER-sh $HERE/../verify-runner/trigger.sh --local}
TOOLS=${LAND_TOOLS:-run}
KILL_AT=${LAND_KILL_AT:-}
SF=$STATE_DIR/landing.state
NL='
'

fail() {
  printf 'land: %s\n' "$*" >&2
  exit 1
}

now() { date -u +%H:%MZ; }

# derived is the one definition of the derived set: files the tools make
# again after a merge, so a conflict in them alone holds no head. The
# pre-check and the merge both ask it.
derived() {
  case $1 in
    internal/linked/* | std/ergo.laws | internal/stage0front/stdsnap/std.snap | \
      internal/stage0front/stdsnap_gen.go | runtime/v1/files_gen.go | \
      internal/selfhostcheck/testdata/check_agree.sites) return 0 ;;
  esac
  return 1
}

# sources prints, space-separated, the files of the list $1 outside the
# derived set.
sources() {
  printf '%s\n' "$1" | while IFS= read -r f; do
    [ -n "$f" ] && ! derived "$f" && printf '%s ' "$f"
  done
}

# The rows and lines merge drivers of work, for every merge and merge-tree.
if w=$(command -v "$WORKBIN" 2>/dev/null) && [ -n "$w" ]; then
  export GIT_CONFIG_COUNT=2
  export GIT_CONFIG_KEY_0=merge.ergo-rows.driver
  export GIT_CONFIG_VALUE_0="$w merge-file -path %P rows %O %A %B >&2"
  export GIT_CONFIG_KEY_1=merge.ergo-lines.driver
  export GIT_CONFIG_VALUE_1="$w merge-file -path %P lines %O %A %B >&2"
fi

# conflicts prints the files a merge of $1 and $2 in the hub conflicts in.
conflicts() {
  out=$(git -C "$HUB" merge-tree --write-tree --name-only --no-messages "$1" "$2")
  r=$?
  case $r in
    0) ;;
    1) printf '%s\n' "$out" | sed 1d | sort -u ;;
    *) printf 'land: git merge-tree failed (%s) on %s %s\n' "$r" "$1" "$2" >&2; return 2 ;;
  esac
}

hub_main() { git -C "$HUB" rev-parse --verify --quiet refs/heads/main; }
origin_main() { git -C "$HUB" ls-remote "$ORIGIN" refs/heads/main | cut -f1; }
base_head() { git -C "$BASE" rev-parse --verify --quiet HEAD; }

# precheck reads "BRANCH HASH" lines from $1 and writes "BRANCH HASH SIDE"
# for each head that may land to $2; it prints OK or HOLD per head and
# fails when it holds any. A head is held when the hub's branch is not at
# its hash, or when it conflicts in a source file with main or with a head
# before it. A conflict in derived files alone takes the head's side of them
# ("theirs"), and that head ends the group: a later head waits for the next.
precheck() {
  main=$(hub_main) || fail "the hub $HUB has no main"
  held=0
  ended=
  : >"$2"
  while read -r b h; do
    reason=
    side=ours
    tip=$(git -C "$HUB" rev-parse --verify --quiet "refs/heads/$b^{commit}" || true)
    if [ -n "$ended" ]; then
      reason="waits for the next landing: $ended takes its side of a derived file"
    elif [ "$tip" != "$h" ]; then
      reason="the hub's $b is at ${tip:-nothing}, not $h"
    else
      files=$(conflicts "$main" "$h") || exit 2
      src=$(sources "$files")
      if [ -n "$src" ]; then
        reason="conflict with main in source: $src"
      elif [ -n "$files" ]; then
        side=theirs
      fi
      if [ -z "$reason" ]; then
        while read -r b2 h2 s2; do
          f2=$(conflicts "$h2" "$h") || exit 2
          s=$(sources "$f2")
          if [ -n "$s" ]; then
            reason="conflict with $b2 in source: $s"
            break
          fi
          [ -z "$f2" ] || side=theirs
        done <"$2"
      fi
    fi
    if [ -n "$reason" ]; then
      echo "HOLD $b $h: $reason"
      held=$((held + 1))
    else
      echo "OK $b $h ($side)"
      echo "$b $h $side" >>"$2"
      [ "$side" = ours ] || ended=$b
    fi
  done <"$1"
  [ "$held" -eq 0 ]
}

# State: key=value lines in landing.state, rewritten whole by rename.
sget() { sed -n "s/^$1=//p" "$SF" 2>/dev/null | head -n 1; }
sset() {
  { grep -v "^$1=" "$SF" 2>/dev/null; printf '%s=%s\n' "$1" "$2"; } >"$SF.new" && mv -f "$SF.new" "$SF"
}

# mark records the step reached; the dry run's kill point is here.
mark() {
  sset step "$1"
  if [ -n "$KILL_AT" ] && [ "$KILL_AT" = "$1" ]; then
    echo "KILLED at $1 (LAND_KILL_AT)"
    kill -KILL $$
  fi
}

# finish files the state as gG.state with its result; no landing is begun after.
finish_state() {
  sset result "$1"
  mv -f "$SF" "$STATE_DIR/g$G.state"
}

# The ledger's landing lease, one command id per attempt.
lease_begin() {
  "$ORCH" landing-begin --store "$STORE" --json --actor "$ACTOR" --command-id "lb-g$G-$1" \
    --repo "$REPO" --run "$RUN" --expected-head "$P" --lifetime-seconds "$LEASE_SECONDS"
}
lease_end() {
  "$ORCH" landing-end --store "$STORE" --json --actor "$ACTOR" --command-id "le-g$G-$(sget attempt)" \
    --repo "$REPO" --run "$RUN" --new-head "$1"
}

# run_lock takes run.lock on fd 8 for this process and every tool it
# starts, so a tool that outlives a killed lander still counts as live.
run_lock() {
  mkdir -p "$STATE_DIR" "$LOGS" || fail "cannot make $STATE_DIR or $LOGS"
  exec 8>"$STATE_DIR/run.lock"
  flock -n 8
}

# bounded runs a tool in the host's bounds.
bounded() {
  [ -z "$CORES" ] || set -- taskset -c "$CORES" "$@"
  [ -z "$NICE" ] || set -- nice -n "$NICE" "$@"
  [ -z "$MEMORY" ] || set -- systemd-run --user --scope -q -p MemoryMax="$MEMORY" -p MemorySwapMax=0 -- "$@"
  "$@"
}

step() {
  echo "== $*"
  "$@"
  r=$?
  echo "exit $r $(now)"
  [ "$r" = 0 ] || failed "$r"
}

tool() {
  if [ "$TOOLS" = skip ]; then
    echo "== $*"
    echo "exit 0 $(now) (skipped: LAND_TOOLS=skip)"
    return
  fi
  step bounded "$@"
}

clean_lane() {
  git -C "$LANE" merge --abort >/dev/null 2>&1 || true
  git -C "$LANE" reset -q --hard
  git -C "$LANE" clean -fdq
}

merge_tip() {
  git merge -q --no-ff -m "merge: $1 (orchestrator)" "$1" && return 0
  u=$(git diff --name-only --diff-filter=U)
  [ -n "$u" ] || { echo "merge of $1 failed with no conflicted file"; git merge --abort 2>/dev/null; return 7; }
  c=$(sources "$u")
  if [ -n "$c" ]; then
    echo "CONFLICT in source: $c"
    git merge --abort
    return 7
  fi
  for f in $u; do
    git checkout --"$2" -- "$f" && git add -- "$f" || return 7
  done
  git commit -q --no-edit
}

# unreachable_count counts the Unreachable( calls of the Ergo source at
# commit $1, or in the worktree (untracked files too) when $1 is empty.
unreachable_count() {
  if [ -n "$1" ]; then
    set -- "$1"
  else
    set -- --untracked
  fi
  git grep -F -e 'Unreachable(' "$1" -- 'std/*.ergo' 'compiler/*.ergo' 'modules/*.ergo' 'examples/*.ergo' 'hosts/*.ergo' | wc -l
}

# light_verify runs the heads' Light verify commands, then the
# always-checks, in both modes.
light_verify() {
  n=$(grep -c . "$VF")
  echo "== LIGHT VERIFY ($n)"
  while IFS= read -r c; do
    [ -n "$c" ] || continue
    t=$VERIFY_TIMEOUT
    case $c in *nb2agree.sh*) t=$AGREE_TIMEOUT ;; esac
    echo "-- $c"
    bounded timeout "$t" sh -c "$c" </dev/null
    r=$?
    [ "$r" = 0 ] || { echo "VERIFY FAILED: exit $r"; return 1; }
  done <"$VF"
  max=${UNREACHABLE_MAX:-$(unreachable_count "$P")}
  have=$(unreachable_count '')
  echo "-- Unreachable ratchet: $have calls, at most $max"
  [ "$have" -le "$max" ] || { echo "VERIFY FAILED: the Unreachable ratchet"; return 1; }
  if [ "$TOOLS" = skip ]; then
    echo "-- format fixpoint, std checks, nb2agree: skipped (LAND_TOOLS=skip)"
  else
    echo "-- go test -count=1 -run '^TestFormatIsTheCorpusFixpoint$' ./internal/stage0/syntax"
    bounded go test -count=1 -run '^TestFormatIsTheCorpusFixpoint$' ./internal/stage0/syntax ||
      { echo "VERIFY FAILED: format fixpoint"; return 1; }
    echo "-- the std checks"
    bounded go test -count=1 -short -run 'TestStdGoShareOnlyFalls|TestStdSnapshotIsCurrent|TestStdExternCallersHoldAuthority|TestStdLawLedger|TestStdHostProvidersHaveAuthority' ./internal/stage0/stdlib ||
      { echo "VERIFY FAILED: std checks"; return 1; }
    if [ -n "$(git diff --name-only "$P" HEAD -- compiler/nb2 std)" ]; then
      echo "-- GOMAXPROCS=4 sh compiler/nb2/nb2agree.sh (compiler/nb2 or std touched)"
      GOMAXPROCS=4 bounded timeout "$AGREE_TIMEOUT" sh compiler/nb2/nb2agree.sh "${TMPDIR:-/tmp}/nb2agree-g$G" </dev/null ||
        { echo "VERIFY FAILED: nb2agree"; return 1; }
    fi
  fi
  echo "VERIFY OK"
}

# failed ends a landing that stopped. Before the hub and origin moved:
# the lane is cleaned and the lease ended at main. After: the state stays
# for resume, which finishes it.
failed() {
  exec 9>&-
  hm=$(hub_main)
  om=$(origin_main)
  if [ "$hm" = "$P" ] && [ "$om" = "$P" ]; then
    clean_lane
    lease_end "$P"
    finish_state failed
    echo "DONE FAILED"
    echo "DONE FAILED g$G exit $1: nothing landed; $LOG" >&3
  else
    echo "the hub's main ($hm) or origin's ($om) moved past $P: run land.sh resume to finish"
    echo "DONE FAILED"
    echo "DONE FAILED g$G exit $1: partial landing; run land.sh resume; $LOG" >&3
  fi
  exit "$1"
}

landed() {
  echo "LANDED main $(git -C "$HUB" rev-parse --short=9 main) origin $(origin_main | cut -c1-9) base $(git -C "$BASE" rev-parse --short=9 HEAD) $(now)"
  git -C "$HUB" diff --shortstat "$P..main"
  lease_end "$C" || echo "lease end at $C failed"
  finish_state landed
  after_landing "$(git -C "$HUB" rev-parse main)"
  echo "DONE OK"
  echo "DONE OK g$G main $C" >&3
  exit 0
}

# after_landing starts LAND_AFTER with the landed hash in its own session,
# without the lander's locks or output: a hook that fails, hangs or outlives
# the lander never fails, delays or holds a landing.
after_landing() {
  [ -n "$AFTER" ] || return 0
  a=$LOGS/after.log
  echo "AFTER $1: $AFTER (log $a)"
  s=
  command -v setsid >/dev/null && s=setsid
  # shellcheck disable=SC2016
  $s sh -c 'echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) start g$2 $1: $3"; sh -c "$3 \"\$1\"" after "$1"; echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) end g$2 $1: exit $?"' \
    after "$1" "$G" "$AFTER" </dev/null >>"$a" 2>&1 3>&- 8>&- 9>&- &
}

# land_base fast-forwards the base and ends the landing.
land_base() {
  git -C "$BASE" fetch -q "$HUB" main && git -C "$BASE" merge -q --ff-only FETCH_HEAD ||
    { echo "landing step failed: base"; failed 4; }
  exec 9>&-
  mark base
  landed
}

# land_origin pushes main to origin (the hub's main is the candidate).
land_origin() {
  git -C "$HUB" push -q "$ORIGIN" main || { echo "landing step failed: origin"; failed 4; }
  mark origin
  land_base
}

# do_landing builds the candidate in the clean lane and lands it.
do_landing() {
  cd "$LANE" || exit 9
  export GOMAXPROCS="$PROCS" GOTOOLCHAIN=local ERGO_FALLBACK=off
  unset GOMEMLIMIT
  mark begun
  branches=$(cut -d' ' -f1 "$HF" | tr '\n' ' ')
  # shellcheck disable=SC2086
  step git fetch -q "$HUB" main $branches
  step git checkout -q -B "$PREFIX$G" "$P"
  while read -r b h s; do
    step merge_tip "$h" "$s" </dev/null
  done <"$HF"
  mark merged
  tool go run ./scripts/exportgen
  tool sh "$HERE/update-bodies.sh"
  if [ "$MODE" = bump ]; then
    tool go run ./scripts/linked
    tool go build -o bin/ergo ./cmd/ergo
  fi
  tool go run ./scripts/stdlaws
  tool go test -count=1 ./internal/stage0front -run '^TestStdSnapshotIsCurrent$' -update-std-snapshot
  if [ "$MODE" = bump ]; then
    tool go run ./scripts/linked
    tool go build -o bin/ergo ./cmd/ergo
  fi
  tool go build ./...
  tool go test -count=1 -run '^TestStdSnapshotIsCurrent$' ./internal/stage0front
  tool go test -count=1 -run '^TestBodyTableIsCurrent$' ./runtime/v1
  tool go test -count=1 -run '^TestLinkedGoIsFresh$' ./cmd/ergo
  tool go run ./scripts/dodfloor -check
  [ "$MODE" = bump ] || tool go build -o bin/ergo ./cmd/ergo
  mark regenerated
  light_verify || { echo "exit 1 $(now)"; failed 1; }
  echo "exit 0 $(now)"
  mark verified
  echo "== go run ./scripts/residue -fix (recorded, not blocking)"
  if [ "$TOOLS" = skip ]; then
    echo "RESIDUE exit skipped $(now)"
  else
    bounded go run ./scripts/residue -fix
    echo "RESIDUE exit $? $(now)"
  fi
  git add -A && git commit -q -m "chore: regenerate after landing g$G" || true
  [ -z "$(git status --short --untracked-files=no)" ] ||
    { echo "dirty after regen"; git status --short | head; failed 6; }
  C=$(git rev-parse HEAD)
  sset candidate "$C"
  mark committed
  [ "$(git -C "$HUB" branch --show-current)" = main ] && [ -z "$(git -C "$HUB" status --short --untracked-files=no)" ] &&
    [ "$(hub_main)" = "$P" ] || { echo "hub not on a clean main at $P"; failed 5; }
  [ "$(origin_main)" = "$P" ] && [ "$(base_head)" = "$P" ] || { echo "origin or base not at $P"; failed 5; }
  exec 9>"$LOCK"
  flock 9
  git push -q "$HUB" "+HEAD:refs/heads/$PREFIX$G" && git -C "$HUB" merge -q --ff-only "$PREFIX$G" ||
    { echo "landing step failed: hub"; failed 4; }
  mark hub
  land_origin
}

# load reads the begun landing's state into the globals.
load() {
  G=$(sget group)
  MODE=$(sget mode)
  P=$(sget main)
  C=$(sget candidate)
  HF=$STATE_DIR/g$G.heads
  VF=$STATE_DIR/g$G.verify
  LOG=$LOGS/g$G.log
}

dry_guard() {
  [ "$TOOLS" = run ] && [ -z "$KILL_AT" ] && return 0
  [ "$TOOLS" = skip ] || [ "$TOOLS" = run ] || fail "LAND_TOOLS is run or skip, not $TOOLS"
  root=${LAND_DRY_ROOT:-}
  [ -n "$root" ] || fail "LAND_TOOLS=skip and LAND_KILL_AT are the dry run's: LAND_DRY_ROOT must hold every path"
  [ "${LAND_AFTER+set}" = set ] || fail "dry run: LAND_AFTER must be set (empty for none), so no dry landing feeds the real runner"
  url=$(git -C "$HUB" remote get-url "$ORIGIN") || fail "the hub has no remote $ORIGIN"
  for p in "$url" "$HUB" "$BASE" "$LANE" "$STORE" "$STATE_DIR" "$LOGS" "$LOCK"; do
    case $p in "$root"/?*) ;; *) fail "dry run: $p is not under $root" ;; esac
  done
}

need() {
  [ -f "$STORE" ] || fail "no ledger store at $STORE (the lander never makes one)"
  command -v "$ORCH" >/dev/null || fail "no $ORCH"
  [ -d "$HUB/.git" ] || fail "no hub at $HUB"
  [ -d "$BASE/.git" ] || fail "no base at $BASE"
  [ -d "$LANE/.git" ] || fail "no batch lane at $LANE"
  dry_guard
}

# status prints the begun landing; exit 0 when none or running, 3 when
# begun with no live process.
cmd_status() {
  [ -f "$SF" ] || { echo "no landing begun"; return 0; }
  load
  if ! (flock -n 8) 8>"$STATE_DIR/run.lock"; then
    echo "landing g$G ($MODE) running: step $(sget step) (pid $(sget pid))"
    return 0
  fi
  say_dead
  return 3
}

say_dead() {
  echo "landing g$G ($MODE) begun at $P has no live process; step reached: $(sget step); candidate: ${C:-none}. land.sh resume restarts or finishes it; land.sh abandon ends it"
}

parse_heads() {
  HEADS=
  VERIFY=
  G=
  MODE=
  while [ "$#" -gt 0 ]; do
    case $1 in
      --head)
        [ "$#" -ge 2 ] || fail '--head needs BRANCH=HASH'
        b=${2%%=*}
        h=${2#*=}
        printf '%s\n' "$h" | grep -Eq '^[0-9a-f]{40}$' || fail "not a 40-hex hash: $2"
        git check-ref-format --branch "$b" >/dev/null 2>&1 || fail "not a branch name: $b"
        HEADS="$HEADS$b $h$NL"
        shift 2
        ;;
      --verify)
        [ "$#" -ge 2 ] || fail '--verify needs a command'
        case $2 in *"$NL"*) fail 'a --verify command is one line' ;; esac
        VERIFY="$VERIFY$2$NL"
        shift 2
        ;;
      --group) [ "$#" -ge 2 ] || fail '--group needs a name'; G=$2; shift 2 ;;
      --mode) [ "$#" -ge 2 ] || fail '--mode needs ordinary or bump'; MODE=$2; shift 2 ;;
      *) fail "unknown argument: $1" ;;
    esac
  done
  [ -n "$HEADS" ] || fail 'no --head'
}

cmd_precheck() {
  parse_heads "$@"
  tmp=$(mktemp) || fail 'mktemp'
  printf '%s' "$HEADS" >"$tmp.in"
  precheck "$tmp.in" "$tmp"
  r=$?
  rm -f "$tmp" "$tmp.in"
  return "$r"
}

cmd_run() {
  parse_heads "$@"
  case $G in '' | *[!A-Za-z0-9._-]*) fail "--group is a name of letters, digits, '.', '_' or '-': '$G'" ;; esac
  case $MODE in ordinary | bump) ;; *) fail "--mode is ordinary or bump, not '$MODE'" ;; esac
  need
  run_lock || fail 'a landing is running (run.lock is held)'
  [ ! -f "$SF" ] || { load; say_dead; exit 3; }
  LOG=$LOGS/g$G.log
  HF=$STATE_DIR/g$G.heads
  VF=$STATE_DIR/g$G.verify
  [ ! -e "$LOG" ] && [ ! -e "$STATE_DIR/g$G.state" ] || fail "group $G was used already ($LOG)"
  [ -z "$(git -C "$LANE" status --short --untracked-files=no)" ] || fail "the batch lane $LANE is dirty"
  P=$(hub_main) || fail 'the hub has no main'
  printf '%s' "$HEADS" >"$HF.in"
  pre=$(precheck "$HF.in" "$HF")
  r=$?
  printf '%s\n' "$pre"
  [ "$r" = 0 ] || fail "the pre-check holds a head; nothing begun"
  printf '%s' "$VERIFY" >"$VF"
  printf 'group=%s\nmode=%s\nmain=%s\nattempt=1\npid=%s\nstep=begin\n' "$G" "$MODE" "$P" "$$" >"$SF"
  out=$(lease_begin 1) || { mv -f "$SF" "$STATE_DIR/g$G.state"; fail "landing-begin refused: $out"; }
  exec 3>&1 >>"$LOG" 2>&1
  echo "# landing g$G MODE $MODE on main $P $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf '%s\n' "$pre"
  do_landing
}

cmd_resume() {
  [ -f "$SF" ] || fail 'no landing begun'
  need
  run_lock || fail 'the landing is running (run.lock is held)'
  load
  attempt=$(($(sget attempt) + 1))
  sset attempt "$attempt"
  sset pid "$$"
  exec 3>&1 >>"$LOG" 2>&1
  echo "== RESUME g$G (attempt $attempt): the landing had no live process at step $(sget step) $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  hm=$(hub_main)
  om=$(origin_main)
  if [ -n "$C" ] && [ "$om" = "$C" ]; then
    echo "origin's main is the candidate $C: landed already"
    [ "$hm" = "$C" ] || { echo "but the hub's main is $hm"; echo "DONE FAILED"; exit 5; }
    exec 9>"$LOCK"
    flock 9
    [ "$(base_head)" = "$C" ] && { exec 9>&-; landed; }
    land_base
  elif [ -n "$C" ] && [ "$hm" = "$C" ] && [ "$om" = "$P" ]; then
    echo "the hub's main is the candidate $C; origin is at $P"
    exec 9>"$LOCK"
    flock 9
    land_origin
  elif [ "$hm" = "$P" ] && [ "$om" = "$P" ]; then
    echo "main is still $P: restart from a clean candidate"
    clean_lane
    lease_begin "$attempt" || { echo "landing-begin refused"; echo "DONE FAILED"; exit 5; }
    sset candidate ''
    C=
    do_landing
  else
    echo "main moved: hub $hm origin $om, not $P or the candidate ${C:-none}; land.sh abandon ends the landing"
    echo "DONE FAILED"
    echo "DONE FAILED g$G: main moved under the landing" >&3
    exit 5
  fi
}

cmd_abandon() {
  [ -f "$SF" ] || fail 'no landing begun'
  need
  run_lock || fail 'the landing is running (run.lock is held)'
  load
  hm=$(hub_main)
  om=$(origin_main)
  [ "$hm" = "$P" ] && [ "$om" = "$P" ] || fail "main moved (hub $hm, origin $om): run land.sh resume"
  clean_lane
  lease_end "$P" >/dev/null || fail 'landing-end refused'
  finish_state abandoned
  echo "abandoned landing g$G: the batch lane is clean and the lease ended at $P" | tee -a "$LOG"
}

command=${1:-}
[ "$#" -gt 0 ] && shift
case $command in
  precheck) cmd_precheck "$@" ;;
  run) cmd_run "$@" ;;
  status) cmd_status ;;
  resume) cmd_resume ;;
  abandon) cmd_abandon ;;
  *) sed -n '2,12p' "$0" >&2; exit 2 ;;
esac
