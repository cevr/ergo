R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
cd $R
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o /tmp/nb2 ./nb2/cmd/nb2) || exit 3
cd zzprobe
for m in mapmain deepmain; do
  echo "== $m go"; $R/bin/ergo build -o /tmp/$m.go.bin ./$m 2>&1 | grep -v "^/tmp" | grep "message\|error" | head -5; /tmp/$m.go.bin 2>&1 | cut -c1-200
  echo "== $m self"; $R/bin/ergo-self build -o /tmp/$m.self.bin ./$m 2>&1 | tail -n 3 | cut -c1-500; /tmp/$m.self.bin 2>&1 | cut -c1-200 | head -20
  echo "== $m nb2"; /tmp/nb2 build -o /tmp/$m.nb2.bin -std $R/std $m/main.ergo 2>&1 | tail -n 3 | cut -c1-500; /tmp/$m.nb2.bin 2>&1 | cut -c1-200 | head -20
done
