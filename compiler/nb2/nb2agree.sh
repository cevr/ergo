#!/bin/sh
# nb2agree.sh OUT: the oracle for nb2's interpreter. Builds compiler/nb2/cmd/nb2
# and the Go route's corpus binary with the tree's bin/ergo (or NB2AGREE_ERGO), runs every program
# of the corpus on the Go route and compares its observation, whole values, with
# the interpreter's (OUT/corpus/NAME.nb2) and with the native executable's
# (OUT/corpus/NAME.native, compiler/nb2/emit's, run under a 1 GiB memory
# bound). Prints one line per program that does not agree, then "agree A
# refused R disagree D of N (oracle GOVERSION GOEXPERIMENT=X)" for the
# interpreter and "native agree A refused R disagree D of N (oracle ...)",
# naming the Go the oracle ran on; exit 1 when either disagrees, 0 otherwise (a refusal is
# never agreement).
# The work runs in J jobs, NB2AGREE_JOBS (default: half the CPUs this process
# may run on, at most 8; J changes no output): nb2 corpus -manifest writes
# OUT/corpus/manifest.txt and the Go route's module, every program; the Go
# route builds once while 4J shards (nb2 corpus -shard I/4J, J at a time, each
# started when one ends: one slow program does not hold back the others of its
# shard's turn) lower, interpret and compile their programs; J jobs then run
# the shards' programs (manifest-I.txt), each program's lines and counts in
# OUT/res/NAME; the fold reads those in the manifest's order and prints what
# one serial loop prints. A shard or the Go
# route's build that does not exit 0, shards that do not split the manifest
# exactly once, a manifest whose listed programs are not the list's, or a
# missing or truncated result fails the run with exit 2 and a line naming it.
# "nb2agree.sh -fold OUT" folds a finished OUT again. NB2AGREE_LIST names
# another list, NB2AGREE_ONLY_LIST=1 leaves the generated programs out, and
# NB2AGREE_NB2 names an nb2 already built (the fold's tests:
# compiler/nb2/cmd/nb2/testdata/agreefold.sh).
# Run from the repository root.
set -e
fold_only=
if [ "$1" = -fold ]; then
	fold_only=1
	shift
