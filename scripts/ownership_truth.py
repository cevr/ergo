#!/usr/bin/env python3
"""Execute the ownership matrix and hand probes to witness their recorded truth.

Truth is what running a program does, never what the checker says. The
checker is erased for the run (EF123 and EF107 refusals dropped, so every
program executes) and the same runtime executes it. Output classes:

  safe        exit 0, output, no line "closed"
  unsafe      exit 0 and a line "closed": a handle was used after its owner closed
  row-unsafe  non-zero exit naming an uncaught typed failure that escaped every declared row
  defect      any other non-zero exit (a runtime defect, not a typed failure)

Usage:
  scripts/ownership_truth.py [--erased BIN | --build] --dump DIR [--only REGEX] [--jobs N] [--results FILE] [--write-truth PATH]

  DIR holds programs.json, written by
    EFFRA_OWNERSHIP_DUMP=DIR EFFRA_OWNERSHIP_FIXTURE=DIR/fixture.txt \\
      go test ./internal/compiler -run TestOwnershipMatrixDump -count=1
  and a node_modules link for JS runs. Without --erased, BIN is built from the
  current tree with the two refusals erased (scripts/ownership_truth.py --build).

--write-truth PATH writes the executed Go and JS truth of the matrix rows, in
generator order, as truth.json (internal/compiler/testdata/ownership_matrix/).
It refuses an unfiltered-run violation: any row whose executed truth differs
from the generator's oracle (or a probe's recorded truth) is a mismatch.

A probe with a "witness" in probes.json is not executed itself: its source
never runs the shape, or its failure races the exit. The named twin (the
same shape made deterministic) is executed and must show the probe's truth.
"""
import argparse
import concurrent.futures as cf
import json
import os
import re
import subprocess
import sys

UNCAUGHT = re.compile(r"\b(WithFile|Boom|Nope|Timeout)\b")
ERASE = '\tif code == "EF123" || code == "EF107" { // PROBE ONLY: erase ownership and row refusals to obtain the runtime truth\n\t\treturn\n\t}\n'


def env(tmp):
    e = dict(os.environ)
    e.update(GOCACHE=os.environ.get("GOCACHE", os.path.expanduser("~/.cache/go-build")), TMPDIR=tmp, GOPROXY="off")
    return e


def build_erased(out, root, scratch):
    """Build an erased checker from the current tree (a copy: the tree is untouched)."""
    import shutil
    import tempfile
    tmp = tempfile.mkdtemp(prefix="erased-", dir=scratch)
    for name in subprocess.check_output(["git", "-C", root, "ls-files", "-z", "--", "go.mod", "cmd", "internal", "runtime"], text=True).split("\0"):
        if name and os.path.exists(os.path.join(root, name)):
            os.makedirs(os.path.dirname(os.path.join(tmp, name)), exist_ok=True)
            shutil.copy(os.path.join(root, name), os.path.join(tmp, name))
    path = os.path.join(tmp, "internal/compiler/semantic.go")
    src = open(path).read()
    head = "func (c *checker) diagnostic(code, message string, span Span) {\n"
    assert head in src, "diagnostic function not found"
    open(path, "w").write(src.replace(head, head + ERASE, 1))
    built = subprocess.run(["go", "build", "-o", out, "./cmd/ef"], cwd=tmp, env=env(os.path.join(scratch, "tmp")), capture_output=True, text=True)
    if built.returncode:
        sys.exit("erased build failed: " + built.stderr)
    shutil.rmtree(tmp, ignore_errors=True)


def execute(binary, path, target, tmp):
    p = subprocess.run([binary, "run", os.path.basename(path), "--target", target], capture_output=True, text=True,
                       env=env(tmp), timeout=300, cwd=os.path.dirname(path))
    out = [l for l in p.stdout.splitlines() if l.strip()]
    err = [l for l in p.stderr.splitlines() if l.strip()]
    return p.returncode, out, err


