import json, subprocess, sys
ledger, name, cwd, cmd = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
rows = json.load(open(ledger))
rows = rows["mutants"] if isinstance(rows, dict) and "mutants" in rows else rows
r = [x for x in rows if x["name"] == name][0]
src = open(r["file"]).read()
assert src.count(r["from"]) >= 1, "from not found"
open(r["file"], "w").write(src.replace(r["from"], r["to"], 1))
try:
    out = subprocess.run(cmd, shell=True, cwd=cwd, capture_output=True, text=True)
    lines = [l for l in (out.stdout + out.stderr).splitlines() if l.startswith("FAIL law") or l.startswith("ok law")]
    print(name, "MUTANT IN:", lines[:3])
    if not lines:
        print((out.stdout + out.stderr)[-3000:])
finally:
    open(r["file"], "w").write(src)
