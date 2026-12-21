R=$PWD
sh ./.donecmd.sh; echo "DONE_EXIT $?"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 9
cnt() { printf "%s ok %s FAIL %s REFUSED %s\n" "$1" "$(grep -a -c '^ok ' "$2")" "$(grep -a -c '^FAIL ' "$2")" "$(grep -a -c '^REFUSED ' "$2")"; }
cd "$R/modules/atlas"
ERGO_STD="$R/std" CI=1 timeout 3000 "$R/bin/ergo-self" test --fresh -j 2 ./... > /tmp/atlas-self 2>&1 < /dev/null; echo "ATLAS_SELF_EXIT $?"
ERGO_STD="$R/std" CI=1 timeout 3000 "$R/bin/ergo" test --fresh -j 2 ./... > /tmp/atlas-go 2>&1 < /dev/null; echo "ATLAS_GO_EXIT $?"
cnt atlas-self /tmp/atlas-self; cnt atlas-go /tmp/atlas-go
echo SELF-FAIL-LINES; grep -a -E '^(FAIL|REFUSED) ' /tmp/atlas-self | cut -c1-220
echo GO-FAIL-LINES; grep -a -E '^(FAIL|REFUSED) ' /tmp/atlas-go | cut -c1-220
cd "$R/std"
ERGO_STD="$R/std" CI=1 timeout 3000 "$R/bin/ergo-self" test --fresh -j 2 ./fs > /tmp/fs-self 2>&1 < /dev/null; echo "FS_SELF_EXIT $?"
ERGO_STD="$R/std" CI=1 timeout 3000 "$R/bin/ergo" test --fresh -j 2 ./fs > /tmp/fs-go 2>&1 < /dev/null; echo "FS_GO_EXIT $?"
cnt fs-self /tmp/fs-self; cnt fs-go /tmp/fs-go; grep -a -E '^(FAIL|REFUSED) ' /tmp/fs-self /tmp/fs-go | cut -c1-220
cd "$R/compiler"
../bin/ergo lint ./nb2/interp && ../bin/ergo lint ./nb2/laws && ../bin/ergo fmt --check ./nb2/interp ./nb2/laws >/dev/null && ../bin/ergo test --fresh -j 2 ./nb2/interp ./nb2/laws 2>&1 | grep -a -E '^(FAIL|PASS|ok  |error)' | tail -n 6; echo "ACCEPT1 $?"
../bin/ergo-self verify mutants --check-apply ./nb2/interp 2>&1 | tail -n 1; echo "ACCEPT2 $?"
../bin/ergo-self verify mutants --check-apply ./nb2/laws 2>&1 | tail -n 1; echo "ACCEPT3 $?"
cd "$R"; bin/ergo-self verify hygiene --root . 2>&1 | tail -n 2; echo "ACCEPT4 $?"
go run ./scripts/residue 2>&1 | tail -n 2; echo "ACCEPT5 $?"
cd "$R/compiler"; ../bin/ergo lint ./nativert && ../bin/ergo test --fresh -j 2 ./nativert 2>&1 | grep -a -E '^(FAIL|PASS|error)' | tail -n 4; echo "NATIVERT $?"
