set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
R=$PWD
: > /tmp/pkgsum
for p in ./aws/memory ./domain; do
  (cd $R/modules && ERGO_STD=$R/std timeout 1200 $R/bin/ergo-self test --fresh -j 1 $p > /tmp/pm 2>&1; echo "PKG $p EXIT $?" >> /tmp/pkgsum)
  echo "PKG $p ok $(grep -c '^ok ' /tmp/pm) fail $(grep -c -E '^(FAIL|fail)' /tmp/pm) refusedlines $(grep -c -i 'refused' /tmp/pm) leftnode $(grep -c 'left a node' /tmp/pm)" >> /tmp/pkgsum
  grep -E '^(ergo test:|REFUSED|FAIL|nb2 refused)' /tmp/pm | sed -E 's/[0-9]+/N/g' | cut -c1-110 | sort | uniq -c | sort -rn | head -12 | sed "s/^/  $p /" >> /tmp/pkgsum
done
sh ctfl-trees.sh
