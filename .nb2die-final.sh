R=$PWD
sh .nb2die-kbh.sh 2>&1 | tail -n 4 | cut -c1-400
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd compiler
../bin/ergo fmt --check ./nb2/fromcheck > /tmp/opencode/y1 2>&1; echo "FMTCHECK exit $?"
../bin/ergo lint ./nb2/fromcheck > /tmp/opencode/y2 2>&1; echo "LINT exit $?"; tail -n 1 /tmp/opencode/y2
../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck 2>&1 | tail -n 1; echo "CHECKAPPLY"
../bin/ergo test --fresh -j 2 --law WireArgumentsKeepTheirOwnKeys ./nb2/fromcheck 2>&1 | grep -a -E "^(ok|FAIL)" | head -3
cd "$R"
bin/ergo-self verify hygiene --root . > /tmp/opencode/y3 2>&1; echo "HYGIENE exit $?"; tail -n 1 /tmp/opencode/y3
go run ./scripts/residue > /tmp/opencode/y4 2>&1; echo "RESIDUE exit $?"; tail -n 1 /tmp/opencode/y4
echo "== DONE"; sh .nb2die-done.sh; echo "DONE-EXIT $?"
