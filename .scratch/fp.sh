R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
rm -rf /tmp/fpc && cp -r examples/fetchpool /tmp/fpc
cat >> /tmp/fpc/cmd/fetchpool/main.ergo <<'EOF'

test ShowLines {
	let log = sync.NewRef[[]string]([]string{})
	let out = try execute([]int{0, 1, 3}, 2, 2, log)
	assert out.Len() == 2
	let lines = log.Get()
	assert strings.Join(lines, "|") == "x"
}

test ShowLinesZero {
	let log = sync.NewRef[[]string]([]string{})
	let out = try execute([]int{0, -1}, 1, 0, log)
	assert out.Len() == 1
	let lines = log.Get()
	assert strings.Join(lines, "|") == "x"
}
EOF
sed -i 's/^import tasks$/import strings\nimport tasks/' /tmp/fpc/cmd/fetchpool/main.ergo
cd /tmp/fpc
echo "=== go"; ERGO_STD="$R/std" CI=1 $R/bin/ergo test --fresh -j 1 --run 'ShowLines' ./cmd/fetchpool 2>&1 | grep -v "runs: --fresh" | tail -n 12
echo "=== self"; ERGO_STD="$R/std" CI=1 $R/bin/ergo-self test --fresh -j 1 --run 'ShowLines' ./cmd/fetchpool 2>&1 | grep -v "runs: --fresh" | tail -n 12
