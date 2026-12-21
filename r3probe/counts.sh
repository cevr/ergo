set +e
R=$(pwd)
B=/tmp/r3base; mkdir -p $B; git archive e4c402503c4c76983d286feae4a7579b7cc5b87f | tar -x -C $B || echo "NO BASE ARCHIVE"
(cd $B && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/bb.log 2>&1 || { echo BASE BUILD FAILED; tail -3 /tmp/bb.log; }
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/hb.log 2>&1 || echo HEAD BUILD FAILED
run() { side=$1; root=$2; dir=$3; pkg=$4; tag=$(echo "$dir$pkg" | tr '/.' '__')
  (cd $root/$dir && ERGO_STD=$root/std CI=1 timeout 2400 $root/bin/ergo-self test --fresh -j 2 $pkg) > /tmp/c-$side-$tag 2>&1 < /dev/null
  echo "$side $dir $pkg ok=$(grep -a -c '^ok ' /tmp/c-$side-$tag) FAIL=$(grep -a -c '^FAIL ' /tmp/c-$side-$tag) REFUSED=$(grep -a -c '^REFUSED ' /tmp/c-$side-$tag)"
}
for t in "examples/model-paths/probe ./..." "examples/fetchpool ./..." "std ./fs" "std ./fstest" "std ./exec" "std ./net" "std ./sql"; do
  set -- $t
  run base $B $1 $2; run head $R $1 $2
  tag=$(echo "$1$2" | tr '/.' '__')
  grep -a '^ok ' /tmp/c-base-$tag | sed 's/ (.*//' | sort -u > /tmp/okb; grep -a '^ok ' /tmp/c-head-$tag | sed 's/ (.*//' | sort -u > /tmp/okh
  comm -23 /tmp/okb /tmp/okh | sed 's/^/LOST /' | head
  comm -13 /tmp/okb /tmp/okh | sed 's/^/GAINED /' | head
done
bin/ergo-self verify hygiene --root . > /tmp/hyg.log 2>&1; echo "HYGIENE EXIT $?"; tail -n 3 /tmp/hyg.log
exit 0
