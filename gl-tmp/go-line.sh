#!/bin/sh
# go-line.sh: the one reader of go-lines.tsv (beside it). Run it at the root of the judged tree. (QUEUE-RUNS-A-GO-CHECK-ONLY-WHILE-ITS-PACKAGE-IS-TRACKED, 2026-12-22)
#   go-line.sh NAME [ARG...]     print the command of row NAME: its Go command while git tracks a .go file in every package of the row, else its Ergo
#                                command, else (none: WHY) an echo that says so. A row that is missing, or whose package is gone with no
#                                replacement named, exits 3 and prints a command that says why and exits 3: a caller that runs it is red.
#   go-line.sh --line LINE       print LINE with the Go command it ends in replaced, when a row without arguments has that Go command and its package is
#                                gone; else print LINE as it is (batch-acceptC.sh: a unit's own accept line).
#   go-line.sh native DIR [WALK] run the tests of every package the Go route leaves out of module DIR under bin/ergo-self (row native-only). The list is the
#                                tool's: the "native only: PATH (why)" lines of WALK, a log of "ergo check ./..." in DIR, else of one run here.
#                                Exit 1 with a "native red: PATH exit N: ..." line per red package; 3 when the walk gave no list to read.
# A command that names bin/ergo-self builds it first when it is not there or is older than the last move of HEAD (a lane's copied bin/). GO_LINE_SELF=PATH: use (and build, once, under a lock) that file instead: a
# checkout whose bin/ may be stale. GO_LINE_ERGO=PATH: the ergo that "native" asks (default bin/ergo).
V=$(cd "$(dirname "$0")" && pwd); TABLE=${GO_LINE_TABLE:-$V/go-lines.tsv}
refuse() { echo "GO LINE REFUSED: $*" >&2; printf "echo 'GO LINE REFUSED: %s'; exit 3\n" "$(printf '%s' "$*" | tr -d "'")"; exit 3; }
[ -s "$TABLE" ] || refuse "no table $TABLE"
col() { awk -F'\t' -v n="$1" -v c="$2" '!/^#/ && $1 == n { print $c }' "$TABLE"; }
# fill TEXT ARG...: TEXT with @1 to @5 replaced, read once from left to right (an argument is never read again)
fill() { f_rest=$1; shift; f_out=
  while :; do case $f_rest in *@[1-5]*) ;; *) break;; esac
    f_pre=${f_rest%%@[1-5]*}; f_rest=${f_rest#"$f_pre"@}; f_n=${f_rest%"${f_rest#?}"}; f_rest=${f_rest#?}
    eval "f_v=\${$f_n-}"; f_out=$f_out$f_pre$f_v; done
  printf '%s' "$f_out$f_rest"; }
# tracked PACKAGE...: git tracks a .go file in each one
tracked() { for p in "$@"; do p=${p#./}
    case $p in .) g=':(glob)*.go';; */...) g=":(glob)${p%/...}/**/*.go";; *) g=":(glob)$p/*.go";; esac
    [ -n "$(git ls-files -- "$g" | head -n 1)" ] || { gone=$p; return 1; }; done; }
self_first() { # the command, after the build of the self-hosted ergo it names
  case $1 in *bin/ergo-self*) ;; *) printf '%s\n' "$1"; return;; esac
  if [ -n "${GO_LINE_SELF:-}" ]; then s=$GO_LINE_SELF
    printf '%s\n' "flock $s.lock sh -c '[ -x $s ] || { sh scripts/build-ergo.sh && cp bin/ergo-self $s; }' > $s.build.log 2>&1 || { cat $s.build.log; exit 1; }; $(printf '%s' "$1" | sed "s#\(\.\./\)*bin/ergo-self#$s#g")"
  else printf '%s\n' "{ { [ -x bin/ergo-self ] && [ bin/ergo-self -nt \"\$(git rev-parse --git-path logs/HEAD)\" ]; } || sh scripts/build-ergo.sh > bin/ergo-self.build.log 2>&1; } && $1"; fi; }
replacement() { # replacement NAME [ARG...]: the row's Ergo column as a command
  r_n=$1; shift; r_e=$(col "$r_n" 4)
  case $r_e in "") refuse "$r_n: its package $gone is gone from this tree and go-lines.tsv names no replacement";;
    "none: "?*) printf "echo '%s'\n" "$r_n: not run, $gone is gone from this tree ($(printf '%s' "${r_e#none: }" | tr -d "'"))";;
    *) self_first "$(fill "$r_e" "$@")";; esac; }
