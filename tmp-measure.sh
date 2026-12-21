set -u
o=$(mktemp -d)
cp compiler/check/rows/rows.ergo "$o/rows.head"
(cd compiler && ../bin/ergo build -o "$o/self-head" ./cmd/ergo) || exit 9
git show 092ebf75952c44d4350651265ba70b2c33ba0b0a:compiler/check/rows/rows.ergo > compiler/check/rows/rows.ergo
(cd compiler && ../bin/ergo build -o "$o/self-base" ./cmd/ergo); b=$?
cp "$o/rows.head" compiler/check/rows/rows.ergo
[ $b -eq 0 ] || exit 8
for v in base head; do
  : > "$o/$v.txt"
  for d in . std compiler modules/*/; do
    (cd "$d" && CI=1 "$o/self-$v" check ./... 2>&1 | grep -E ": (error|warning) S[0-9]+" | sed "s|^|$d: |" >> "$o/$v.txt")
  done
done
for v in base head; do echo "== $v counts"; grep -o " S[0-9][0-9]*:" "$o/$v.txt" | sort | uniq -c; done
echo "== diff"; sort "$o/base.txt" > "$o/b"; sort "$o/head.txt" > "$o/h"; diff "$o/b" "$o/h" | head -40 | cut -c1-300; echo "MEASURE done"
