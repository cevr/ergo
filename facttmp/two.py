import json, sys
p = sys.argv[1]
lines = open(p).read().split("\n")
rows = [l for l in lines if l.startswith('    {"name":')]
first = next(i for i, l in enumerate(lines) if l.startswith('    {"name":'))
keep = [l.rstrip(",") for l in rows if "wired-row-arg" in l]
assert len(keep) == 2
open(p, "w").write("\n".join(lines[:first] + [",\n".join(keep)] + ["]", "}", ""]))
json.load(open(p))