case ${1:-} in
"") refuse "no row named";;
--line) git rev-parse --git-dir > /dev/null 2>&1 || refuse "not in a git tree"
  # the longest Go command the line ends in
  n=$(L=$2 awk -F'\t' '!/^#/ && $3 != "-" && $3 !~ /@[1-5]/ { l = ENVIRON["L"]; k = length($3); if (k <= length(l) && k > best && substr(l, length(l) - k + 1) == $3) { best = k; n = $1 } } END { print n }' "$TABLE")
  if [ -z "$n" ] || tracked $(col "$n" 2); then printf '%s\n' "$2"; exit 0; fi
  g=$(col "$n" 3); r=$(replacement "$n") || { printf '%s\n' "$r"; exit 3; }; printf '%s\n' "${2%"$g"}$r";;
native) d=$2; w=${3:-}; root=$(git rev-parse --show-toplevel) || exit 3; ergo=${GO_LINE_ERGO:-$root/bin/ergo}; self=${GO_LINE_SELF:-$root/bin/ergo-self}
  mod=$(awk '$1 == "module" { print $2; exit }' "$root/$d/ergo.mod" 2> /dev/null); [ -n "$mod" ] || { echo "native red: $d has no ergo.mod with a module line"; exit 3; }
  t=$(mktemp -d "${TMPDIR:-/tmp}/go-line.XXXXXX") || exit 3; trap 'rm -r -f "$t"' EXIT
  if [ -z "$w" ]; then w=$t/walk; (cd "$root/$d" && "$ergo" check ./...) > "$w" 2>&1; e=$?
    [ $e -le 2 ] || { echo "native red: $d: ergo check ./... ended with exit $e: no list of the packages it leaves out"; tail -n 3 "$w"; exit 3; }; fi
  [ -s "$w" ] || { echo "native red: $d: the walk said nothing: no list of the packages it leaves out"; exit 3; }
  sed -n 's/^native only: \([^ ]*\) (.*/\1/p' "$w" | sort -u > "$t/left"
  if [ ! -s "$t/left" ]; then echo "native: $d: the Go route leaves no package out"; exit 0; fi
  if [ ! -x "$self" ] || { [ "$self" = "$root/bin/ergo-self" ] && [ ! "$self" -nt "$(cd "$root" && git rev-parse --path-format=absolute --git-path logs/HEAD)" ]; }; then (cd "$root" && sh scripts/build-ergo.sh && { [ "$self" = "$root/bin/ergo-self" ] || cp bin/ergo-self "$self"; }) > "$t/build" 2>&1 || { echo "native red: $d: bin/ergo-self does not build: $(tail -n 1 "$t/build")"; exit 1; }; fi
  row=$(col native-only 4); [ -n "$row" ] || { echo "native red: $d: go-lines.tsv has no native-only row"; exit 3; }
  rc=0; while IFS= read -r p; do
    case $p in "$mod") rel=.;; "$mod"/*) rel=./${p#"$mod"/};; *) echo "native red: $p is not a package of $mod"; rc=1; continue;; esac
    (cd "$root/$d" && sh -c "$(fill "$row" "$root/std" "$self" "$rel")") > "$t/log" 2>&1 < /dev/null; e=$?; cat "$t/log"
    if [ $e = 0 ]; then echo "native ok: $p"; else rc=1; echo "native red: $p exit $e: $(grep -a -m1 -E '^(FAIL|panic|DISAGREE)|S[0-9][0-9][0-9] ' "$t/log" | cut -c1-200)"; fi
  done < "$t/left"; exit $rc;;
*) n=$1; shift; [ "$(col "$n" 1 | grep -c .)" = 1 ] || refuse "go-lines.tsv has not one row $n"
  git rev-parse --git-dir > /dev/null 2>&1 || refuse "$n: not in a git tree"
  if tracked $(fill "$(col "$n" 2)" "$@"); then printf '%s\n' "$(fill "$(col "$n" 3)" "$@")"; else replacement "$n" "$@"; fi;;
esac
