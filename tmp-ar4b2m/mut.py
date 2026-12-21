import json,sys
led,name=sys.argv[1],sys.argv[2]
rows=json.load(open(led))
rows=rows if isinstance(rows,list) else next(v for v in rows.values() if isinstance(v,list))
r=next(x for x in rows if x["name"]==name)
s=open(r["file"]).read()
assert s.count(r["from"])==1, ("from count", s.count(r["from"]))
open(r["file"],"w").write(s.replace(r["from"],r["to"]))
print("applied",name,"to",r["file"])
