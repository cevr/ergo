cd examples/nioprobe || exit 3
O=$(mktemp -d /tmp/nio.XXXXXX)
cc -O1 -o $O/trace trace.c || exit 4
for p in lines errs many fault sleep exit task; do
  ../../bin/ergo-self build -o $O/$p ./cmd/$p > $O/b1 2>&1 || cat $O/b1
  ../../bin/ergo build -o $O/$p.go ./cmd/$p > $O/b2 2>&1 || cat $O/b2
  for b in $p $p.go; do
    ( sleep 2; head -c 60 $O/$b.out | tr '\n' '|' > $O/$b.at2; echo hi ) | ( $O/trace $O/$b.tr $O/$b 2> $O/$b.err; echo $? > $O/$b.st ) | cat > $O/$b.out
    echo "== $b exit=$(cat $O/$b.st) at-2s=[$(cat $O/$b.at2)] lines=$(wc -l < $O/$b.out) out=[$(head -c 60 $O/$b.out | tr '\n' '|')] err=[$(head -c 160 $O/$b.err | tr '\n' '|')] writes-to-1=$(grep -c 'write(1,' $O/$b.tr)"
    grep -vE 'uring' $O/$b.tr | uniq -c | head -7
  done
done
rm -r $O
