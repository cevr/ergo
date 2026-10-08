#!/usr/bin/env python3
"""Compare two checkers over the ownership corpus; execute the programs they disagree on.

E2 integrates only as a strict improvement: no program the base checker admits
and runs safely may be refused by the head. This script decides every program
with both checkers (refusals are EF107 and EF123) and executes each program
the two decide differently, with the erased checker, to say which side was
right. Output classes for a program decided differently:

  regression   base admits, head refuses, execution is safe (an over-refusal head introduced)
  improvement  base admits, head refuses, execution is unsafe or row-unsafe
  unsound      base refuses, head admits, execution is unsafe or row-unsafe (head regressed)
  relaxed      base refuses, head admits, execution is safe

Matrix and probe rows are judged by their recorded truth (executed by
scripts/ownership_truth.py); --extra programs are executed here, three times,
and are safe only if every run is. A program executes one path, so a
refusal of a path-dependent program is not an over-refusal: --expect names
those in a JSON object {file name: reason}, reported as "expected" and not
counted as a regression. Programs the erased checker cannot run are
"unverified" (reported, not failing).

Usage:
  scripts/ownership_sweep.py --base BIN --head BIN --erased BIN --dump DIR [--extra DIR ...] [--expect FILE]
(--extra and --expect default to internal/compiler/testdata/ownership_sweep) [--jobs N]

DIR holds programs.json (see scripts/ownership_truth.py) and a node_modules link
for JS runs. --extra adds every *.ef file below a directory (hand probes,
examples). Exit status is 1 when there is a regression or an unsound program.
"""
import argparse
import concurrent.futures as cf
import json
import os
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from ownership_truth import classify, env, execute  # noqa: E402

REFUSALS = ("EF123", "EF107")


def refusals(binary, path, target, tmp):
    p = subprocess.run([binary, "check", os.path.basename(path), "--target", target], capture_output=True, text=True,
                       env=env(tmp), timeout=300, cwd=os.path.dirname(path))
    try:
        report = json.loads(p.stdout.strip().splitlines()[-1])
    except Exception:
        return ["ERR"]
    return sorted({d["code"] for d in report.get("diagnostics", []) if d["code"] in REFUSALS})


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", required=True)
    ap.add_argument("--head", required=True)
    ap.add_argument("--erased", required=True)
    ap.add_argument("--dump", required=True)
    ap.add_argument("--extra", action="append", default=[], help="directory of *.ef programs (default: internal/compiler/testdata/ownership_sweep and examples)")
    ap.add_argument("--expect")
    ap.add_argument("--jobs", type=int, default=8)
    a = ap.parse_args()
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    if not a.extra:
        a.extra = [os.path.join(root, "internal/compiler/testdata/ownership_sweep"), os.path.join(root, "examples")]
    if a.expect is None:
        a.expect = os.path.join(root, "internal/compiler/testdata/ownership_sweep/expect.json")
    tmp = os.path.join(a.dump, "tmp")
    work = os.path.join(a.dump, "sweep")
    os.makedirs(tmp, exist_ok=True)
    os.makedirs(work, exist_ok=True)
    link = os.path.join(a.dump, "node_modules")
    if os.path.exists(link) and not os.path.exists(os.path.join(work, "node_modules")):
        os.symlink(os.path.realpath(link), os.path.join(work, "node_modules"))
    corpus = []
    for r in json.load(open(os.path.join(a.dump, "programs.json"))):
        path = os.path.join(work, r["set"] + "__" + r["name"].replace("@", "_") + ".ef")
        open(path, "w").write(r["source"])
        corpus.append((r["set"] + "/" + r["name"], path, {t: r[t] for t in ("go", "js") if t in r}))
    fixture = os.path.join(os.path.realpath(a.dump), "fixture.txt")
    for extra in a.extra:
        for root, _, files in os.walk(extra):
            if "node_modules" in root:
                continue
            for f in sorted(files):
                if f.endswith(".ef"):
                    source = os.path.join(root, f)
                    key = os.path.relpath(source, extra)
                    # A program names the fixture file as @FIXTURE@.
                    path = os.path.join(work, "extra__" + key.replace(os.sep, "_"))
                    open(path, "w").write(open(source).read().replace("@FIXTURE@", fixture))
                    corpus.append(("extra/" + key, path, {"go": None, "js": None}))

    corpus_targets = {key: targets for key, _, targets in corpus}
    expect = json.load(open(a.expect)) if a.expect else {}

    def one(item):
        key, path, targets = item
        row = {"key": key}
        for target in targets:
            row[target] = (refusals(a.base, path, target, tmp), refusals(a.head, path, target, tmp))
        return row, path

    with cf.ThreadPoolExecutor(a.jobs) as pool:
        decided = list(pool.map(one, corpus))
    different = []
    for row, path in decided:
        for target in [t for t in ("go", "js") if t in row]:
            base, head = row[target]
            if bool(base) != bool(head) and "ERR" not in base + head:
                different.append((row["key"], path, target, bool(base), corpus_targets[row["key"]][target]))
    print(f"{len(decided)} programs decided by both checkers, {len(different)} decisions differ")

    def execute_one(item):
        key, path, target, base_refuses, recorded = item
        if recorded is not None:
            return key, target, base_refuses, recorded
        # A race decides some programs (a failing child with no sleep): a
        # program is safe only if every run is.
        runs = [classify(*execute(a.erased, path, target, tmp)) for _ in range(3)]
        run = next((r for r in runs if r != "safe"), "safe")
        return key, target, base_refuses, run

    counts = {"regression": 0, "improvement": 0, "unsound": 0, "relaxed": 0, "expected": 0, "unverified": 0}
    with cf.ThreadPoolExecutor(a.jobs) as pool:
        for key, target, base_refuses, run in pool.map(execute_one, different):
            if run == "safe":
                kind = "relaxed" if base_refuses else "regression"
                if kind == "regression" and os.path.basename(key) in expect:
                    kind = "expected"
            elif run in ("unsafe", "row-unsafe"):
                kind = "unsound" if base_refuses else "improvement"
            else:
                kind = "unverified"
            counts[kind] += 1
            print(f"{kind:12} {key} [{target}] {'executed' if key.startswith('extra/') else 'recorded'} {run}")
    print(json.dumps(counts))
    sys.exit(1 if counts["regression"] or counts["unsound"] else 0)


if __name__ == "__main__":
    main()
