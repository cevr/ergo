cd "$(git rev-parse --show-toplevel)"
echo "=== done"
sh .done.cmd > /tmp/done.log 2>&1; e=$?; tail -6 /tmp/done.log; echo "DONE EXIT $e"
H=$(pwd)
B=$(mktemp -d /tmp/base.XXXXXX)
git archive d7f6e7c7f3 | tar -x -C "$B"
cd "$B" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || echo BASEBUILD FAIL
echo "=== base judge"
(cd compiler && ../bin/ergo-self verify mutants --fresh -k "fromcheck-instance-key-row-uses-layout|fromcheck-builtin-encode-instance-layout-shared" ./nb2/fromcheck) > /tmp/bj.log 2>&1; e=$?; tail -12 /tmp/bj.log; echo "BASEJUDGE EXIT $e"
echo "=== cost"
for t in "$B" "$H"; do
  cd "$t/compiler" && ../bin/ergo build -o ../bin/nb2s1 ./cmd/ergo-nb2 > /tmp/c1.log 2>&1 || { tail -5 /tmp/c1.log; continue; }
  ERGO_STD="$t/std" ../bin/nb2s1 self ./cmd/ergo-nb2 > /tmp/self.log 2>&1; echo "$t self exit $?"; cat /tmp/self.log | cut -c1-300 | head -14
done
