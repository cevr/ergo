set -u
R=$PWD
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 2
(cd compiler && ../bin/ergo fmt ./nb2/interp) | grep -v "already formatted"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
(cd compiler && ../bin/ergo lint ./nb2/interp && ../bin/ergo lint ./nb2/laws && ../bin/ergo fmt --check ./nb2/interp ./nb2/laws && ../bin/ergo test --fresh -j 2 ./nb2/interp ./nb2/laws) > /tmp/a1 2>&1
echo "ACCEPT1 exit $?"; grep -a -E "^(FAIL|DISAGREE)|^ok [0-9]|PASS|tests failed|refused:" /tmp/a1 | grep -v "^ok law\|^ok test" | cut -c1-400 | tail -n 15
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/interp) > /tmp/a2 2>&1; echo "ACCEPT2 exit $?"; tail -n 2 /tmp/a2 | cut -c1-300
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/laws) > /tmp/a3 2>&1; echo "ACCEPT3 exit $?"; tail -n 2 /tmp/a3 | cut -c1-300
bin/ergo-self verify hygiene --root . > /tmp/a4 2>&1; echo "ACCEPT4 exit $?"; tail -n 3 /tmp/a4 | cut -c1-300
go run ./scripts/residue > /tmp/a5 2>&1; echo "ACCEPT5 exit $?"; tail -n 3 /tmp/a5 | cut -c1-300
(cd compiler && git checkout -- ergo.cases 2>/dev/null; true)
