R=$(cd .. && pwd)
cd "$R/compiler" && ../bin/ergo fmt ./syntax/respell.ergo ./syntax/access.ergo ./check/expr/mapprovider.ergo >/dev/null; ../bin/ergo test --fresh -k RespelledParse ./syntax 2>&1 | tail -4
cd "$R/compiler" && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2 || exit 9
cd "$R/mpvscratch"
echo "== go"; ERGO_STD="$R/std" CI=1 "$R/bin/ergo" test --fresh ./s 2>&1 | grep -v "^ergo test" | cut -c1-260
echo "== self"; ERGO_STD="$R/std" CI=1 "$R/bin/ergo-self" test --fresh -j 1 ./s 2>&1 | cut -c1-260 | head -40
echo "== nb2"; ERGO_STD="$R/std" CI=1 "$R/bin/ergo-nb2" test ./s 2>&1 | cut -c1-260 | head -30
