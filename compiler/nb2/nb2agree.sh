#!/bin/sh
# nb2agree.sh OUT: the oracle for nb2's interpreter. Builds compiler/nb2/cmd/nb2
# and the Go route's corpus binary with the tree's bin/ergo, runs every program
# of the corpus on the Go route and compares its observation, whole values, with
# the interpreter's (OUT/corpus/NAME.nb2) and with the native executable's
# (OUT/corpus/NAME.native, compiler/nb2/emit's, run under a 1 GiB memory
# bound). Prints one line per program that does not agree, then "agree A
# refused R disagree D of N (oracle GOVERSION GOEXPERIMENT=X)" for the
# interpreter and "native agree A refused R disagree D of N (oracle ...)",
# naming the Go the oracle ran on; exit 1 when either disagrees, 0 otherwise (a refusal is
# never agreement).
# Run from the repository root.
set -e
out=${1:?usage: nb2agree.sh OUT}
root=$(pwd)
mkdir -p "$out"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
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
		echo "defect"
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
agree=0; refused=0; disagree=0; n=0
nagree=0; nrefused=0; ndisagree=0
rcagree=0; rcleak=0; rccrash=0; rcdisagree=0; rcrefused=0
owrong=0; kfound=0; stale=0; wantbad=0
while read -r name kind seed result; do
	[ -n "$name" ] || continue
	n=$((n+1))
	ow=$(listed oracle-wrong.txt "$name")
	kf=$(listed known-found.txt "$name")
	da=$disagree; dn=$ndisagree; drl=$rcleak; drc=$rccrash; drd=$rcdisagree
	ag=$((agree+nagree+rcagree))
	nobs=; rcobs=
	set +e
	"$out/goroute.bin" "$name" >"$out/stdout" 2>"$out/stderr"
	status=$?
	set -e
	goobs=$(observation "$result" "$status" "$out/stdout" "$out/stderr")
	nb=$(cat "$out/corpus/$name.nb2")
	case "$nb" in
	refused*) refused=$((refused+1)); echo "REFUSED $name: $nb" ;;
	*)
		if [ "$nb" = "$goobs" ]; then
			agree=$((agree+1))
		else
			disagree=$((disagree+1))
			echo "DISAGREE $name: nb2 [$nb] go [$goobs]"
		fi ;;
	esac
	if [ -f "$out/corpus/$name.native" ]; then
		set +e
		(ulimit -v 1048576; exec "$out/corpus/$name.native") >"$out/stdout" 2>"$out/stderr"
		status=$?
		set -e
		nobs=$(observation "$result" "$status" "$out/stdout" "$out/stderr")
		if [ "$nobs" = "$goobs" ]; then
			nagree=$((nagree+1))
		else
			ndisagree=$((ndisagree+1))
			echo "NATIVE DISAGREE $name: native [$nobs] go [$goobs]"
		fi
	else
		nrefused=$((nrefused+1))
	fi
	if [ -f "$out/corpus/$name.native.rc" ]; then
		set +e
		(ulimit -v 1048576; exec "$out/corpus/$name.native.rc") >"$out/stdout" 2>"$out/stderr"
		status=$?
		set -e
		if grep -q 'rc: live blocks at exit' "$out/stderr"; then
			rcleak=$((rcleak+1))
			echo "RC NATIVE LEAK $name: $(head -n 1 "$out/stderr")"
		else
			rcobs=$(observation "$result" "$status" "$out/stdout" "$out/stderr")
			if [ "$rcobs" = "$goobs" ]; then
				rcagree=$((rcagree+1))
			elif [ "$status" -gt 128 ]; then
				rccrash=$((rccrash+1))
				echo "RC NATIVE CRASH $name: exit $status"
			else
				rcdisagree=$((rcdisagree+1))
				echo "RC NATIVE DISAGREE $name: rc [$rcobs] go [$goobs]"
			fi
		fi
	else
		rcrefused=$((rcrefused+1))
	fi
	want="$root/compiler/nb2/testdata/$name.want"
	if [ -n "$ow" ] && [ -f "$want" ]; then
		wobs=$(observation "$result" 0 "$want" /dev/null)
		for tier in "nb2:$nb" "native:$nobs" "rc:$rcobs"; do
			obs=${tier#*:}
			case "$obs" in '' | refused*) continue ;; esac
			if [ "$obs" != "$wobs" ]; then
				wantbad=$((wantbad+1)); echo "WANT DISAGREE $name: ${tier%%:*} [$obs] want [$wobs]"
			fi
		done
	fi
	if [ -n "$ow$kf" ]; then
		if [ -n "$ow" ] && [ "$rcleak" = "$drl" ] && [ "$rccrash" = "$drc" ] && { [ "$disagree" != "$da" ] || [ "$ndisagree" != "$dn" ] || [ "$rcdisagree" != "$drd" ]; }; then
			disagree=$da; ndisagree=$dn; rcdisagree=$drd
			owrong=$((owrong+1)); echo "ORACLE WRONG $name: $ow"
		elif [ -n "$kf" ] && { [ "$disagree" != "$da" ] || [ "$ndisagree" != "$dn" ] || [ "$rcleak" != "$drl" ] || [ "$rccrash" != "$drc" ] || [ "$rcdisagree" != "$drd" ]; }; then
			disagree=$da; ndisagree=$dn; rcleak=$drl; rccrash=$drc; rcdisagree=$drd
			kfound=$((kfound+1)); echo "KNOWN FOUND $name ($kf)"
		elif [ "$disagree" = "$da" ] && [ "$ndisagree" = "$dn" ] && [ "$rcleak" = "$drl" ] && [ "$rccrash" = "$drc" ] && [ "$rcdisagree" = "$drd" ] && [ "$((agree+nagree+rcagree))" != "$ag" ]; then
			stale=$((stale+1)); echo "STALE ROW $name: listed but agrees; delete its row"
		fi
	fi
done <"$out/corpus/manifest.txt"
oracle="oracle $(go env GOVERSION) GOEXPERIMENT=$(go env GOEXPERIMENT)"
echo "agree $agree refused $refused disagree $disagree of $n ($oracle)"
echo "native agree $nagree refused $nrefused disagree $ndisagree of $n ($oracle)"
if [ "$rcdisagree" = 0 ]; then
	echo "rc native agree $rcagree leak $rcleak crash $rccrash refused $rcrefused of $n ($oracle)"
else
	echo "rc native agree $rcagree leak $rcleak crash $rccrash disagree $rcdisagree refused $rcrefused of $n ($oracle)"
fi
echo "oracle wrong $owrong known found $kfound stale rows $stale want disagree $wantbad"
[ "$wantbad" = 0 ] && [ "$disagree" = 0 ] && [ "$ndisagree" = 0 ] && [ "$rcleak" = 0 ] && [ "$rccrash" = 0 ] && [ "$rcdisagree" = 0 ] && [ "$stale" = 0 ]
