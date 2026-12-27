#!/bin/sh
# How much of conformance/check the two checkers answer alike, unit by unit:
# "bin/ergo-self check" against "bin/ergo check", with no regard to the want
# markers. A unit is a module case (a folder holding an ergo.mod, checked as
# ROOT/...) or, outside every module case, one .ergo file, checked alone.
# A unit whose sources hold an "import go" or an "extern go" line is left
# out and counted on stderr: it leaves with Go. No other list is read, so
# the entries of check-want-not-yet.txt are counted here.
#
# An answer is the sorted set of CODE@LINE in the "diagnostics" of --json; a
# lint finding is not in it. A run with no such answer (a panic, a signal,
# exit above 1, a package that did not load) is a difference that shows its
# last line. Each unit that differs is one line on stdout, with both sets;
# the last line is the count. A difference is no failure: the script fails
# only when it cannot count.
#
# Usage, from the repository root, after scripts/build-ergo.sh; needs jq:
#   sh scripts/land/check-same-sites.sh
set -eu
export LC_ALL=C
# CI keeps "ergo-self check" from writing its fixes into the fixtures.
export CI=1

# answer TOOL UNIT FILE prints the sorted set of CODE@LINE, separated by
# spaces, or "no answer (exit N): LAST LINE".
answer() {
	code=0
	"$1" check --json "$2" >"$3.out" 2>"$3.err" || code=$?
	# Stage 0 prints one report per package, and for a package it cannot load
	# a line on stderr in place of the report.
	if [ "$code" -le 1 ] && ! grep -v -E '(^|: )check failed$' "$3.err" | grep -q . &&
		jq -r -s 'if length == 0 or any(.[]; .diagnostics | type != "array") then error("no report") else .[].diagnostics[] | "\(.code)@\(.line // .span.line // 0)" end' "$3.out" >"$3.sites" 2>/dev/null; then
		sort -u "$3.sites" | paste -s -d ' ' -
		return
	fi
	echo "no answer (exit $code): $(cat "$3.out" "$3.err" | grep . | tail -n 1 | cut -c 1-300)"
}

# --unit DIR N UNIT, the script's call of itself for one unit, writes the
# unit's line to DIR/N.same or DIR/N.differs.
if [ "${1-}" = --unit ]; then
	self=$(answer bin/ergo-self "$4" "$2/$3.self")
	stage0=$(answer bin/ergo "$4" "$2/$3.stage0")
	case $self$stage0 in
	*'no answer (exit'*) verdict=differs ;;
	*) if [ "$self" = "$stage0" ]; then verdict=same; else verdict=differs; fi ;;
	esac
	echo "${4%/...}: ergo-self [$self], ergo [$stage0]" >"$2/$3.$verdict"
	rm "$2/$3.self."* "$2/$3.stage0."*
	exit 0
fi

[ $# -eq 0 ] || { echo "usage: sh scripts/land/check-same-sites.sh" >&2; exit 2; }
command -v jq >/dev/null || { echo "check-same-sites: needs jq" >&2; exit 2; }
for tool in bin/ergo bin/ergo-self; do
	[ -x "$tool" ] || { echo "check-same-sites: no $tool: run sh scripts/build-ergo.sh from the repository root" >&2; exit 2; }
done
t=$(mktemp -d /tmp/check-same-sites.XXXXXX)
trap 'rm -r "$t"' EXIT
trap 'exit 1' HUP INT TERM
mkdir "$t/units"

find conformance/check -name '*.ergo' | sort >"$t/files"
find conformance/check -name ergo.mod | sed 's|/ergo.mod$||' | sort >"$t/mods"
# Each file, a tab, its unit: the outermost module case above it, else itself.
awk 'NR == FNR { mod[$0] = 1; next } { e = $0; u = $0; while (sub("/[^/]*$", "", u) && u != "conformance/check") if (u in mod) e = u "/..."; print $0 "\t" e }' "$t/mods" "$t/files" >"$t/owner"
{ xargs grep -l -E '^[[:space:]]*(import|extern)[[:space:]]+go[[:space:]]' <"$t/files" || [ $? -le 123 ]; } >"$t/go-files"
awk -F '\t' 'NR == FNR { go[$1] = 1; next } $1 in go { print $2 }' "$t/go-files" "$t/owner" | sort -u >"$t/go"
cut -f 2 "$t/owner" | sort -u | comm -23 - "$t/go" >"$t/list"
total=$(wc -l <"$t/list")
[ "$total" -gt 0 ] || { echo "check-same-sites: no unit under conformance/check" >&2; exit 1; }

awk '{ printf "%06d\n%s\n", NR, $0 }' "$t/list" | xargs -n 2 -P 6 sh "$0" --unit "$t/units"
find "$t/units" -name '*.differs' | sort | xargs -r cat
same=$(find "$t/units" -name '*.same' | wc -l)
differs=$(find "$t/units" -name '*.differs' | wc -l)
[ $((same + differs)) -eq "$total" ] || { echo "check-same-sites: $((same + differs)) of $total units were judged" >&2; exit 1; }
echo "units left out for an import go or an extern go: $(wc -l <"$t/go")" >&2
echo "non-Go conformance/check units where bin/ergo-self check and bin/ergo check print the same CODE@LINE set: $same of $total"
