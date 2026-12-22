# facts on three routes
R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
export ERGO_STD=$R/std CI=1
cd dialfacts
echo "== go run"; $R/bin/ergo build -o /tmp/f-go ./cmd/facts 2>&1 | tail -20; /tmp/f-go
echo "== image"; $R/bin/ergo-self build --emitted -o /tmp/f-img ./cmd/facts 2>&1 | tail -20; ls -la /tmp/f-img*; timeout 60 /tmp/f-img
echo "== go test"; $R/bin/ergo test ./facts 2>&1 | grep -a -v '^ *$' | cut -c1-300 | head -90
echo "== emitted test"; timeout 1200 $R/bin/ergo-self test --emitted --fresh ./facts 2>&1 | cut -c1-300 | head -90
true
