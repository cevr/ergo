#!/bin/sh
# nb2agree.sh OUT: the oracle for nb2's interpreter. Builds compiler/nb2/cmd/nb2
# and the Go route's corpus binary with the tree's bin/ergo (or NB2AGREE_ERGO), runs every program
# of the corpus on the Go route and compares its observation, whole values, with
# the interpreter's (OUT/corpus/NAME.nb2), the native executable's
# (OUT/corpus/NAME.native, compiler/nb2/emit's) and the counted native
# executable's (OUT/corpus/NAME.native.rc, its leak check), each run under a
# 1 GiB memory bound. Each program's run loop writes one line per (program,
# tier) to OUT/res/NAME, "NAME TIER KIND DETAIL" (tier go, interp, native or
# rcnative; kind oracle, agree, refused, disagree, leak or crash; detail the
# observation, the leak line or "exit N", newlines written as \n), and
# "nb2 judge" judges them against compiler/nb2/testdata/oracle-wrong.txt
# and known-found.txt. A row of those lists is "NAME TIERS KIND TEXT -- REASON"
# and excuses only a failure of KIND on one of the comma-separated TIERS whose
# detail contains TEXT; any other failure of a listed program counts, and a
# row naming a tier that does not fail is stale. A row is stale only when its
# program is in the run's scope: the default list is the corpus, so a row for
# a program the corpus no longer holds is stale, while NB2AGREE_LIST names a
# narrower list, the run's scope, whose absent programs a row need not name.
# An interpreter-bound refusal (a program the interpreter cannot run at its
# call or step bound while the Go route and the native tiers do) is pinned by
# compiler/nb2/testdata/interp-bound.txt, one program name per line: the
# judge prints "INTERP BOUND NAME: DETAIL" and counts it apart from agree and
# refused, fails an unlisted one with "FOUND NAME interp: unlisted interpreter
# bound refusal", and makes a listed line stale when its program is in scope
# and is no longer refused that way or fails on native or rcnative (a
# disagreement only oracle-wrong.txt excuses).
# A listed oracle-wrong program with a compiler/nb2/testdata/NAME.want (the
# language's standard output, status 0) is held to it on every tier that runs
# it: a tier that runs and does not print it counts, whatever the Go route
# prints. The judge prints one line
# per failure, excused row and stale row, then "agree A refused R disagree D
# of N (oracle GOVERSION GOEXPERIMENT=X)" for the interpreter, "native agree
# A refused R disagree D of N (oracle ...)", "rc native agree A leak L crash
# C refused R of N (oracle ...)" and "oracle wrong W known found K stale rows
# S"; exit 1 when a failure counts or a row is stale, 0 otherwise (a refusal
# is never agreement).
# The work runs in J jobs, NB2AGREE_JOBS (default: half the CPUs this process
# may run on, at most 8; J changes no output): nb2 corpus -manifest writes
# OUT/corpus/manifest.txt and the Go route's module, every program; the Go
# route builds once while 4J shards (nb2 corpus -shard I/4J, J at a time, each
# started when one ends: one slow program does not hold back the others of its
# shard's turn) lower, interpret and compile their programs; J jobs then run
# the shards' programs (manifest-I.txt), each program's outcome lines in
# OUT/res/NAME; the fold joins those in the manifest's order and
# "nb2 judge" judges them. A shard or the Go
# route's build that does not exit 0, shards that do not split the manifest
# exactly once, a manifest whose listed programs are not the list's, or a
# missing or truncated result fails the run with exit 2 and a line naming it.
# "nb2agree.sh -fold OUT" folds a finished OUT again. NB2AGREE_LIST names
# another list, NB2AGREE_ONLY_LIST=1 leaves the generated programs out, and
# NB2AGREE_NB2 names an nb2 already built (the fold's tests:
# compiler/nb2/cmd/nb2/testdata/agreefold.sh). "nb2agree.sh -record OUT"
# writes compiler/nb2/testdata/want/NAME.obs for every authored program
# (kind pkg in the manifest: the language's answer for an oracle-wrong
# program with a NAME.want, Go's observation otherwise) and judges tier
# record on a normal run against that file: an authored program with no
# recorded observation fails the run. Generated seeded programs are never
# recorded. NB2AGREE_NO_GO=1 runs a
# program shard with no Go route: the Go route is not built, no
# "go oracle" row is written, each non-refused tier writes an "obs" row
# carrying its raw observation, and the fold judges those rows with the
# Ergo agreejudge (compiler/cmd/agreejudge), which compares the tiers
# against each other instead of against a Go oracle.
# NB2AGREE_ORACLE=record skips the Go route's build and runs: each authored
# program (kind pkg) is judged against its recorded
# compiler/nb2/testdata/want/NAME.obs as a record oracle row, each generated
# program across the native tiers, and the count lines end "(oracle record)";
# an oracle-wrong row whose program has a NAME.want is left out, since the
# record holds the language's answer there. NB2AGREE_ORACLE=go (the default)
# builds and runs the Go route as before; any other value is refused.
# Run from the repository root.
set -e
# A recorded observation never depends on who runs this: a program that
# prints the mode of a file it creates (fsroot) sees the umask, so the run
# pins it to the value a lane has (lanework writes it to lane.env).
umask 022
fold_only=
record=
if [ "$1" = -fold ]; then
	fold_only=1
	shift
