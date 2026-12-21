(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
R=$PWD
one() {
	d=$1; p=$2
	for b in ergo ergo-self; do
		f=$(mktemp)
		(cd "$R/$d" && ERGO_STD="$R/std" CI=1 timeout 2400 "$R/bin/$b" test --fresh -j 2 $p > "$f" 2>&1 < /dev/null)
		e=$?
		echo "COUNT $b $d $p exit $e ok $(grep -a -c '^ok ' "$f") FAIL $(grep -a -c '^FAIL ' "$f") REFUSED $(grep -a -c '^REFUSED ' "$f")"
		grep -a -E '^(FAIL|REFUSED) ' "$f" | grep -v '^FAIL ([0-9]* of' | cut -c1-260 | sed "s|^|  $b: |"
		rm -f "$f"
	done
}
one std ./rpc
one std ./task
one std ./json
one std ./codec
one examples/pipeline ./pipeline/pipelinerpc
one examples/limiter ./...
one examples/jobs-web ./...
one modules/atlas ./api/apimcp
one modules/work ./work/workapi
