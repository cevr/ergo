#!/bin/sh
# agreefold.sh CASE: compiler/nb2/nb2agree.sh's split and fold on a
# three-program list (no generated programs) in a scratch folder; the
# killers of testdata/mutants.json's nb2agree rows. Exit 0 when the case
# holds. NB2AGREE_NB2 names an nb2 already built (else it is built once);
# NB2AGREE_ERGO the ergo that builds (default bin/ergo; the ledger's {bin:ergo}).
#   split      1 and 3 jobs print the same bytes; each tier judges every program once
#   missing    a result file removed: the fold fails naming the program
#   truncated  a result without its count line: the fold fails
#   listed     a listed program gone from the manifest: the fold fails
#   once       a program in two shards: the fold fails
#   died       a shard killed by a signal: the run fails naming the shard
#   jobs       NB2AGREE_JOBS=0 is refused
set -e
case=${1:?usage: agreefold.sh split|missing|truncated|listed|once|died|jobs}
root=$(cd "$(dirname "$0")/../../../../.." && pwd)
cd "$root"
t=$(mktemp -d "${TMPDIR:-/tmp}/agreefold.XXXXXX")
trap 'rm -rf "$t"' EXIT
printf '%s\n' arith=compiler/nb2/emit/testdata/arith.ergo backslash=compiler/nb2/testdata/backslash.ergo \
	eprint=compiler/nb2/testdata/eprint.ergo >"$t/list.txt"
export NB2AGREE_LIST="$t/list.txt" NB2AGREE_ONLY_LIST=1
if [ -z "${NB2AGREE_NB2:-}" ]; then
	(cd compiler && "${NB2AGREE_ERGO:-$root/bin/ergo}" build -o "$t/nb2" ./nb2/cmd/nb2) >/dev/null
	export NB2AGREE_NB2="$t/nb2"
fi
fail() {
	printf 'FAIL %s: %s\n' "$case" "$*"
	exit 1
}
# run JOBS OUT: the agreement run; its stdout in OUT.txt, its stderr in OUT.err.
run() {
	set +e
	NB2AGREE_JOBS=$1 sh compiler/nb2/nb2agree.sh "$t/$2" >"$t/$2.txt" 2>"$t/$2.err"
	rc=$?
	set -e
}
# refold WANT: fold $t/o again; exit 2 and a stderr line holding WANT.
refold() {
	set +e
	sh compiler/nb2/nb2agree.sh -fold "$t/o" >"$t/fold.txt" 2>"$t/fold.err"
	rc=$?
	set -e
	[ "$rc" = 2 ] || fail "fold exit $rc, want 2"
	grep -q "$1" "$t/fold.err" || fail "stderr lacks '$1': $(cat "$t/fold.err")"
	! grep -q ' of ' "$t/fold.txt" || fail "a count line after a failed fold"
}
case $case in
jobs)
	run 0 o
	[ "$rc" = 2 ] || fail "exit $rc, want 2"
	grep -q 'NB2AGREE_JOBS=0: not a count from 1' "$t/o.err" || fail "stderr: $(cat "$t/o.err")"
	;;
died)
	printf '#!/bin/sh\n"%s" "$@"\ncase " $* " in *" -shard 1/"*) kill -9 $$ ;; esac\n' "$NB2AGREE_NB2" >"$t/dying"
	chmod +x "$t/dying"
	NB2AGREE_NB2="$t/dying" run 2 o
	[ "$rc" = 2 ] || fail "exit $rc, want 2"
	grep -q 'shard 1 of 8 died (exit 137)' "$t/o.err" || fail "stderr: $(cat "$t/o.err")"
	! grep -q ' of 3' "$t/o.txt" || fail "a count line after a dead shard"
	;;
split)
	run 1 one
	[ "$rc" = 0 ] || fail "1 job: exit $rc: $(cat "$t/one.err")"
	run 3 many
	[ "$rc" = 0 ] || fail "3 jobs: exit $rc: $(cat "$t/many.err")"
	cmp -s "$t/one.txt" "$t/many.txt" || fail "1 and 3 jobs differ: $(cat "$t/one.txt") / $(cat "$t/many.txt")"
	# Every listed program is judged once on each tier: no row names these three, so
	# a tier's counts add up to the list's length, and the line says "of" it.
	n=$(grep -c . "$t/list.txt")
	! grep -qE '^(arith|backslash|eprint) ' compiler/nb2/testdata/oracle-wrong.txt compiler/nb2/testdata/known-found.txt ||
		fail "a row names a program of the list; its tiers would not be counted"
	awk -v n="$n" '/^(agree|native agree|rc native agree) / { k++; s = 0
		for (i = 1; $i != "of"; i++) if ($i ~ /^[0-9]+$/) s += $i
		if (s != n || $(i + 1) != n) bad = bad $0 "\n" }
		END { if (k != 3 || bad != "") { printf "%s", bad; exit 1 } }' "$t/many.txt" ||
		fail "a tier does not judge each of the $n programs once: $(cat "$t/many.txt")"
	;;
missing | truncated | listed | once)
	run 2 o
	[ "$rc" = 0 ] || fail "exit $rc: $(cat "$t/o.err")"
	case $case in
	missing)
		rm "$t/o/res/backslash"
		refold 'no result for backslash'
		;;
	truncated)
		sed '$d' "$t/o/res/backslash" >"$t/cut"
		mv "$t/cut" "$t/o/res/backslash"
		refold 'the result for backslash is truncated'
		;;
	listed)
		grep -v '^backslash ' "$t/o/corpus/manifest.txt" >"$t/cut"
		mv "$t/cut" "$t/o/corpus/manifest.txt"
		refold 'listed programs are not'
		;;
	once)
		head -n 1 "$t/o/corpus/manifest-0.txt" >>"$t/o/corpus/manifest-1.txt"
		refold 'do not split the manifest once'
		;;
	esac
	;;
*) fail "no such case" ;;
esac
printf 'ok %s\n' "$case"
