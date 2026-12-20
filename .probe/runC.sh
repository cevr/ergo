set -u
root=$(pwd)
echo "== DONE"; sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/CHECK-SELF-HOSTED-REFUSES-A-NON-ESCAPING-PARAMETER-PASSED-TO-AN-OWN-PARAMETER/done.cmd; echo "DONEEXIT $?"
git rev-parse HEAD 2>&1 | head -1
B=$(mktemp -d /tmp/base.XXXXXX)
git archive 73ea366049 | tar -x -C "$B" || { echo "no git archive"; exit 7; }
(cd "$B" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || { echo "base build failed"; exit 8; }
mods=$(cd "$root" && find std compiler modules examples -name ergo.mod -not -path '*/testdata/*' | xargs -n1 dirname | sort)
for side in base head; do
  if [ $side = base ]; then T=$B; else T=$root; fi
  : > /tmp/real-$side.txt
  for m in $mods; do
    [ -d "$T/$m" ] || continue
    (cd "$T/$m" && "$T/bin/ergo-self" check ./... 2>&1) | grep -oE '[^ ]+:[0-9]+:[0-9]+: error S[0-9]+: .{0,80}' | sed "s#^#$m/#" >> /tmp/real-$side.txt
  done
  echo "== $side by code"; grep -oE 'error S[0-9]+' /tmp/real-$side.txt | sort | uniq -c
done
echo "== new S108 lines at head"; grep 'S108' /tmp/real-head.txt | sed 's/:[0-9]*:[0-9]*:/:/' | sort > /tmp/h; grep 'S108' /tmp/real-base.txt | sed 's/:[0-9]*:[0-9]*:/:/' | sort > /tmp/b; comm -13 /tmp/b /tmp/h | head -20
echo "== gone"; comm -23 /tmp/b /tmp/h | head -5
echo "== compiler check ./... head"; (cd compiler && ../bin/ergo check ./... 2>&1 | tail -n 3); echo "CCHECK $?"
echo "== mutants test base"; (cd "$B/compiler" && ../bin/ergo test --fresh ./mutants 2>&1 | grep -v 'runs: --fresh' | grep -E 'FAIL|failed|^ok' | grep -v '^ok' | tail -n 12)
echo "== mutants test head"; (cd compiler && ../bin/ergo test --fresh ./mutants 2>&1 | grep -v 'runs: --fresh' | grep -E 'FAIL|failed|^ok' | grep -v '^ok' | tail -n 12)
