export CI=1
if [ ! -x /tmp/self-base ]; then
cp compiler/check/diag/flow.ergo /tmp/flow.head && cp zzprobe/flow.base compiler/check/diag/flow.ergo
(cd compiler && ../bin/ergo build -o /tmp/self-base ./cmd/ergo); s=$?; cp /tmp/flow.head compiler/check/diag/flow.ergo; [ $s -eq 0 ] || exit 1
fi
(cd compiler && ../bin/ergo build -o /tmp/self-head ./cmd/ergo) || exit 1
rm -f bin/ergo-self; cp /tmp/self-head bin/ergo-self
top=$(pwd)
for m in $(ls compiler/ergo.mod modules/*/ergo.mod examples/*/ergo.mod 2>/dev/null) std/x; do d=$(dirname $m); [ -d $d ] || continue
for t in base head; do (cd $d && /tmp/self-$t check ./... > /tmp/tree-$t.txt 2>&1); echo "$?" > /tmp/exit-$t; grep "error S" /tmp/tree-$t.txt | sort > /tmp/err-$t.txt; done
echo "$d base exit $(cat /tmp/exit-base) $(wc -l < /tmp/err-base.txt) errors; head exit $(cat /tmp/exit-head) $(wc -l < /tmp/err-head.txt) errors; $(tail -1 /tmp/tree-head.txt | cut -c1-90)"
diff /tmp/err-base.txt /tmp/err-head.txt | grep '^[<>]' | cut -c1-600
done
e=$(sh scripts/land/check-want-entries.sh) && ./bin/ergo-self check --want conformance/check/reject modules/web/testdata/diagnostics/web-failure-without-status examples/lease-sync/testdata/diagnostics/source-not-wire $e 2>&1 | tail -15; 
for t in base head; do for e in $(grep -v '^#' scripts/land/check-want-not-yet.txt | cut -f1); do /tmp/self-$t check --want $e; done > /tmp/ny-$t 2>&1; done; echo not-yet diff; diff /tmp/ny-base /tmp/ny-head | cut -c1-500
