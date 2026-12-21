CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 2
F=compiler/nb2/fromcheck/barelaws.ergo
cp $F /tmp/barelaws.orig
for r in fromcheck-barelaws-law-call-drops-the-harness-token fromcheck-barelaws-harness-holds-every-capability; do
  python3 - "$r" <<'PY'
import json,sys
rows=json.load(open("compiler/nb2/fromcheck/testdata/mutants.json"))["mutants"]
r=[x for x in rows if x["name"]==sys.argv[1]][0]
s=open(r["file"]).read()
assert s.count(r["from"])==1, "applies %d" % s.count(r["from"])
open(r["file"],"w").write(s.replace(r["from"],r["to"]))
print("applied",r["name"])
PY
  (cd compiler && timeout 3000 ../bin/ergo test --fresh -j 2 -k LawCaseHoldsTheForeignAuthorities ./nb2/fromcheck 2>&1 | tail -4 | cut -c1-400)
  cp /tmp/barelaws.orig $F
done
git status --short
