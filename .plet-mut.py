import json, subprocess, shutil
led = json.load(open("compiler/check/rows/testdata/mutants.json"))
key = [k for k, v in led.items() if isinstance(v, list)][0]
for r in led[key]:
    if not r["name"].startswith("rows-package-let-"):
        continue
    src = open(r["file"]).read()
    assert src.count(r["from"]) == 1, r["name"]
    shutil.copy(r["file"], "/tmp/orig.ergo")
    open(r["file"], "w").write(src.replace(r["from"], r["to"]))
    p = subprocess.run(["../bin/ergo", "test", "--fresh", "-k", "^PackageLetRowsAreEmpty$", "./check/rows"], cwd="compiler", capture_output=True, text=True)
    shutil.copy("/tmp/orig.ergo", r["file"])
    out = [l for l in (p.stdout + p.stderr).splitlines() if "PackageLetRowsAreEmpty" in l]
    print("MUTANT", r["name"], "exit", p.returncode, "|", (out[-1] if out else "")[:300])
p = subprocess.run(["../bin/ergo", "test", "--fresh", "-k", "^PackageLetRowsAreEmpty$", "./check/rows"], cwd="compiler", capture_output=True, text=True)
print("UNMUTATED exit", p.returncode, [l for l in (p.stdout + p.stderr).splitlines() if "PackageLetRowsAreEmpty" in l][-1:])
