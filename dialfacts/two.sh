R=$PWD
bin/ergo fmt compiler/nb2/fromcheck/control.ergo std/http/sendnative.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
export ERGO_STD=$R/std CI=1
cd dialfacts
echo "== go"; $R/bin/ergo build -o /tmp/f-go ./cmd/facts 2>&1 | tail -20; /tmp/f-go
timeout 300 $R/bin/ergo test ./facts ./forms 2>&1 | grep -a -v 'runs: ' | grep -a -v ' for v' | cut -c1-300
echo "== image"; $R/bin/ergo-self build -o /tmp/f-img ./cmd/facts 2>&1 | tail -20; timeout 60 /tmp/f-img; echo "image exit $?"
echo "== emitted"; for p in facts forms; do timeout 400 $R/bin/ergo-self test --emitted --fresh ./$p 2>&1 | grep -a -v ' for v' | cut -c1-400; done
true
