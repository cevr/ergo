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
"$out/nb2" corpus -o "$out/corpus" -std "$root/std" -pkg hello=examples/native-hello/hello/hello.ergo -pkg retconst=compiler/nb2/emit/testdata/const.ergo -pkg arith=compiler/nb2/emit/testdata/arith.ergo -pkg divzero=compiler/nb2/emit/testdata/divzero.ergo -pkg minint=compiler/nb2/emit/testdata/minint.ergo -pkg shifts=compiler/nb2/emit/testdata/shifts.ergo -pkg negshift=compiler/nb2/emit/testdata/negshift.ergo -pkg floats=compiler/nb2/emit/testdata/floats.ergo -pkg strret=compiler/nb2/emit/testdata/strret.ergo -pkg strslice=compiler/nb2/emit/testdata/strslice.ergo -pkg fnarrow=compiler/nb2/emit/testdata/fnarrow.ergo -pkg fuint64=compiler/nb2/emit/testdata/fuint64.ergo -pkg fnan=compiler/nb2/emit/testdata/fnan.ergo -pkg bigframe=compiler/nb2/emit/testdata/bigframe.ergo -pkg strides=compiler/nb2/emit/testdata/strides.ergo -pkg padeq=compiler/nb2/emit/testdata/padeq.ergo -pkg unionwidths=compiler/nb2/emit/testdata/unionwidths.ergo -pkg bytes256=compiler/nb2/emit/testdata/bytes256.ergo -pkg aliasing=compiler/nb2/emit/testdata/aliasing.ergo -pkg maporder=compiler/nb2/emit/testdata/maporder.ergo -pkg globalsinit=compiler/nb2/emit/testdata/globalsinit.ergo -pkg manyargs=compiler/nb2/emit/testdata/manyargs.ergo -pkg recursion=compiler/nb2/emit/testdata/recursion.ergo -pkg failures=compiler/nb2/emit/testdata/failures.ergo -pkg closures=compiler/nb2/emit/testdata/closures.ergo -pkg mutargs=compiler/nb2/emit/testdata/mutargs.ergo -pkg litkeys=compiler/nb2/emit/testdata/litkeys.ergo -pkg fneg=compiler/nb2/emit/testdata/fneg.ergo -pkg fsignbit=compiler/nb2/emit/testdata/fsignbit.ergo -pkg mutcall=compiler/nb2/testdata/mutcall.ergo -pkg arrays=compiler/nb2/testdata/arrays.ergo -pkg arraysoob=compiler/nb2/testdata/arraysoob.ergo -pkg unioneq=compiler/nb2/testdata/unioneq.ergo -pkg mapemptyfind=compiler/nb2/emit/testdata/mapemptyfind.ergo -pkg mapemptydel=compiler/nb2/emit/testdata/mapemptydel.ergo -pkg mapemptyrange=compiler/nb2/emit/testdata/mapemptyrange.ergo -pkg sliceooblen=compiler/nb2/emit/testdata/sliceooblen.ergo -pkg sliceemptyidx=compiler/nb2/emit/testdata/sliceemptyidx.ergo -pkg strooblen=compiler/nb2/emit/testdata/strooblen.ergo -pkg stremptyidx=compiler/nb2/emit/testdata/stremptyidx.ergo -pkg sliceeq=compiler/nb2/emit/testdata/sliceeq.ergo -pkg runetext=compiler/nb2/emit/testdata/runetext.ergo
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
# Two lists name programs whose disagreement is known, one line each, "NAME
# reason": compiler/nb2/testdata/oracle-wrong.txt (the Go route is wrong,
# not Go) and known-found.txt (a finding its owner lane is fixing). A listed
# program that disagrees prints ORACLE WRONG or KNOWN FOUND and counts apart;
# one that disagrees nowhere but agrees somewhere fails the run, so the
# fixing head deletes its row.
listed() {
	sed -n "s/^$2 //p" "$root/compiler/nb2/testdata/$1" | head -n 1
}
agree=0; refused=0; disagree=0; n=0
nagree=0; nrefused=0; ndisagree=0
owrong=0; kfound=0; stale=0
while read -r name kind seed result; do
	[ -n "$name" ] || continue
	n=$((n+1))
	ow=$(listed oracle-wrong.txt "$name")
	kf=$(listed known-found.txt "$name")
	da=$disagree; dn=$ndisagree; ag=$((agree+nagree))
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
	if [ -n "$ow$kf" ]; then
		if [ "$disagree" != "$da" ] || [ "$ndisagree" != "$dn" ]; then
			disagree=$da; ndisagree=$dn
			if [ -n "$ow" ]; then
				owrong=$((owrong+1)); echo "ORACLE WRONG $name: $ow"
			else
				kfound=$((kfound+1)); echo "KNOWN FOUND $name ($kf)"
			fi
		elif [ "$((agree+nagree))" != "$ag" ]; then
			stale=$((stale+1)); echo "STALE ROW $name: listed but agrees; delete its row"
		fi
	fi
done <"$out/corpus/manifest.txt"
oracle="oracle $(go env GOVERSION) GOEXPERIMENT=$(go env GOEXPERIMENT)"
echo "agree $agree refused $refused disagree $disagree of $n ($oracle)"
echo "native agree $nagree refused $nrefused disagree $ndisagree of $n ($oracle)"
echo "oracle wrong $owrong known found $kfound stale rows $stale"
[ "$disagree" = 0 ] && [ "$ndisagree" = 0 ] && [ "$stale" = 0 ]
