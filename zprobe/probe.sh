R=$(git rev-parse --show-toplevel); P=$(mktemp -d /tmp/probe.XXXXXX); mkdir -p "$P/p"
cp "$R/zprobe/probe.ergo" "$P/p/probe_test.ergo"; echo "module probe" > "$P/ergo.mod"
(cd "$R/compiler" && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd "$P"; export ERGO_STD="$R/std" CI=1
echo "== go route"; timeout 900 "$R/bin/ergo" test ./p < /dev/null 2>&1 | cut -c1-300 | grep -v ": runs: "
echo "== emitted"; timeout 1500 "$R/bin/ergo-self" test --emitted --fresh ./p < /dev/null 2>&1 | cut -c1-300 | grep -v ": runs: "
