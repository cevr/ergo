import json, sys
ledger, name, mode = sys.argv[1], sys.argv[2], sys.argv[3]
rows = json.load(open(ledger))
rows = rows["mutants"] if isinstance(rows, dict) and "mutants" in rows else (rows if isinstance(rows, list) else next(v for v in rows.values() if isinstance(v, list)))
row = next(r for r in rows if r["name"] == name)
path = row["file"]
src = open(path).read()
if mode == "apply":
    assert src.count(row["from"]) >= 1, "from not found"
    open(path + ".orig", "w").write(src)
    open(path, "w").write(src.replace(row["from"], row["to"], 1) if src.count(row["from"]) == 1 else src.replace(row["from"], row["to"], 1))
    print("applied", name, "to", path, "count", src.count(row["from"]))
else:
    import os
    open(path, "w").write(open(path + ".orig").read())
    os.remove(path + ".orig")
    print("restored", path)