fi
if [ "$1" = -record ]; then
	record=1
	shift
fi
out=${1:?usage: nb2agree.sh [-fold] [-record] OUT}
root=$(pwd)
if [ -n "$record" ]; then
	mkdir -p "$root/compiler/nb2/testdata/want"
fi
case $out in /*) ;; *) out=$root/$out ;; esac
c=$out/corpus
die() {
	printf 'nb2agree: %s\n' "$*" >&2
	exit 2
}
mkdir -p "$out"
ergo=${NB2AGREE_ERGO:-$root/bin/ergo}
oracle_mode=${NB2AGREE_ORACLE:-go}
case $oracle_mode in
go | record) ;;
*) die "NB2AGREE_ORACLE=$oracle_mode: not go or record" ;;
esac
record_oracle=
[ "$oracle_mode" != record ] || record_oracle=1
if [ -n "$record" ] && [ -n "$record_oracle" ]; then
	die "-record needs the Go route (NB2AGREE_ORACLE=go)"
fi
no_go=
[ "${NB2AGREE_NO_GO:-}" != 1 ] || no_go=1
[ -z "$record_oracle" ] || no_go=1
# nb2 runs the corpus and judges the outcomes (nb2 judge); NB2AGREE_NB2
# names one already built. The build prints its output's path: to stderr,
# so OUT changes no line of stdout.
nb2=${NB2AGREE_NB2:-$out/nb2}
[ -n "${NB2AGREE_NB2:-}" ] || (cd compiler && "$ergo" build -o "$out/nb2" ./nb2/cmd/nb2) >&2
# The corpus's own programs: compiler/nb2/testdata/agree-programs.txt, one
# NAME=PATH per line (# starts a comment); a missing file or a repeated
# name fails the run.
list=${NB2AGREE_LIST:-$root/compiler/nb2/testdata/agree-programs.txt}
set --
seen=" "
: >"$out/list.txt"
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
	printf '%s\n' "$name" >>"$out/list.txt"
	set -- "$@" -pkg "$name=$path"
done <"$list"
[ "${NB2AGREE_ONLY_LIST:-}" != 1 ] || set -- "$@" -kind pkg
if [ -n "$fold_only" ]; then
	jobs=1
else
	jobs=${NB2AGREE_JOBS:-}
	if [ -z "$jobs" ]; then
		jobs=$(($(nproc) / 2))
		[ "$jobs" -ge 1 ] || jobs=1
		[ "$jobs" -le 8 ] || jobs=8
	fi
fi
case $jobs in '' | *[!0-9]* | 0*) die "NB2AGREE_JOBS=$jobs: not a count from 1" ;; esac
if [ -n "$fold_only" ]; then
	shards=$(cat "$out/shards") || die "$out/shards: no shard count"
else
	shards=$((jobs * 4))
fi
# observation RESULT STATUS STDOUT STDERR: a run as the corpus writes it.
# A run past its stack's limit agrees by its exit status and the line
# "fatal error: stack overflow" (with its standard output): the line
# before it names the oracle's own limit (Go's 1000000000 bytes) and the
# goroutine trace after it is the oracle's detail (NB2-MAIN-STACK). A run
# that dies does so by its exit status and first stderr line: a value that
# should have printed but did not is not a wrong value (the OOM of
# idx8000's plain native tier reads "exit 2 fatal error: runtime: out of
# memory|", which a row can name), and a Go panic is a defect.
observation() {
	first=$(head -n 1 "$4")
	stdout=$(cat "$3")
	if [ "$2" = 2 ] && grep -qx 'fatal error: stack overflow' "$4"; then
		printf '%s\n' "stack overflow|$stdout"
	elif [ "$1" = main ] || { [ "$2" != 0 ] && ! { [ "$2" = 2 ] && grep -q '^panic: ' "$4"; }; }; then
		printf '%s\n' "exit $2 $first|$stdout"
	elif [ "$2" = 2 ] && grep -q '^panic: ' "$4"; then
		printf '%s\n' "defect"
	else
		printf '%s\n' "value $stdout"
	fi
}
# Two lists name programs whose failure a row excuses, one line each, "NAME
# TIERS KIND TEXT -- REASON": compiler/nb2/testdata/oracle-wrong.txt (the Go
# route is wrong, not Go) and known-found.txt (a finding its owner lane is
# fixing). The judge reads them: a row excuses only a failure of
# KIND on one of the comma-separated TIERS whose detail contains TEXT; any
# other failure counts, and a row naming a tier that does not fail is stale,
# so the fixing head deletes its row. A listed oracle-wrong program with a
# compiler/nb2/testdata/NAME.want (the language's standard output, status 0)
# is held to it on every tier that runs it: a tier that runs and does not
# print it disagrees with the language's answer, whatever the Go route
# prints.
# outcome TIER KIND DETAIL: one line of the result.
outcome() {
	printf '%s %s %s ' "$name" "$1" "$2"
	printf '%s' "$3" | awk 'NR > 1 { printf "%s", "\\n" } { printf "%s", $0 }'
	echo
}
# recordobs FILE: the recorded observation FILE, with an exit observation
# whose error line is empty ("exit 0|42" as want/cabs.obs spells it) read
# as observation()'s "exit 0 |42".
recordobs() {
	sed 's/^exit \([0-9][0-9]*\)|/exit \1 |/' "$1"
}
# judgeout TIER OBS: the outcome of a tier that ran; under record oracle an
# authored program's tier agrees or disagrees with its recorded observation,
# in oracle-less mode it writes an obs row, with WANTOBS set the tier must
# print the language's answer, else it must agree with the Go route.
judgeout() {
	if [ -n "$record_oracle" ] && [ "$kind" = pkg ]; then
		if [ "$2" = "$recobs" ]; then
			outcome "$1" agree ""
		else
			outcome "$1" disagree "$2"
		fi
	elif [ -n "$no_go" ]; then
		outcome "$1" obs "$2"
	elif [ -n "$refusedobs" ] && [ "$kind" = pkg ]; then
		if [ "$2" = "$refusedobs" ]; then
			outcome "$1" agree ""
		else
			outcome "$1" disagree "$2"
		fi
	elif [ -n "$wantobs" ]; then
		if [ "$2" = "$wantobs" ]; then
			outcome "$1" disagree "$wantobs"
		else
			outcome "$1" disagree "$2"
		fi
	elif [ "$2" = "$goobs" ]; then
		outcome "$1" agree ""
	else
		outcome "$1" disagree "$2"
	fi
}
# judge NAME RESULT DIR: one program on the four tiers, DIR its scratch;
# writes its outcome lines, the Go route first, then "= " and the four lines.
judge() {
	name=$1 kind=$2 result=$3 d=$4
	wantobs=
	refusedobs=
	goobs=
	recobs=
	gorefused=
	if [ -f "$c/goroute/refused-extern-c.txt" ]; then
		gorefused=$(sed -n "s/^$name //p" "$c/goroute/refused-extern-c.txt" | head -n 1)
	fi
	if [ -z "$no_go" ]; then
		if [ -n "$gorefused" ]; then
			goobs=$gorefused
			outcome go oracle "$gorefused"
		else
			set +e
			"$out/goroute.bin" "$name" >"$d/stdout" 2>"$d/stderr"
			status=$?
			set -e
			goobs=$(observation "$result" "$status" "$d/stdout" "$d/stderr")
			outcome go oracle "$goobs"
		fi
	fi
	if [ -z "$no_go" ] && [ -n "$(sed -n "s/^$name //p" "$root/compiler/nb2/testdata/oracle-wrong.txt" | head -n 1)" ]; then
		want="$root/compiler/nb2/testdata/$name.want"
		if [ -f "$want" ]; then
			wantobs=$(observation "$result" 0 "$want" /dev/null)
			# The oracle is right again: the tier holds the row's answer,
			# which is Go's, and the row is stale.
			[ "$wantobs" != "$goobs" ] || wantobs=
		fi
	fi
	if [ -n "$gorefused" ]; then
		obsfile=$root/compiler/nb2/testdata/want/$name.obs
		[ -f "$obsfile" ] || die "no recorded observation for $name: run nb2agree.sh -record"
		refusedobs=$(recordobs "$obsfile")
		wantobs=$refusedobs
	fi
	if [ -n "$record_oracle" ]; then
		if [ "$kind" = pkg ]; then
			obsfile=$root/compiler/nb2/testdata/want/$name.obs
			[ -f "$obsfile" ] || die "no recorded observation for $name: run nb2agree.sh -record"
			recobs=$(recordobs "$obsfile")
			outcome record oracle "$recobs"
		fi
	elif [ "$kind" = pkg ] && [ -z "$no_go" ]; then
		expectobs=$goobs
		[ -z "$wantobs" ] || expectobs=$wantobs
		obsfile=$root/compiler/nb2/testdata/want/$name.obs
		if [ -n "$record" ]; then
			tmp=$(mktemp "$obsfile.XXXXXX")
			printf '%s\n' "$expectobs" >"$tmp"
			mv "$tmp" "$obsfile"
		else
			[ -f "$obsfile" ] || die "no recorded observation for $name: run nb2agree.sh -record"
			recobs=$(recordobs "$obsfile")
			if [ "$recobs" = "$expectobs" ]; then
				outcome record agree "$goobs"
			else
				outcome record disagree "$goobs"
			fi
		fi
	fi
	nb=$(cat "$c/$name.nb2")
	case "$nb" in
	refused*) outcome interp refused "$nb" ;;
	*) judgeout interp "$nb" ;;
	esac
	if [ -f "$c/$name.native" ]; then
		set +e
		(ulimit -v 1048576; exec "$c/$name.native") >"$d/stdout" 2>"$d/stderr"
		status=$?
		set -e
		judgeout native "$(observation "$result" "$status" "$d/stdout" "$d/stderr")"
	else
		outcome native refused ""
	fi
	if [ -f "$c/$name.native.rc" ]; then
		set +e
		(ulimit -v 1048576; exec "$c/$name.native.rc") >"$d/stdout" 2>"$d/stderr"
		status=$?
		set -e
		if grep -q 'rc: live blocks at exit' "$d/stderr"; then
			outcome rcnative leak "$(head -n 1 "$d/stderr")"
		elif grep -q 'static-unique' "$d/stderr"; then
			outcome rcnative crash "$(grep 'static-unique' "$d/stderr" | head -n 1)"
		elif [ "$status" -gt 128 ]; then
			outcome rcnative crash "exit $status"
		else
			judgeout rcnative "$(observation "$result" "$status" "$d/stdout" "$d/stderr")"
		fi
	else
		outcome rcnative refused ""
	fi
	if [ -n "$record_oracle" ] && [ "$kind" = pkg ]; then
		printf '= 4\n'
	elif [ -n "$no_go" ]; then
		printf '= 3\n'
	elif [ "$kind" = pkg ] && [ -z "$record" ]; then
		printf '= 5\n'
	else
		printf '= 4\n'
	fi
}
# runjob J: judge the programs of shards J, J+jobs, ..., each result
# written whole (a rename).
runjob() {
	d=$out/run/$1
	mkdir -p "$d"
	s=$1
	while [ "$s" -lt "$shards" ]; do
		while read -r name kind seed result; do
			[ -n "$name" ] || continue
			judge "$name" "$kind" "$result" "$d" >"$d/result"
			mv "$d/result" "$out/res/$name"
		done <"$c/manifest-$s.txt"
		s=$((s + jobs))
	done
}
# refused I: when shard I failed because the checker refused a program (nb2
# corpus prints "nb2: NAME: refused by the checker: FINDING"), the run ends
# with those lines, by name; otherwise it returns.
refused() {
	r=$(sed -n 's/^nb2: \([^:]*\): refused by the checker: /nb2agree: refused by the checker: \1: /p' "$out/shard-$1.err" 2>/dev/null)
	[ -z "$r" ] || {
		printf '%s\n' "$r" >&2
		exit 2
	}
}
# built: every shard and the Go route's build exited 0. A program the
# checker refuses is named first: the Go route's build fails on it too.
built() {
	i=0
	while [ "$i" -lt "$shards" ]; do
		[ "$(cat "$out/shard-$i.status" 2>/dev/null)" = 0 ] || refused "$i"
		i=$((i+1))
	done
	if [ -z "$no_go" ]; then
		[ "$(cat "$out/goroute.status" 2>/dev/null)" = 0 ] || die "the Go route's build failed (exit $(cat "$out/goroute.status" 2>/dev/null || echo none))"
	fi
	i=0
	while [ "$i" -lt "$shards" ]; do
		s=$(cat "$out/shard-$i.status" 2>/dev/null) || s=none
		[ "$s" = 0 ] || die "shard $i of $shards died (exit $s)"
		i=$((i+1))
	done
}
if [ -z "$fold_only" ]; then
	rm -rf "$out/res" "$out/run"
	rm -f "$out/shards" "$out/goroute.status" "$out"/shard-*.status "$out"/shard-*.err "$c"/manifest*.txt
	mkdir -p "$out/res" "$out/run"
	printf '%s\n' "$shards" >"$out/shards"
	ergo=${NB2AGREE_ERGO:-$root/bin/ergo}
	"$nb2" corpus -o "$c" -std "$root/std" -manifest "$@"
	if [ -z "$no_go" ]; then
		(
			set +e
			"$ergo" build -o "$out/goroute.bin" "$c/goroute" >&2
			echo $? >"$out/goroute.status"
		) &
	fi
	i=0
	while [ "$i" -lt "$shards" ]; do
		echo "$i"
		i=$((i+1))
	done | xargs -P "$jobs" -I '{}' sh -c '
		out=$1 nb2=$2 c=$3 std=$4 i=$5 k=$6
		shift 6
		date +%s.%N >"$out/shard-$i.start"
		"$nb2" corpus -o "$c" -std "$std" -shard "$i/$k" "$@" 2>"$out/shard-$i.err"
		echo $? >"$out/shard-$i.status"
		grep -v "refused by the checker: " "$out/shard-$i.err" >&2 || true' sh "$out" "$nb2" "$c" "$root/std" '{}' "$shards" "$@" || true
	wait
	built
	i=0
	while [ "$i" -lt "$jobs" ]; do
		runjob "$i" &
		i=$((i+1))
	done
	wait
	# The five slowest programs of the corpus step (information on stderr,
	# never compared): each one's seconds from the end of its shard's previous
	# program, read from the times its files were written.
	i=0
	while [ "$i" -lt "$shards" ]; do
		t=$(cat "$out/shard-$i.start")
		while read -r name rest; do
			e=$(stat -c %.3Y "$c/$name.native.rc" "$c/$name.native.rc.why" 2>/dev/null | head -n 1)
			printf '%s %s %s\n' "$name" "$t" "$e"
			t=$e
		done <"$c/manifest-$i.txt"
		i=$((i+1))
	done | awk '{ printf "%s %.1f\n", $1, $3 - $2 }' | sort -k2 -rn | head -n 5 | awk '{ s = s sep $1 " " $2 "s"; sep = ", " } END { print "nb2agree: slowest programs: " s }' >&2
else
	built
fi
# The fold: the manifest's listed programs are the list's, in its order;
# the shards' manifests hold the manifest's lines once each; every program
# has one whole result.
sed -n 's/^\([^ ]*\) pkg .*/\1/p' "$c/manifest.txt" >"$out/fold.listed"
cmp -s "$out/fold.listed" "$out/list.txt" || die "the manifest's listed programs are not $list's"
i=0
: >"$out/fold.shards"
while [ "$i" -lt "$shards" ]; do
	[ ! -f "$c/manifest-$i.txt" ] || cat "$c/manifest-$i.txt" >>"$out/fold.shards"
	i=$((i+1))
