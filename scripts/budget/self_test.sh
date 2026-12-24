#!/bin/sh
# self_test.sh: the tests of the host's budget wrappers — light.sh, heavy.sh
# and the scratch.sh both source — in POSIX sh, so the wrappers are tested
# without Go. The verify runner's step budget-self-test runs this file, and
# every row of testdata/mutants.json names it as its killer, command:self-test.
#
# A fake ergo records the arguments it is given and runs the command after
# them, so no budget is taken. Each run works in a temporary host of its
# own: a budget of 3 cores, a crit file naming the workspace "ws-crit", and
# two git workspaces, ws-crit and ws-lane.
#
# The caller's own width (a test under `ergo budget` has GOMAXPROCS set) is not the
# run's: a run's environment is the host's, as in the host's own scripts.
set -eu

unset GOMAXPROCS HEAVY_CORES ERGO_GATE_CPUS HEAVY_HELD ERGO_BUDGET_CEILING

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/budget-self-test.XXXXXX")
failures=0
host=

# cleanup: restore the modes the tests took away so the tree removes, and
# remove it.
cleanup() {
  rc=$?
  trap - EXIT
  if [ -d "$work" ]; then
    find -P "$work" -xdev -type d ! -perm -0700 -exec chmod u+rwx '{}' ';' >/dev/null 2>&1 || :
    rm -rf "$work" || echo "self_test.sh: cannot remove $work" >&2
  fi
  exit "$rc"
}
trap cleanup EXIT

# bad LABEL DETAIL: one check failed; the script fails at its end.
bad() {
  printf 'FAIL %s: %s\n' "$1" "$2" >&2
  failures=$((failures + 1))
}

# same LABEL ACTUAL WANT
same() {
  [ "$2" = "$3" ] || bad "$1" "got $2, want $3"
}

# gone LABEL PATH: PATH is absent, a dangling symbolic link included.
gone() {
  if [ -e "$2" ] || [ -L "$2" ]; then bad "$1" "$2 remains"; fi
}

# present LABEL PATH
present() {
  [ -e "$2" ] || bad "$1" "$2 is absent"
}

# want FILE ARG...: FILE with one ARG a line.
want() {
  f=$1
  shift
  printf '%s\n' "$@" > "$f"
}

# argv_is LABEL WANT: the fake ergo's arguments are WANT's, in order.
argv_is() {
  cmp -s "$2" "$host/args" || bad "$1: argv" "$(tr '\n' ' ' < "$host/args")want $(tr '\n' ' ' < "$2")"
}

# fake_ergo FILE: an ergo that records its arguments in $FAKE_ARGS and runs
# the command after them.
fake_ergo() {
  printf '%s\n' '#!/bin/sh' \
    'printf "%s\n" "$@" > "$FAKE_ARGS"' \
    'while [ "$1" != "--" ]; do shift; done' \
    'shift' \
    'exec "$@"' > "$1"
}

# make_readonly DIR: a folder a run left with its owner's write bit off.
make_readonly() {
  mkdir -p "$1"
  : > "$1/keep"
  chmod 555 "$1"
}

# new_host: a budget file of 3 cores, a crit file naming the workspace
# "ws-crit", a fake ergo, and two git workspaces, ws-crit and ws-lane.
new_host() {
  host=$(mktemp -d "$work/host.XXXXXX")
  mkdir -p "$host/tmp"
  printf 'cores 3\n' > "$host/budget.conf"
  printf 'ws-crit\n' > "$host/crit"
  fake_ergo "$host/ergo"
  chmod 755 "$host/ergo"
  git --no-optional-locks init -q "$host/ws-crit"
  git --no-optional-locks init -q "$host/ws-lane"
}

# host_env: the variables every run of the tests gets: its own TMPDIR under
# the host, the fake ergo and the file it records in.
host_env() {
  TMPDIR=$host/tmp
  ERGO_BUDGET_SCRATCH=
  ERGO_BUDGET=$host/budget.conf
  ERGO_BUDGET_CRIT=$host/crit
  ERGO_BUDGET_BIN=$host/ergo
  FAKE_ARGS=$host/args
  HEAVY_DIR=$host/heavy
  GOCACHE= # The fake ergo builds nothing; heavy.sh need not seed or copy the host cache.
  export TMPDIR ERGO_BUDGET_SCRATCH ERGO_BUDGET ERGO_BUDGET_CRIT ERGO_BUDGET_BIN FAKE_ARGS HEAVY_DIR GOCACHE
}

# run_light WS OUT ARG...: light.sh from workspace WS with the host's
# variables; its output to OUT; its exit code.
run_light() {
  ws=$1
  out=$2
  shift 2
  (
    cd "$host/$ws"
    host_env
    exec sh "$script_dir/light.sh" "$@"
  ) >"$out" 2>&1
}

