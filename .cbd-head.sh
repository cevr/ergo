set -u
R=$(pwd)
sh .cbd-done.sh; echo "DONE-RC $?"
git diff HEAD -- compiler internal cmd conformance > /tmp/cbd.patch
for side in head base; do
  rm -rf /tmp/t-$side; cp -r --reflink=auto "$R" /tmp/t-$side
  cd /tmp/t-$side
  git checkout -q -- std 2>/dev/null
  if [ $side = base ]; then patch -R -p1 -s < /tmp/cbd.patch; rm -f conformance/check/reject/builtin-directive-on-a-user-package-named-maps.ergo; fi
  CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || echo "BUILD-FAIL $side"
  (cd std && ../bin/ergo check ./... > /tmp/$side-go.txt 2>&1; echo "$side go check ./... rc $?"; ../bin/ergo-self check ./... > /tmp/$side-self.txt 2>&1; echo "$side self check ./... rc $?")
  git checkout -q -- std 2>/dev/null
  (cd std && ../bin/ergo test --fresh -j 2 ./maps ./embed ./codec > /tmp/$side-test.txt 2>&1; echo "$side go test maps embed codec rc $?"; tail -4 /tmp/$side-test.txt)
  git checkout -q -- std 2>/dev/null
  (cd std && ../bin/ergo-self check ./cmp 2>&1 | head -3; echo "$side self check cmp rc")
  (cd examples/cron && ../../bin/ergo build -o /tmp/$side-cron . > /tmp/$side-build.txt 2>&1; echo "$side build examples/cron rc $?"; tail -3 /tmp/$side-build.txt)
  cd "$R"
done
for k in go self; do
  echo "== diff base->head check ./... ($k)"
  tr ',' '\n' < /tmp/base-$k.txt | sed 's/"revision":"[^"]*"//;s/sha256:[0-9a-f]*//g' | sort > /tmp/b.$k
  tr ',' '\n' < /tmp/head-$k.txt | sed 's/"revision":"[^"]*"//;s/sha256:[0-9a-f]*//g' | sort > /tmp/h.$k
  diff /tmp/b.$k /tmp/h.$k | head -60
done
