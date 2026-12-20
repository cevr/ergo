set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
R=$PWD
for p in ./aws/memory ./domain; do
  (cd $R/modules && ERGO_STD=$R/std timeout 1200 $R/bin/ergo-self test --fresh -j 1 $p > /tmp/pm 2>&1; echo "PKG $p EXIT $?")
  echo "PKG $p ok $(grep -c '^ok ' /tmp/pm) fail $(grep -c -E '^(FAIL|fail)' /tmp/pm) refusedlines $(grep -c -i 'refused' /tmp/pm) leftnode $(grep -c 'left a node' /tmp/pm)"
  grep -v '^ok ' /tmp/pm | head -25 | cut -c1-400
done
sh ctfl-trees.sh
