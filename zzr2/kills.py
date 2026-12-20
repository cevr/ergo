import json, subprocess, sys
rows = sys.argv[1:]
led = json.load(open("compiler/eval/testdata/mutants.json"))["mutants"]
by = {r["name"]: r for r in led}
def law(name):
    p = subprocess.run(["sh", "-c", "cd compiler && ../bin/ergo test --fresh -k '(^|[.])" + name + "$' ./eval"], capture_output=True, text=True)
    lines = [l[:220] for l in (p.stdout + p.stderr).splitlines() if l.startswith("ok ") or l.startswith("FAIL law") or l.startswith("FAIL test")]
    return p.returncode, lines
for n in rows:
    r = by[n]
    f = r["file"]
    src = open(f).read()
    cnt = src.count(r["from"])
    print("== row", n, "from occurs", cnt)
    if cnt != 1:
        continue
    open(f, "w").write(src.replace(r["from"], r["to"], 1))
    try:
        for k in r["killers"]:
            name = k.split(":")[-1]
            rc, lines = law(name)
            print("  mutated", name, "exit", rc, "|", " / ".join(lines))
    finally:
        open(f, "w").write(src)
subprocess.run(["git", "checkout", "--", "compiler/ergo.cases"])
