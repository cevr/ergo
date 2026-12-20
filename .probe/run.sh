[ -x bin/ergo-self ] || (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 4
for d in .probe/*/; do
  n=$(basename "$d")
  s=$(bin/ergo check "$d" 2>&1 | grep -oE '"code":"S[0-9]+","file":"[^"]*","message":"[^"]{0,60}|"offset":[0-9]+' | tr '\n' ' ' | cut -c1-400)
  b=$(bin/ergo-self check "$d" 2>&1 | grep -E 'S[0-9]+' | head -3 | cut -c1-160)
  echo "== $n"
  echo "stage0: $s"
  echo "self:   $b"
done