# run_heavy WS OUT ARG...: heavy.sh, likewise.
run_heavy() {
  ws=$1
  out=$2
  shift 2
  (
    cd "$host/$ws"
    host_env
    exec sh "$script_dir/heavy.sh" "$@"
  ) >"$out" 2>&1
}

# run_fatal WHICH WS OUT ARG...: run a wrapper and stop the script if it
# fails, as a fatal check would.
run_fatal() {
  which=$1
  ws=$2
  out=$3
  shift 3
  rc=0
  "run_$which" "$ws" "$out" "$@" || rc=$?
  if [ "$rc" != 0 ]; then
    printf 'FAIL %s: %s %s: exit %s\n%s\n' "$which" "$ws" "$*" "$rc" "$(cat "$out")" >&2
    exit 1
  fi
}

# flag NAME: the value of --NAME in the fake ergo's arguments, before the
# "--" that ends them.
flag() {
  awk -v want="--$1" '
    $0 == "--" { exit }
    found { print; exit }
    $0 == want { found = 1 }
  ' "$host/args"
}

# TestLightCritComesOnlyFromTheCritFile: a light run is crit when its
# workspace is in the crit file, and lane otherwise, whatever the caller
# sets (2026-11-20: crit runs held 5 of 7 slots and lane waiters starved 40
# minutes, granted by LIGHT_CRIT in lanes' scripts). Mutant:
# budget-light-crit-from-env.
test_light_crit() {
  new_host
  run_fatal light ws-crit "$work/log" true
  same "a run of ws-crit, in the crit file: class" "$(flag class)" crit
  same "a run of ws-crit, in the crit file: lane" "$(flag lane)" ws-crit
  LIGHT_CRIT=1
  export LIGHT_CRIT
  run_fatal light ws-lane "$work/log" true
  unset LIGHT_CRIT
  same "a run of ws-lane with LIGHT_CRIT=1: class" "$(flag class)" lane
}

# TestLightPassesTheHostCeiling: the wrapper's argv with and without a
# ceiling, so the new wrapper still works with an old ergo binary until the
# host sets the variable. Mutants: budget-light-ceiling-ignored and
# ceiling-flag-always-passed.
test_light_ceiling() {
  new_host
  # No ceiling at all.
  want "$work/want" budget --config "$host/budget.conf" --width 4 --class lane --lane ws-lane \
    -- nice -n 19 true
  run_fatal light ws-lane "$work/log" true
  argv_is "no ceiling" "$work/want"
  # An empty ceiling passes no flag either.
  ERGO_BUDGET_CEILING=
  export ERGO_BUDGET_CEILING
  run_fatal light ws-lane "$work/log" true
  unset ERGO_BUDGET_CEILING
  argv_is "an empty ceiling" "$work/want"
  # A ceiling is a launch option, before the "--" that ends the options.
  want "$work/want" budget --config "$host/budget.conf" --width 4 --class lane --lane ws-lane \
    --ceiling 3G -- nice -n 19 true
  ERGO_BUDGET_CEILING=3G
  export ERGO_BUDGET_CEILING
  run_fatal light ws-lane "$work/log" true
  unset ERGO_BUDGET_CEILING
  argv_is "a 3G ceiling" "$work/want"
}

# TestRunsGetTheirOwnScratch: a light run gets a TMPDIR and GOTMPDIR of its
# own under the scratch root, removed when it ends, and its start sweeps a
# folder a killed run left (its lock free) but not one whose run still holds
# its lock (2026-11-20: killed runs left /tmp/ergo-mutants-*, /tmp/Test*
# and /tmp/go-build*, tens of GiB). Mutant: budget-scratch-no-sweep.
test_scratch_own() {
  new_host
  # The root is ergo-budget in the caller's TMPDIR, the volume the run's
  # scratch was on before.
  root=$host/tmp/ergo-budget
  outside=$host/outside
  mkdir -p "$outside" "$root/stale" "$root/live"
  : > "$outside/keep"
  : > "$root/stale/left"
  : > "$root/live/left"
  # A killed run's lock, free, and a live run's, held. A link out of the
  # root, in the stale folder: removing it removes the link, never what it
  # points to.
  exec 8>"$root/live.lock"
  flock -x 8
  : > "$root/stale.lock"
  ln -s "$outside" "$root/stale/out"
  run_fatal light ws-lane "$work/log" sh -c \
    'printf "%s\n%s\n" "$TMPDIR" "$GOTMPDIR" > "$0" && touch "$TMPDIR/made" && ln -s "$1" "$TMPDIR/out"' \
    "$work/tmpdir" "$outside"
  flock -u 8
  exec 8>&-
  dir=$(sed -n 1p "$work/tmpdir")
  same "the run's GOTMPDIR" "$(sed -n 2p "$work/tmpdir")" "$dir"
  same "the run's TMPDIR" "$(dirname "$dir")" "$root"
  gone "the run's folder" "$dir"
  gone "a killed run's folder (lock free)" "$root/stale"
  gone "a killed run's lock (lock free)" "$root/stale.lock"
  present "a running run's folder (lock held)" "$root/live/left"
  present "a link's target" "$outside/keep"
}

