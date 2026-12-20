import json, sys
rows = json.load(open(sys.argv[2] if len(sys.argv) > 2 else "compiler/nb2/fromcheck/testdata/mutants.json"))
if isinstance(rows, dict):
    rows = [v for k in rows for v in (rows[k] if isinstance(rows[k], list) else [])]
row = [r for r in rows if r["name"] == sys.argv[1]][0]
src = open(row["file"]).read()
assert src.count(row["from"]) >= 1, "from not found"
open(row["file"], "w").write(src.replace(row["from"], row["to"], 1))
print("applied", row["name"], row["file"])