fi
out=${1:?usage: nb2agree.sh [-fold] OUT}
root=$(pwd)
case $out in /*) ;; *) out=$root/$out ;; esac
c=$out/corpus
die() {
	printf 'nb2agree: %s\n' "$*" >&2
	exit 2
}
mkdir -p "$out"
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
# goroutine trace after it is the oracle's detail (NB2-MAIN-STACK).
observation() {
	first=$(head -n 1 "$4")
	stdout=$(cat "$3")
	if [ "$2" = 2 ] && grep -qx 'fatal error: stack overflow' "$4"; then
		printf '%s\n' "stack overflow|$stdout"
	elif [ "$1" = main ]; then
		printf '%s\n' "exit $2 $first|$stdout"
	elif [ "$2" = 2 ] && grep -q '^panic: ' "$4"; then
		printf '%s\n' "defect"
	else
		printf '%s\n' "value $stdout"
	fi
}
# Two lists name programs whose disagreement is known, one line each, "NAME
# reason": compiler/nb2/testdata/oracle-wrong.txt (the Go route is wrong,
# not Go) and known-found.txt (a finding its owner lane is fixing). A listed
# program that disagrees prints ORACLE WRONG or KNOWN FOUND and counts apart;
# one that disagrees nowhere but agrees somewhere fails the run, so the
# fixing head deletes its row. A listed oracle-wrong program with a
# compiler/nb2/testdata/NAME.want (the language's standard output, status 0)
# is held to it on every tier that runs it: a tier that differs prints
# WANT DISAGREE and fails the run.
listed() {
	sed -n "s/^$2 //p" "$root/compiler/nb2/testdata/$1" | head -n 1
}
# judge NAME RESULT DIR: one program on the three routes, DIR its scratch;
# prints its lines, then "= " and its fifteen counts (the fold's order).
judge() {
	name=$1 result=$2 d=$3
	agree=0; refused=0; disagree=0
	nagree=0; nrefused=0; ndisagree=0
	rcagree=0; rcleak=0; rccrash=0; rcdisagree=0; rcrefused=0
	owrong=0; kfound=0; stale=0; wantbad=0
	nobs=; rcobs=
	ow=$(listed oracle-wrong.txt "$name")
	kf=$(listed known-found.txt "$name")
	set +e
	"$out/goroute.bin" "$name" >"$d/stdout" 2>"$d/stderr"
	status=$?
	set -e
	goobs=$(observation "$result" "$status" "$d/stdout" "$d/stderr")
	nb=$(cat "$c/$name.nb2")
	case "$nb" in
	refused*) refused=1; printf '%s\n' "REFUSED $name: $nb" ;;
	*)
		if [ "$nb" = "$goobs" ]; then
			agree=1
		else
			disagree=1
			printf '%s\n' "DISAGREE $name: nb2 [$nb] go [$goobs]"
		fi ;;
	esac
	if [ -f "$c/$name.native" ]; then
		set +e
		(ulimit -v 1048576; exec "$c/$name.native") >"$d/stdout" 2>"$d/stderr"
		status=$?
		set -e
		nobs=$(observation "$result" "$status" "$d/stdout" "$d/stderr")
		if [ "$nobs" = "$goobs" ]; then
			nagree=1
		else
			ndisagree=1
			printf '%s\n' "NATIVE DISAGREE $name: native [$nobs] go [$goobs]"
		fi
	else
		nrefused=1
	fi
	if [ -f "$c/$name.native.rc" ]; then
		set +e
		(ulimit -v 1048576; exec "$c/$name.native.rc") >"$d/stdout" 2>"$d/stderr"
		status=$?
		set -e
		if grep -q 'rc: live blocks at exit' "$d/stderr"; then
			rcleak=1
			printf '%s\n' "RC NATIVE LEAK $name: $(head -n 1 "$d/stderr")"
		else
			rcobs=$(observation "$result" "$status" "$d/stdout" "$d/stderr")
			if [ "$rcobs" = "$goobs" ]; then
				rcagree=1
			elif [ "$status" -gt 128 ]; then
				rccrash=1
				printf '%s\n' "RC NATIVE CRASH $name: exit $status"
			else
				rcdisagree=1
				printf '%s\n' "RC NATIVE DISAGREE $name: rc [$rcobs] go [$goobs]"
			fi
		fi
	else
		rcrefused=1
	fi
	want="$root/compiler/nb2/testdata/$name.want"
	if [ -n "$ow" ] && [ -f "$want" ]; then
		wobs=$(observation "$result" 0 "$want" /dev/null)
		for tier in "nb2:$nb" "native:$nobs" "rc:$rcobs"; do
			obs=${tier#*:}
			case "$obs" in '' | refused*) continue ;; esac
			if [ "$obs" != "$wobs" ]; then
				wantbad=$((wantbad+1)); printf '%s\n' "WANT DISAGREE $name: ${tier%%:*} [$obs] want [$wobs]"
			fi
		done
	fi
	if [ -n "$ow$kf" ]; then
		if [ -n "$ow" ] && [ "$rcleak$rccrash" = 00 ] && [ "$disagree$ndisagree$rcdisagree" != 000 ]; then
			disagree=0; ndisagree=0; rcdisagree=0
			owrong=1; printf '%s\n' "ORACLE WRONG $name: $ow"
		elif [ -n "$kf" ] && [ "$disagree$ndisagree$rcleak$rccrash$rcdisagree" != 00000 ]; then
			disagree=0; ndisagree=0; rcleak=0; rccrash=0; rcdisagree=0
			kfound=1; printf '%s\n' "KNOWN FOUND $name ($kf)"
		elif [ "$disagree$ndisagree$rcleak$rccrash$rcdisagree" = 00000 ] && [ "$agree$nagree$rcagree" != 000 ]; then
			stale=1; printf '%s\n' "STALE ROW $name: listed but agrees; delete its row"
		fi
	fi
	printf '= %s %s %s %s %s %s %s %s %s %s %s %s %s %s %s\n' $agree $refused $disagree $nagree $nrefused $ndisagree \
		$rcagree $rcleak $rccrash $rcdisagree $rcrefused $owrong $kfound $stale $wantbad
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
			judge "$name" "$result" "$d" >"$d/result"
			mv "$d/result" "$out/res/$name"
		done <"$c/manifest-$s.txt"
		s=$((s + jobs))
	done
}
# built: every shard and the Go route's build exited 0.
built() {
	[ "$(cat "$out/goroute.status" 2>/dev/null)" = 0 ] || die "the Go route's build failed (exit $(cat "$out/goroute.status" 2>/dev/null || echo none))"
	i=0
	while [ "$i" -lt "$shards" ]; do
		s=$(cat "$out/shard-$i.status" 2>/dev/null) || s=none
		[ "$s" = 0 ] || die "shard $i of $shards died (exit $s)"
		i=$((i+1))
	done
}
if [ -z "$fold_only" ]; then
	rm -rf "$out/res" "$out/run"
	rm -f "$out/shards" "$out/goroute.status" "$out"/shard-*.status "$c"/manifest*.txt
	mkdir -p "$out/res" "$out/run"
	printf '%s\n' "$shards" >"$out/shards"
	nb2=${NB2AGREE_NB2:-$out/nb2}
	ergo=${NB2AGREE_ERGO:-$root/bin/ergo}
	# The builds print their output's path: to stderr, so OUT changes no line of stdout.
	[ -n "${NB2AGREE_NB2:-}" ] || (cd compiler && "$ergo" build -o "$out/nb2" ./nb2/cmd/nb2) >&2
	"$nb2" corpus -o "$c" -std "$root/std" -manifest "$@"
	(
		set +e
		"$ergo" build -o "$out/goroute.bin" "$c/goroute" >&2
		echo $? >"$out/goroute.status"
	) &
	i=0
	while [ "$i" -lt "$shards" ]; do
		echo "$i"
		i=$((i+1))
	done | xargs -P "$jobs" -I '{}' sh -c '
		out=$1 nb2=$2 c=$3 std=$4 i=$5 k=$6
		shift 6
		date +%s.%N >"$out/shard-$i.start"
		"$nb2" corpus -o "$c" -std "$std" -shard "$i/$k" "$@"
		echo $? >"$out/shard-$i.status"' sh "$out" "$nb2" "$c" "$root/std" '{}' "$shards" "$@" || true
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
agree=0; refused=0; disagree=0; n=0
nagree=0; nrefused=0; ndisagree=0
rcagree=0; rcleak=0; rccrash=0; rcdisagree=0; rcrefused=0
owrong=0; kfound=0; stale=0; wantbad=0
add() {
	agree=$((agree+$2)); refused=$((refused+$3)); disagree=$((disagree+$4))
	nagree=$((nagree+$5)); nrefused=$((nrefused+$6)); ndisagree=$((ndisagree+$7))
	rcagree=$((rcagree+$8)); rcleak=$((rcleak+$9)); rccrash=$((rccrash+${10})); rcdisagree=$((rcdisagree+${11})); rcrefused=$((rcrefused+${12}))
	owrong=$((owrong+${13})); kfound=$((kfound+${14})); stale=$((stale+${15})); wantbad=$((wantbad+${16}))
}
while read -r name kind seed result; do
	[ -n "$name" ] || continue
	n=$((n+1))
	r=$out/res/$name
	[ -f "$r" ] || die "no result for $name"
	counts=$(tail -n 1 "$r")
	printf '%s\n' "$counts" | grep -Eq '^= [0-9]+( [0-9]+){14}$' || die "the result for $name is truncated"
	sed '$d' "$r"
	# shellcheck disable=SC2086
	add $counts
done <"$c/manifest.txt"
oracle="oracle $(go env GOVERSION) GOEXPERIMENT=$(go env GOEXPERIMENT)"
printf '%s\n' "agree $agree refused $refused disagree $disagree of $n ($oracle)"
printf '%s\n' "native agree $nagree refused $nrefused disagree $ndisagree of $n ($oracle)"
if [ "$rcdisagree" = 0 ]; then
	printf '%s\n' "rc native agree $rcagree leak $rcleak crash $rccrash refused $rcrefused of $n ($oracle)"
else
	printf '%s\n' "rc native agree $rcagree leak $rcleak crash $rccrash disagree $rcdisagree refused $rcrefused of $n ($oracle)"
fi
printf '%s\n' "oracle wrong $owrong known found $kfound stale rows $stale want disagree $wantbad"
[ "$wantbad" = 0 ] && [ "$disagree" = 0 ] && [ "$ndisagree" = 0 ] && [ "$rcleak" = 0 ] && [ "$rccrash" = 0 ] && [ "$rcdisagree" = 0 ] && [ "$stale" = 0 ]