def classify(rc, out, err):
    if "source has diagnostics" in " ".join(out + err) or "refusing to emit source with diagnostics" in " ".join(out + err):
        return "unknown:diagnostics"
    if rc == 0 and "closed" in out:
        return "unsafe"
    if rc == 0 and out:
        return "safe"
    if rc != 0 and "fiber owner is closed" in " ".join(out + err):
        # The runtime refuses a fiber used after its owner closed: a use
        # after close, caught as a defect rather than printed as "closed".
        return "unsafe"
    if rc != 0 and UNCAUGHT.search(" ".join(out + err)):
        return "row-unsafe"
    return "defect:" + " | ".join((out + err)[-2:])[:120]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--erased")
    ap.add_argument("--build", action="store_true")
    ap.add_argument("--dump", required=True)
    ap.add_argument("--only")
    ap.add_argument("--jobs", type=int, default=8)
    ap.add_argument("--write-truth", metavar="PATH")
    ap.add_argument("--results")
    a = ap.parse_args()
    root = subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True).strip()
    tmp = os.path.join(a.dump, "tmp")
    os.makedirs(tmp, exist_ok=True)
    erased = a.erased
    if erased is None:
        erased = os.path.join(a.dump, "ef-erased")
        build_erased(erased, root, a.dump)
    rows = json.load(open(os.path.join(a.dump, "programs.json")))
    pat = re.compile(a.only) if a.only else None
    work = os.path.join(a.dump, "src")
    os.makedirs(work, exist_ok=True)
    link = os.path.join(a.dump, "node_modules")
    if os.path.exists(link) and not os.path.exists(os.path.join(work, "node_modules")):
        os.symlink(os.path.realpath(link), os.path.join(work, "node_modules"))

    def one(r):
        key = r["set"] + "/" + r["name"]
        if pat and not pat.search(key):
            return None
        path = os.path.join(work, r["set"] + "__" + r["name"].replace("@", "_") + ".ef")
        open(path, "w").write(r["source"])
        res = {"key": key, "recorded": {"go": r["go"], "js": r.get("js", "")}}
        if r.get("witness"):
            # Witnessed by another probe's execution; resolved after the pool.
            res["witness"] = r["witness"]
            return res
        res["go"] = classify(*execute(erased, path, "go", tmp))
        if r.get("js"):
            res["js"] = classify(*execute(erased, path, "js", tmp))
        return res

    with cf.ThreadPoolExecutor(a.jobs) as pool:
        results = [x for x in pool.map(one, rows) if x]
    executed = {x["key"]: x for x in results}
    for x in results:
        if "witness" not in x:
            continue
        twin = executed.get(x["witness"])
        if twin is None:
            sys.exit(f"{x['key']}: witness {x['witness']} was not executed (filtered out?)")
        x["go"] = twin["go"]
        if x["recorded"]["js"]:
            x["js"] = twin.get("js", "")
    bad = 0
    for x in results:
        for target in ("go", "js"):
            want = x["recorded"][target]
            if want and x.get(target) != want:
                bad += 1
                print(f"MISMATCH {x['key']} [{target}]: recorded {want}, executed {x.get(target)}")
    print(f"{len(results)} programs executed, {bad} mismatches")
    if a.results:
        json.dump(results, open(a.results, "w"), indent=1)
    if a.write_truth:
        if pat or bad:
            sys.exit("--write-truth needs an unfiltered run without mismatches")
        truth = []
        for x in results:
            if x["key"].startswith("matrix/"):
                row = {"name": x["key"][len("matrix/"):], "go": x["go"]}
                if "js" in x:
                    row["js"] = x["js"]
                truth.append(row)
        with open(a.write_truth, "w") as f:
            f.write("[\n" + ",\n".join("{\n" + ",\n".join('"%s": "%s"' % kv for kv in row.items()) + "\n}" for row in truth) + "\n]\n")
        print(f"wrote {len(truth)} rows to {a.write_truth}")
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
