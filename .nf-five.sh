B=a8e9247cc18e5da1bea26437ce03a3c63257ee8f
cnt() { for m in std compiler examples modules; do (cd $m && ../bin/ergo-self check ./... > /tmp/c.log 2>&1; echo "$m exit $? errors $(grep -c ': error ' /tmp/c.log) :: $(tail -n 1 /tmp/c.log | cut -c1-160)"); done; }
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
echo "=== HEAD"; cnt
for f in refine.ergo pattern.ergo; do git show $B:compiler/check/facts/$f > compiler/check/facts/$f; done
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
echo "=== BASE"; cnt
git checkout -q -- compiler/check/facts