# TestScratchRemovesReadOnlyTrees: cleanup on exit and on the next run's
# sweep, without making the target of a symbolic link writable. Mutants:
# scratch-keeps-readonly-dirs, scratch-follows-linked-dirs.
test_scratch_readonly() {
  new_host
  root=$host/tmp/ergo-budget
  stale=$root/stale
  outside=$host/outside
  run_path=$host/run-path
  make_readonly "$outside"
  make_readonly "$stale/dr-x"
  ln -s "$outside" "$stale/out"
  # The stale folder can itself be a link.
  ln -s "$outside" "$root/stale-link"
  : > "$root/stale.lock"
  : > "$root/stale-link.lock"
  run_fatal light ws-lane "$work/log" sh -ec \
    'printf %s "$TMPDIR" > "$1"
     mkdir "$TMPDIR/dr-x"
     touch "$TMPDIR/dr-x/file"
     chmod a-w "$TMPDIR/dr-x"
     ln -s "$2" "$TMPDIR/out"' payload "$run_path" "$outside"
  if [ -s "$work/log" ]; then bad "a clean run prints no cleanup diagnostic" "$(cat "$work/log")"; fi
  dir=$(cat "$run_path")
  for d in "$stale" "$root/stale-link" "$dir"; do
    gone "scratch folder" "$d"
    gone "scratch lock" "$d.lock"
  done
  same "a link's target keeps its mode" "$(stat -c %a "$outside")" 555
  present "a link's target keeps its file" "$outside/keep"
}

# TestScratchRemovalFailureKeepsCommandStatus: rm fails even after a
# repair. A successful and a failing command each keep their own status and
# get one cleanup diagnostic naming the folder. Mutant:
# scratch-prints-raw-removal-errors.
test_scratch_failure() {
  for code in 0 17; do
    new_host
    printf '%s\n' '#!/bin/sh' 'set -eu' \
      'printf "rm: detail 1\nrm: detail 2\n" >&2' 'exit 42' > "$host/rm"
    chmod 755 "$host/rm"
    saved_path=$PATH
    PATH=$host:$PATH
    export PATH
    run_path=$host/run-path
    rc=0
    run_light ws-lane "$work/log" sh -ec 'printf %s "$TMPDIR" > "$1"; exit "$2"' payload "$run_path" "$code" || rc=$?
    PATH=$saved_path
    export PATH
    same "a command of status $code keeps it" "$rc" "$code"
    same "a command of status $code gets one cleanup line" "$(wc -l < "$work/log" | tr -d ' ')" 1
    grep -qF "$(cat "$run_path")" "$work/log" ||
      bad "a command of status $code: the cleanup line names its folder" "$(cat "$work/log")"
  done
}

# TestHeavyTakesItsDeclaredWidthInItsUnit: a heavy run takes the -p of its
# go test as its width, at most the budget's cores, in a unit of its own;
# its lane is heavy:<workspace>, and crit only from the crit file. It runs
# systemd units because that is what heavy.sh does. Mutants:
# budget-heavy-width-uncapped, budget-heavy-p-ignored,
# budget-heavy-crit-from-env.
test_heavy_width() {
  if ! systemctl --user show-environment >/dev/null 2>&1; then
    printf 'skip: heavy width (needs the user systemd)\n'
    return 0
  fi
  new_host
  HEAVY_NAME=budget-test-p-$(date +%s%N)
  HEAVY_CRIT=1
  HEAVY_CLASS=crit
  export HEAVY_NAME HEAVY_CRIT HEAVY_CLASS
  run_fatal heavy ws-lane "$work/log" sh -c true go test -p 2
  unset HEAVY_NAME HEAVY_CRIT HEAVY_CLASS
  same "heavy -p 2 from ws-lane with HEAVY_CRIT=1: width" "$(flag width)" 2
  same "heavy -p 2 from ws-lane with HEAVY_CRIT=1: class" "$(flag class)" lane
  same "heavy -p 2 from ws-lane with HEAVY_CRIT=1: lane" "$(flag lane)" heavy:ws-lane
  HEAVY_NAME=budget-test-wide-$(date +%s%N)
  HEAVY_CORES=8
  export HEAVY_NAME HEAVY_CORES
  run_fatal heavy ws-crit "$work/log" true
  unset HEAVY_NAME HEAVY_CORES
  same "heavy HEAVY_CORES=8 from ws-crit on a budget of 3: width" "$(flag width)" 3
  same "heavy HEAVY_CORES=8 from ws-crit on a budget of 3: class" "$(flag class)" crit
}

test_light_crit
test_light_ceiling
test_scratch_own
test_scratch_readonly
test_scratch_failure
test_heavy_width
if [ "$failures" != 0 ]; then
  printf 'self_test.sh: %s check(s) failed\n' "$failures" >&2
  exit 1
fi
printf 'self_test.sh: all pass\n'
