#!/usr/bin/env python3
# rows-to-judge.py BASE.json MAIN.json: the names of the mutant ledger rows of MAIN that a fresh run must judge,
# one per line, sorted: a row whose name BASE does not have, or whose "from", "to", "file" or KILLERS differ from
# BASE's row of that name (the root, 2026-12-13: a row re-pointed from a Go test to an Ergo law is the off-Go road's
# main change and its fresh kill by the new killer is the evidence). A row whose killers are EMPTY in MAIN is a recorded
# gap (rulings 17, 23, 28) and is never judged: nothing claims to kill it. A row that only moved in the file, or whose
# rule, anchor or gap text alone changed, is not judged; a row BASE has and MAIN dropped is not judged. An empty or missing BASE file means every row of MAIN is new (the ledger was added). A file that does not
# parse, or that holds two rows of one name, exits 2 (the caller stops: a guess here judges the wrong rows).
import json, sys

def rows(path):
    try:
        text = open(path, encoding="utf-8").read()
    except FileNotFoundError:
        return {}
    if not text.strip():
        return {}
    doc = json.loads(text)
    out = {}
    for r in doc.get("mutants", []) if isinstance(doc, dict) else doc:
        n = r.get("name")
        if not n:
            continue
        if n in out:
            raise ValueError("two rows named %r in %s" % (n, path))
        out[n] = (r.get("from"), r.get("to"), r.get("file"), tuple(sorted(r.get("killers") or [])))
    return out

try:
    base, main = rows(sys.argv[1]), rows(sys.argv[2])
except (ValueError, IndexError) as e:
    print("rows-to-judge: %s" % e, file=sys.stderr)
    sys.exit(2)
# (the root, 2026-12-20, own-scripts 9) A third argument splits the rows by JUDGE: "ergo-form" prints only the rows one of whose
# killers is a form only the Ergo judge reads (fixture:, command:, refute:); "rest" prints the others. No third argument: every row.
ERGO_FORMS = ("fixture:", "command:", "refute:")
want = sys.argv[3] if len(sys.argv) > 3 else ""
if want not in ("", "ergo-form", "rest"):
    print("rows-to-judge: the third argument is ergo-form or rest", file=sys.stderr)
    sys.exit(2)
for n in sorted(main):
    if main[n][3] and base.get(n) != main[n]:
        form = any(k.startswith(ERGO_FORMS) for k in main[n][3])
        if want == "" or (want == "ergo-form") == form:
            print(n)