done
LC_ALL=C sort "$out/fold.shards" >"$out/fold.a"
LC_ALL=C sort "$c/manifest.txt" >"$out/fold.b"
miss=$(LC_ALL=C comm -3 "$out/fold.a" "$out/fold.b" | head -n 1)
[ -z "$miss" ] && cmp -s "$out/fold.a" "$out/fold.b" || die "the $shards shards do not split the manifest once: $miss"
# The judge reads the rows and the interpreter-bound lines of the programs
# this run lists: the default list is the corpus, so a row for a program the
# corpus no longer holds is stale; NB2AGREE_LIST names a narrower list, the
# run's scope, so rows and lines it leaves out are not stale (as nb2laws.sh's
# @scope bounds its rows).
wrong=$root/compiler/nb2/testdata/oracle-wrong.txt
known=$root/compiler/nb2/testdata/known-found.txt
bound=$root/compiler/nb2/testdata/interp-bound.txt
if [ "$list" != "$root/compiler/nb2/testdata/agree-programs.txt" ]; then
	for f in "$wrong" "$known" "$bound"; do
		awk 'NR == FNR { name[$0] = 1; next } /^#/ || NF == 0 { next } ($1 in name)' \
			"$out/list.txt" "$f" >"$out/$(basename "$f")"
	done
	wrong=$out/oracle-wrong.txt
	known=$out/known-found.txt
	bound=$out/interp-bound.txt
