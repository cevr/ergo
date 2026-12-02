#!/bin/sh
# nb2agree.sh OUT: the oracle for nb2's interpreter. Builds compiler/nb2/cmd/nb2
# and the Go route's corpus binary with the tree's bin/ergo, runs every program
# of the corpus on the Go route and compares its observation, whole values, with
# the interpreter's (OUT/corpus/NAME.nb2). Prints one line per program that does
# not agree, then "agree A refused R disagree D of N (oracle GOVERSION
# GOEXPERIMENT=X)", naming the Go the oracle ran on; exit 1 when any
# disagrees, 0 otherwise (a refusal is never agreement).
# Run from the repository root.
set -e
out=${1:?usage: nb2agree.sh OUT}
root=$(pwd)
mkdir -p "$out"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
"$out/nb2" corpus -o "$out/corpus" -std "$root/std" -pkg hello=examples/native-hello/hello/hello.ergo
"$root/bin/ergo" build -o "$out/goroute.bin" "$out/corpus/goroute"
agree=0; refused=0; disagree=0; n=0
while read -r name kind seed result; do
	[ -n "$name" ] || continue
	n=$((n+1))
	set +e
	"$out/goroute.bin" "$name" >"$out/stdout" 2>"$out/stderr"
	status=$?
	set -e
	first=$(head -n 1 "$out/stderr")
	stdout=$(cat "$out/stdout")
	if [ "$result" = main ]; then
		goobs="exit $status $first|$stdout"
	elif [ "$status" = 2 ] && grep -q '^panic: ' "$out/stderr"; then
		goobs="defect"
	else
		goobs="value $stdout"
	fi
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
done <"$out/corpus/manifest.txt"
echo "agree $agree refused $refused disagree $disagree of $n (oracle $(go env GOVERSION) GOEXPERIMENT=$(go env GOEXPERIMENT))"
[ "$disagree" = 0 ]
