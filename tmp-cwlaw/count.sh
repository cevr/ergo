set -u
R=$(pwd)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
echo "== GO forms"; bin/ergo check ./tmp-cwlaw/forms 2>&1 | grep -o '"message":"[^"]*","span":{"offset":[0-9]*' 
echo "== SELF forms"; bin/ergo-self check ./tmp-cwlaw/forms 2>&1 | grep error
cp bin/ergo-self /tmp/self-head
cp compiler/check/rows/rows.ergo /tmp/rows-head.ergo
git show 731b4cb84ac72eefc810875ee8e1cffbc9fced58:compiler/check/rows/rows.ergo > compiler/check/rows/rows.ergo || exit 6
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 7
cp bin/ergo-self /tmp/self-base
cp /tmp/rows-head.ergo compiler/check/rows/rows.ergo
cp /tmp/self-head bin/ergo-self
for v in base head; do
  : > /tmp/diag-$v
  for m in std compiler modules/* examples/*; do
    [ -f "$m/ergo.mod" ] || continue
    (cd "$m" && /tmp/self-$v check ./... 2>&1) | grep -E ': error S[0-9]+' | sed "s|^|$m/|" >> /tmp/diag-$v
  done
  echo "== $v by code"; grep -o 'error S[0-9]*' /tmp/diag-$v | sort | uniq -c
done
echo "== only at head"; sort /tmp/diag-head > /tmp/h; sort /tmp/diag-base > /tmp/b; comm -13 /tmp/b /tmp/h | head -40
echo "== only at base"; comm -23 /tmp/b /tmp/h | head -40
git status --short | head