fi
# Under record oracle a NAME.want program's recorded observation is the
# language's answer, not Go's: its oracle-wrong row names no failure there
# (the judge would call it stale), so leave it out.
if [ -n "$record_oracle" ]; then
	recwrong=$out/oracle-wrong-record.txt
	: >"$recwrong"
	while IFS= read -r line || [ -n "$line" ]; do
		case $line in
		'#'* | '') printf '%s\n' "$line" >>"$recwrong" ;;
		*)
			row_name=${line%% *}
			if [ ! -f "$root/compiler/nb2/testdata/$row_name.want" ]; then
				printf '%s\n' "$line" >>"$recwrong"
			fi
			;;
		esac
	done <"$wrong"
	wrong=$recwrong
fi
: >"$out/outcomes.txt"
while read -r name kind seed result; do
	[ -n "$name" ] || continue
	r=$out/res/$name
	[ -f "$r" ] || die "no result for $name"
	tail -n 1 "$r" | grep -Eq '^= [0-9]+$' || die "the result for $name is truncated"
	sed '$d' "$r" >>"$out/outcomes.txt"
done <"$c/manifest.txt"
if [ -n "$no_go" ]; then
	oracle_text="no oracle"
	[ -z "$record_oracle" ] || oracle_text="oracle record"
	exec "$nb2" judge -outcomes "$out/outcomes.txt" -wrong "$wrong" -known "$known" -interp-bound "$bound" -oracle "$oracle_text"
fi
# Oracle-less rows written by an earlier NB2AGREE_NO_GO=1 run: nb2 judge
# compares the tiers pairwise without a Go oracle.
if grep -q ' obs ' "$out/outcomes.txt"; then
	exec "$nb2" judge -outcomes "$out/outcomes.txt" -wrong "$wrong" -known "$known" -interp-bound "$bound" -oracle "no oracle"
fi
exec "$nb2" judge -outcomes "$out/outcomes.txt" -wrong "$wrong" -known "$known" -interp-bound "$bound" -oracle "oracle $(go env GOVERSION) GOEXPERIMENT=$(go env GOEXPERIMENT)"
