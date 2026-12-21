R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
(cd compiler && ../bin/ergo fmt ./nb2/fromcheck/fromcheck.ergo); echo "FMT $?"
git diff --stat
n=0
while IFS= read -r line; do
	n=$((n+1))
	cmd=$(printf '%s' "$line" | sed 's/^systemd-run .* nice -n 19 //')
	(cd "$R" && sh -c "$cmd") > /tmp/opencode/acc$n.log 2>&1 < /dev/null
	echo "ACCEPT $n exit $?"; tail -n 4 /tmp/opencode/acc$n.log | cut -c1-300
done < .nb2die-accept.lines
cd "$R/compiler"
../bin/ergo lint ./nb2/fromcheck > /tmp/opencode/x1 2>&1; echo "LINT fromcheck exit $?"; tail -n 3 /tmp/opencode/x1
../bin/ergo fmt --check ./nb2/fromcheck > /tmp/opencode/x2 2>&1; echo "FMTCHECK fromcheck exit $?"; tail -n 3 /tmp/opencode/x2
../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck > /tmp/opencode/x3 2>&1; echo "CHECKAPPLY fromcheck exit $?"; tail -n 3 /tmp/opencode/x3
../bin/ergo check ./... > /tmp/opencode/x4 2>&1; echo "CHECK compiler ./... exit $?"; tail -n 3 /tmp/opencode/x4
../bin/ergo test --fresh -j 2 ./nb2/fromcheck > /tmp/opencode/x5 2>&1; echo "TEST fromcheck exit $?"; grep -a -E "^(FAIL|REFUSED)" /tmp/opencode/x5 | head; tail -n 3 /tmp/opencode/x5
cd "$R"
go run ./scripts/mutants -fresh -workers 2 -run '^fromcheck-wire-parameter-keeps-its-type$' compiler/nb2/fromcheck > /tmp/opencode/x6 2>&1; echo "MUTANT exit $?"; tail -n 6 /tmp/opencode/x6 | cut -c1-300
