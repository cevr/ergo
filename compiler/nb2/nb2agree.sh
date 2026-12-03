#!/bin/sh
# nb2agree.sh OUT: the oracle for nb2's interpreter. Builds compiler/nb2/cmd/nb2
# and the Go route's corpus binary with the tree's bin/ergo, runs every program
# of the corpus on the Go route and compares its observation, whole values, with
# the interpreter's (OUT/corpus/NAME.nb2), the native executable's
# (OUT/corpus/NAME.native, compiler/nb2/emit's) and the counted native
# executable's (OUT/corpus/NAME.native.rc, its leak check), each run under a
# 1 GiB memory bound. The run loop writes one line per (program, tier) to
# OUT/outcomes.txt, "NAME TIER KIND DETAIL" (tier go, interp, native or
# rcnative; kind oracle, agree, refused, disagree, leak or crash; detail the
# observation, the leak line or "exit N", newlines written as \n), and
# scripts/agreejudge judges it against compiler/nb2/testdata/oracle-wrong.txt
# and known-found.txt. A row of those lists is "NAME TIERS KIND TEXT -- REASON"
# and excuses only a failure of KIND on one of the comma-separated TIERS whose
# detail contains TEXT; any other failure of a listed program counts, and a
# row naming a tier that does not fail is stale. The judge prints one line
# per failure, excused row and stale row, then "agree A refused R disagree D
# of N (oracle GOVERSION GOEXPERIMENT=X)" for the interpreter, "native agree
# A refused R disagree D of N (oracle ...)", "rc native agree A leak L crash
# C refused R of N (oracle ...)" and "oracle wrong W known found K stale rows
# S"; exit 1 when a failure counts or a row is stale, 0 otherwise (a refusal
# is never agreement).
# Run from the repository root.
set -e
out=${1:?usage: nb2agree.sh OUT}
root=$(pwd)
mkdir -p "$out"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
go build -o "$out/agreejudge" ./scripts/agreejudge
# The corpus's own programs: compiler/nb2/testdata/agree-programs.txt, one
# NAME=PATH per line (# starts a comment); a missing file or a repeated
# name fails the run.
list="$root/compiler/nb2/testdata/agree-programs.txt"
set --
seen=" "
while read -r spec; do
	case "$spec" in '' | '#'*) continue ;; esac
	name=${spec%%=*}
	path=${spec#*=}
	if [ ! -f "$root/$path" ]; then
		echo "nb2agree: $list: no file $path" >&2
		exit 2
	fi
	case "$seen" in *" $name "*)
		echo "nb2agree: $list: the name $name repeats" >&2
		exit 2
		;;
	esac
	seen="$seen$name "
	set -- "$@" -pkg "$name=$path"
done <"$list"
"$out/nb2" corpus -o "$out/corpus" -std "$root/std" "$@"
"$root/bin/ergo" build -o "$out/goroute.bin" "$out/corpus/goroute"
# observation RESULT STATUS STDOUT STDERR: a run as the corpus writes it.
observation() {
	first=$(head -n 1 "$4")
	stdout=$(cat "$3")
	if [ "$1" = main ]; then
		echo "exit $2 $first|$stdout"
	elif [ "$2" = 2 ] && grep -q '^panic: ' "$4"; then
		echo "defect"
	else
		echo "value $stdout"
	fi
}
# tier TIER KIND DETAIL: one line of OUT/outcomes.txt for $name.
outcomes="$out/outcomes.txt"
tier() {
	{
		printf '%s %s %s ' "$name" "$1" "$2"
		printf '%s' "$3" | awk 'NR > 1 { printf "%s", "\\n" } { printf "%s", $0 }'
		echo
	} >>"$outcomes"
}
: >"$outcomes"
while read -r name _ _ result; do
	[ -n "$name" ] || continue
	set +e
	"$out/goroute.bin" "$name" >"$out/stdout" 2>"$out/stderr"
	status=$?
	set -e
	goobs=$(observation "$result" "$status" "$out/stdout" "$out/stderr")
	tier go oracle "$goobs"
	nb=$(cat "$out/corpus/$name.nb2")
	case "$nb" in
	refused*) tier interp refused "$nb" ;;
	"$goobs") tier interp agree "" ;;
	*) tier interp disagree "$nb" ;;
	esac
	if [ -f "$out/corpus/$name.native" ]; then
		set +e
		(ulimit -v 1048576; exec "$out/corpus/$name.native") >"$out/stdout" 2>"$out/stderr"
		status=$?
		set -e
		nobs=$(observation "$result" "$status" "$out/stdout" "$out/stderr")
		if [ "$nobs" = "$goobs" ]; then
			tier native agree ""
		else
			tier native disagree "$nobs"
		fi
	else
		tier native refused ""
	fi
	if [ -f "$out/corpus/$name.native.rc" ]; then
		set +e
		(ulimit -v 1048576; exec "$out/corpus/$name.native.rc") >"$out/stdout" 2>"$out/stderr"
		status=$?
		set -e
		rcobs=$(observation "$result" "$status" "$out/stdout" "$out/stderr")
		if grep -q 'rc: live blocks at exit' "$out/stderr"; then
			tier rcnative leak "$(head -n 1 "$out/stderr")"
		elif [ "$rcobs" = "$goobs" ]; then
			tier rcnative agree ""
		elif [ "$status" -gt 128 ]; then
			tier rcnative crash "exit $status"
		else
			tier rcnative disagree "$rcobs"
		fi
	else
		tier rcnative refused ""
	fi
done <"$out/corpus/manifest.txt"
exec "$out/agreejudge" -outcomes "$outcomes" -wrong "$root/compiler/nb2/testdata/oracle-wrong.txt" -known "$root/compiler/nb2/testdata/known-found.txt" -oracle "oracle $(go env GOVERSION) GOEXPERIMENT=$(go env GOEXPERIMENT)"
