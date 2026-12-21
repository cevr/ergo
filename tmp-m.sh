o=$(mktemp -d)
cp compiler/check/rows/rows.ergo "$o/rows.head"
(cd compiler && ../bin/ergo build -o "$o/self-head" ./cmd/ergo) || exit 9
git show 092ebf75952c44d4350651265ba70b2c33ba0b0a:compiler/check/rows/rows.ergo > compiler/check/rows/rows.ergo
(cd compiler && ../bin/ergo build -o "$o/self-base" ./cmd/ergo); b=$?
cp "$o/rows.head" compiler/check/rows/rows.ergo
[ $b -eq 0 ] || exit 8
for v in base head; do echo "== $v"; "$o/self-$v" check --want conformance/check/accept/lower/work/maps.ergo 2>&1 | tail -n 3 | cut -c1-300; done
git status --short
