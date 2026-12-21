#!/bin/sh
# base-reds.sh: does a red step of a batch only repeat a red the base already has? Decided BY NAME, never by exit code.
#   base-reds.sh --names KIND LOG              print the failing names of LOG, one line, space-separated (empty: none)
#   base-reds.sh LABEL KIND HEADLOG BASELOG [PKG]
#       KIND gotest: the names are the top-level "--- FAIL: Name" lines; with PKG (a go test of ONE package, its import
#                    path) the head log is also judged by lib/judge-go.sh with the base's failing names as the allowed set.
#       KIND residue: the names are the rule names of the "Rule: finding" lines, and only when the log ends its run with
#                    "residue: N of M rules ..." (else the run did not get to its rules: no name).
#       Exit 0 and print "KNOWN AT BASE LABEL: names" when the head log names at least one failure and EVERY name it
#       names also fails in BASELOG. Otherwise exit 1 and print "NEW AT HEAD LABEL: names" (the names green at the base)
#       or "UNNAMED RED LABEL: why" (no failing name, a build failure, a panic, a timeout, an empty log, or BASELOG "-":
#       never subtracted).
# Written 2026-12-13 (AFTER-TABLE-GROUPS-ROWS-AND-BATCH-SUBTRACTS-BASE-REDS): batches q1, q2, q5 held every unit on reds main had.
V=$(cd "$(dirname "$0")" && pwd); J=${JUDGE_GO:-$V/../../lib/judge-go.sh}
names() { k=$1; f=$2; [ -s "$f" ] || return 0
  case $k in
    gotest) grep -a -E '^--- FAIL' "$f" | awk '{print $3}' | LC_ALL=C sort -u | tr '\n' ' ' ;;
    residue) grep -a -q -E '^residue: [0-9]+ of [0-9]+ rules ' "$f" || return 0
      grep -a -E '^[A-Z][A-Za-z0-9]*: ' "$f" | cut -d: -f1 | LC_ALL=C sort -u | tr '\n' ' ' ;;
    *) ;;
  esac; }
if [ "$1" = --names ]; then names "$2" "$3"; echo; exit 0; fi
l=$1; k=$2; h=$3; b=$4; p=$5
[ -n "$l" ] && [ -n "$k" ] && [ -n "$h" ] && [ -n "$b" ] || { echo "usage: base-reds.sh LABEL KIND HEADLOG BASELOG [PKG]" >&2; exit 2; }
[ -s "$h" ] || { echo "UNNAMED RED $l: the head log is missing or empty ($h): never subtracted"; exit 1; }
x=$(grep -a -c -E '\[(build|setup) failed\]|^panic: |^fatal error: ' "$h")
[ "$x" = 0 ] || { echo "UNNAMED RED $l: a build failure, panic or timeout in $h: never subtracted"; exit 1; }
hn=$(names "$k" "$h")
[ -n "$hn" ] || { echo "UNNAMED RED $l: no failing name in $h: never subtracted"; exit 1; }
[ "$b" != - ] || { echo "UNNAMED RED $l: not run at the base (failing: $hn): never subtracted"; exit 1; }
bn=$(names "$k" "$b")
new=""; for n in $hn; do case " $bn " in *" $n "*) ;; *) new="$new$n " ;; esac; done
if [ -n "$new" ]; then echo "NEW AT HEAD $l: $new(green at the base; the base fails: [$bn])"; exit 1; fi
if [ "$k" = gotest ] && [ -n "$p" ]; then
  jl=$(sh "$J" "$h" "$p" "$bn" "$l") || { echo "NEW AT HEAD $l: judge-go refuses: $jl"; exit 1; }
fi
echo "KNOWN AT BASE $l: $hn"; exit 0
