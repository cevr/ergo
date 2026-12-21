#!/bin/sh
# trial-check.sh: the checks a trial tip must pass before it may keep an
# accepted head. Run it as "sh trial-check.sh" with the current directory a
# checkout of the repository; bin/ergo may be stale, so every check runs
# from the tree's own sources.
#
# It holds three classes of red that a clean text merge can still make, all
# found on 2026-12-13:
#   compiler: the compiler tree does not check (two heads green alone, red
#             merged: a function gained a parameter and a caller kept the
#             old call; compiler/testexec, S108);
#   std:      a std extern has no Go body its table can read (a derived
#             runtime/v1/files_gen.go kept the trial's side of a conflict;
#             runtime/v1.FSHostRootRemove, S108);
#   ratchet:  internal/stage0/stdlib/testdata/goshare.ratchet names a class
#             twice (two heads each raised one row and the rows merge kept
#             both).
#
# Output (exactly):
#   TRIAL CHECK REDS: <red check names, space-separated; empty when none>
#   TRIAL CHECK OK (<seconds> s)                       exit 0, no reds
#   TRIAL CHECK RED: <first red check>: <its first diagnostic, <=300 chars>
#                                                      exit 1
# TRIAL_CHECK_DIAGS=1 adds "TRIAL CHECK DIAG <name>: <diag>" lines for every
# red check, for a caller that must name one other than the first; the
# default output is unchanged.
# A check that times out (exit 124) is red, named "timed out"; a check
# killed for memory (137) is red, named "killed (out of memory?)". No
# wall-clock bound decides red or green: the 900 s timeout only stops a
# hung check and names it. Every check runs to its end; none stops at the
# first red.
#
# Each check runs under a bounded scope (24G, no swap, 8 procs) and the
# 900 s timeout. The three run at the same time: separate packages (the two
# std checks share a build cache entry), and together they are the trial's
# cheap floor.
set -u
. .git/lane.env 2>/dev/null || true
unset GOMEMLIMIT GOFLAGS 2>/dev/null || true
t=$(mktemp -d /tmp/opencode/trial-check.XXXXXX) || {
  echo "TRIAL CHECK REDS: compiler std ratchet"
  echo "TRIAL CHECK RED: mktemp: no temp folder"
  exit 1
}
case $t in /tmp/opencode/trial-check.*) ;; *)
  echo "TRIAL CHECK REDS: compiler std ratchet"
  echo "TRIAL CHECK RED: mktemp: unexpected folder $t"
  exit 1;;
esac
trap 'rm -rf "$t"' EXIT HUP INT TERM
start=$(date +%s)

run() { # run NAME COMMAND...: one bounded check; its output and exit in $t
  name=$1; shift
  systemd-run --user --scope -q -p MemoryMax=24G -p MemorySwapMax=0 -E GOMAXPROCS=8 \
    -- nice -n 10 timeout 900s "$@" >"$t/$name.log" 2>&1
  echo $? >"$t/$name.exit"
}

run compiler go test -count=1 -timeout 0 -run '^TestCompilerTreeChecksClean$' ./internal/selfhostcheck &
run std go test -count=1 -timeout 0 -run '^TestEachExternHasItsGoBody$' ./internal/stage0/stdlib &
run ratchet go test -count=1 -timeout 0 -run '^TestStdGoShareOnlyFalls$' ./internal/stage0/stdlib &
wait

# diag prints the first line of a check's log that names a diagnostic, else
# its first test error line, else its first line; tabs collapsed to spaces
# and cut at 300 characters.
diag() {
  f=$1
  line=$(grep -a -m1 -E '^[[:space:]]+S[0-9][0-9][0-9][[:space:]]' "$f" 2>/dev/null)
  [ -n "$line" ] || line=$(grep -a -m1 -E '^[[:space:]]+[A-Za-z0-9_]+_test\.go:[0-9]+:' "$f" 2>/dev/null)
  [ -n "$line" ] || line=$(grep -a -m1 -E 'S[0-9][0-9][0-9] ' "$f" 2>/dev/null)
  [ -n "$line" ] || line=$(grep -a -m1 . "$f" 2>/dev/null)
  [ -n "$line" ] || line="no output"
  line=$(printf '%s' "$line" | tr '\t' ' ' | sed -E 's/^[[:space:]]+//; s/[[:space:]]+/ /g')
  printf '%s' "$line" | cut -c1-300
}

reds=""
first=""
for name in compiler std ratchet; do
  e=$(cat "$t/$name.exit" 2>/dev/null) || e=125
  [ "$e" = 0 ] && continue
  if [ -z "$reds" ]; then reds=$name; else reds="$reds $name"; fi
  case $e in
    124) d="timed out" ;;
    137) d="killed (out of memory?)" ;;
    *) d=$(diag "$t/$name.log") ;;
  esac
  printf '%s' "$d" >"$t/$name.diag"
  if [ -z "$first" ]; then first=$name; first_diag=$d; fi
done
# TRIAL_CHECK_DIAGS=1 adds one line per red check, for a caller that must
# name the diagnostic of a check other than the first (trial-add.sh does);
# the default output is unchanged.
if [ "${TRIAL_CHECK_DIAGS:-0}" = 1 ]; then
  for name in compiler std ratchet; do
    [ -f "$t/$name.diag" ] && printf 'TRIAL CHECK DIAG %s: %s\n' "$name" "$(cat "$t/$name.diag")"
  done
fi
echo "TRIAL CHECK REDS: $reds"
if [ -n "$first" ]; then
  echo "TRIAL CHECK RED: $first: $first_diag"
  exit 1
fi
echo "TRIAL CHECK OK ($(( $(date +%s) - start )) s)"
exit 0
