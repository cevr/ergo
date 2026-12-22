import json,subprocess,sys
led=json.load(open("compiler/nb2/fromcheck/testdata/mutants.json"))
rows=[r for r in (led["mutants"] if "mutants" in led else led["rows"]) if r["name"].startswith("fromcheck-law-context-") and "BINDS-TESTING-STAGES" in r["origin"]]
print(len(rows),"rows")
for r in rows:
    src=open(r["file"]).read(); assert src.count(r["from"])==1,(r["name"],src.count(r["from"]))
    open(r["file"],"w").write(src.replace(r["from"],r["to"]))
    try:
        p=subprocess.run(["../bin/ergo","test","--fresh","./nb2/fromcheck","--law","GenericOwnersLawRunsAtTheInstanceItsContextBinds"],cwd="compiler",capture_output=True,text=True)
    finally:
        open(r["file"],"w").write(src)
    o=p.stdout+p.stderr
    print("==",r["name"],"exit",p.returncode,"KILLED" if "FAIL law GenericOwnersLaw" in o else "NOT-KILLED"); print(o[:700],flush=True)
