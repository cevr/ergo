import json, subprocess
rows = {r["name"]: r for r in json.load(open("std/exec/testdata/mutants.json"))["mutants"]}
want = ["exec-start-body-sink-label-swapped", "exec-lines-body-break-drops-rest", "exec-stdin-body-no-pipe-reason", "exec-replay-body-stderr-lost", "exec-start-interactive-stderr-goes-to-stdout"]
def run(law):
    p = subprocess.run(["../bin/ergo", "test", "--fresh", "-j", "4", "./exec", "--law", law], cwd="std", capture_output=True, text=True, errors="replace")
    lines = [l for l in (p.stdout + p.stderr).splitlines() if law in l and (l.startswith("ok ") or l.startswith("FAIL law"))]
    return p.returncode, (lines or [(p.stdout + p.stderr)[-300:]])[0][:330]
for n in want:
    r = rows[n]
    law = r["killers"][0].split(":law:")[1]
    path = r["file"]
    src = open(path).read()
    print("ROW", n, "applies", src.count(r["from"]))
    print("  clean:", *run(law))
    at = src.index("func " + r["decl"] + "(")
    i = src.index(r["from"], at)
    open(path, "w").write(src[:i] + r["to"] + src[i + len(r["from"]):])
    try:
        print("  mutated:", *run(law))
    finally:
        open(path, "w").write(src)
