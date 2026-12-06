#!/bin/sh
# nb2srcgen.sh OUT [SEEDS]: runs compiler/nb2/fuzz's source-level
# templates (SEEDS per template, default 50) through nb2 corpus and judges
# Go == interp (+ToSSA+CheckRC) == native. A program whose source has a
# "// want: TEXT" line is judged against "value TEXT", its template's
# reference, instead (rangeorder: an order Go leaves unspecified); its Go
# observation differing from it is counted as "oracle wrong", not a failure.
# Run from the repository root behind /home/exedev/.cache/baton/wf10/heavy.sh.
set -e
out=${1:?usage: nb2srcgen.sh OUT [SEEDS]}
seeds=${2:-50}
root=$(pwd)
mkdir -p "$out"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
"$out/nb2" corpus -o "$out/corpus" -std "$root/std" -srcgen "$seeds" -only-srcgen
"$root/bin/ergo" build -o "$out/goroute.bin" "$out/corpus/goroute"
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
agree=0; refused=0; disagree=0; n=0
nagree=0; nrefused=0; ndisagree=0; owrong=0
while read -r name kind seed result; do
	[ -n "$name" ] || continue
	n=$((n+1))
	set +e
	"$out/goroute.bin" "$name" >"$out/stdout" 2>"$out/stderr"
	status=$?
	set -e
	goobs=$(observation "$result" "$status" "$out/stdout" "$out/stderr")
	want=$(sed -n 's|^// want: ||p' "$out/corpus/$name.ergo" | head -n 1)
	if [ -n "$want" ]; then
		if [ "$goobs" != "value $want" ]; then
			owrong=$((owrong+1))
		fi
		goobs="value $want"
	fi
	nb=$(cat "$out/corpus/$name.nb2")
	case "$nb" in
	refused*) refused=$((refused+1)); echo "REFUSED $name ($kind seed=$seed): $nb" ;;
	*)
		if [ "$nb" = "$goobs" ]; then
			agree=$((agree+1))
		else
			disagree=$((disagree+1))
			echo "DISAGREE $name ($kind seed=$seed): nb2 [$nb] go [$goobs]"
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
			echo "NATIVE DISAGREE $name ($kind seed=$seed): native [$nobs] go [$goobs]"
		fi
	else
		nrefused=$((nrefused+1))
		why=$(cat "$out/corpus/$name.native.why" 2>/dev/null || true)
		echo "NATIVE REFUSED $name ($kind seed=$seed): $why"
	fi
done <"$out/corpus/manifest.txt"
oracle="oracle $(go env GOVERSION) GOEXPERIMENT=$(go env GOEXPERIMENT)"
echo "srcgen agree $agree refused $refused disagree $disagree of $n ($oracle)"
echo "srcgen native agree $nagree refused $nrefused disagree $ndisagree of $n ($oracle)"
echo "srcgen oracle wrong $owrong (a template's reference, not the Go route, judged them)"
[ "$disagree" = 0 ] && [ "$ndisagree" = 0 ]
