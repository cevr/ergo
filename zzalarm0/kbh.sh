KBH_PKG=nb2/interp; KBH_ROWS="interp-an-alarm-with-no-time-left-is-unarmed interp-a-wake-settles-no-due-alarm"
(
# kill-by-hand.sh (the root, 2026-12-20; ruling 46): the kill of a ledger row shown on the GO ROUTE by hand:
# the row's killer passes on the unmutated tree with its own ok line, and fails under the mutant with its own FAIL line.
# Run at a repository root (a lane's VM: vmrun.sh -f a copy of this file whose first line sets KBH_PKG and KBH_ROWS).
# KBH_PKG: the package's folder under compiler/ (eval, nb2/fromcheck, nb2/laws, ...). KBH_ROWS: row names, space separated.
: "${KBH_PKG:?}" "${KBH_ROWS:?}"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || { echo "KBH BUILD FAILED"; exit 9; }
python3 - "$KBH_PKG" $KBH_ROWS <<'EOF'
import json, re, subprocess, sys
pkg, names = sys.argv[1], sys.argv[2:]
d = json.load(open('compiler/%s/testdata/mutants.json' % pkg))
rows = d if isinstance(d, list) else next(v for v in d.values() if isinstance(v, list))
bad = 0
def run(k, kp):
    p = subprocess.run(['../bin/ergo', 'test', '--fresh', '-k', '^%s$' % k, './' + kp], cwd='compiler', capture_output=True, text=True, errors='replace')
    return p.returncode, p.stdout + p.stderr
for name in names:
    r = next((x for x in rows if x.get('name') == name), None)
    if r is None:
        print('KBH %s NO SUCH ROW' % name); bad += 1; continue
    f = r['file']; src = open(f).read(); n = src.count(r['from'])
    if n == 0:
        print('KBH %s DOES NOT APPLY (from text absent in %s)' % (name, f)); bad += 1; continue
    at = 0
    if n > 1:
        m = re.search(r'(func|law|type|test)\s+(\([^)]*\)\s*)?%s\b' % re.escape(r.get('decl', '')), src)
        at = m.start() if m else 0
    i = src.index(r['from'], at)
    mut = src[:i] + r['to'] + src[i + len(r['from']):]
    for killer in r.get('killers', []):
        k = killer.split(':')[-1]
        # the killer's own package (a row of one package may name a law of another: "compiler/nb2/laws:law:Name"); 12-20, the sometimes row
        kp = killer.split(':')[0][len('compiler/'):] if killer.startswith('compiler/') and ':' in killer else pkg
        okre = re.compile(r'^ok (law |test )?([A-Za-z0-9_]+[.])*%s(\s|$)' % re.escape(k), re.M)
        failre = re.compile(r'^FAIL (law |test )?([A-Za-z0-9_]+[.])*%s\b.*' % re.escape(k), re.M)
        c_rc, c_out = run(k, kp)
        open(f, 'w').write(mut)
        try:
            m_rc, m_out = run(k, kp)
        finally:
            open(f, 'w').write(src)
        c_ok = c_rc == 0 and okre.search(c_out) is not None
        fm = failre.search(m_out)
        verdict = 'KILLED-BY-HAND' if (c_ok and m_rc != 0 and fm) else 'NOT SHOWN'
        if verdict != 'KILLED-BY-HAND': bad += 1
        print('KBH %s :: %s :: %s :: clean exit %d ok-line %s :: mutant exit %d :: %s' % (name, killer, verdict, c_rc, 'yes' if okre.search(c_out) else 'NO', m_rc, (fm.group(0)[:200] if fm else 'no FAIL line of the killer: ' + ' | '.join(m_out.strip().splitlines()[-3:])[:300])))
print('KBH-END bad %d' % bad)
sys.exit(1 if bad else 0)
EOF
rc=$?
# a mutant's refuted case is stored in the cases file: that is the mutant's, never the tree's
for cf in compiler/ergo.cases std/ergo.cases modules/ergo.cases; do git checkout -q -- "$cf" 2>/dev/null; done
git status --short | grep -v '^?? bin' | head -n 3
exit $rc

)
KBH_PKG=nb2/fromcheck; KBH_ROWS="fromcheck-stopafter-with-no-time-left-arms fromcheck-after-with-no-time-left-is-unarmed"
(
# kill-by-hand.sh (the root, 2026-12-20; ruling 46): the kill of a ledger row shown on the GO ROUTE by hand:
# the row's killer passes on the unmutated tree with its own ok line, and fails under the mutant with its own FAIL line.
# Run at a repository root (a lane's VM: vmrun.sh -f a copy of this file whose first line sets KBH_PKG and KBH_ROWS).
# KBH_PKG: the package's folder under compiler/ (eval, nb2/fromcheck, nb2/laws, ...). KBH_ROWS: row names, space separated.
: "${KBH_PKG:?}" "${KBH_ROWS:?}"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || { echo "KBH BUILD FAILED"; exit 9; }
python3 - "$KBH_PKG" $KBH_ROWS <<'EOF'
import json, re, subprocess, sys
pkg, names = sys.argv[1], sys.argv[2:]
d = json.load(open('compiler/%s/testdata/mutants.json' % pkg))
rows = d if isinstance(d, list) else next(v for v in d.values() if isinstance(v, list))
bad = 0
def run(k, kp):
    p = subprocess.run(['../bin/ergo', 'test', '--fresh', '-k', '^%s$' % k, './' + kp], cwd='compiler', capture_output=True, text=True, errors='replace')
    return p.returncode, p.stdout + p.stderr
for name in names:
    r = next((x for x in rows if x.get('name') == name), None)
    if r is None:
        print('KBH %s NO SUCH ROW' % name); bad += 1; continue
    f = r['file']; src = open(f).read(); n = src.count(r['from'])
    if n == 0:
        print('KBH %s DOES NOT APPLY (from text absent in %s)' % (name, f)); bad += 1; continue
    at = 0
    if n > 1:
        m = re.search(r'(func|law|type|test)\s+(\([^)]*\)\s*)?%s\b' % re.escape(r.get('decl', '')), src)
        at = m.start() if m else 0
    i = src.index(r['from'], at)
    mut = src[:i] + r['to'] + src[i + len(r['from']):]
    for killer in r.get('killers', []):
        k = killer.split(':')[-1]
        # the killer's own package (a row of one package may name a law of another: "compiler/nb2/laws:law:Name"); 12-20, the sometimes row
        kp = killer.split(':')[0][len('compiler/'):] if killer.startswith('compiler/') and ':' in killer else pkg
        okre = re.compile(r'^ok (law |test )?([A-Za-z0-9_]+[.])*%s(\s|$)' % re.escape(k), re.M)
        failre = re.compile(r'^FAIL (law |test )?([A-Za-z0-9_]+[.])*%s\b.*' % re.escape(k), re.M)
        c_rc, c_out = run(k, kp)
        open(f, 'w').write(mut)
        try:
            m_rc, m_out = run(k, kp)
        finally:
            open(f, 'w').write(src)
        c_ok = c_rc == 0 and okre.search(c_out) is not None
        fm = failre.search(m_out)
        verdict = 'KILLED-BY-HAND' if (c_ok and m_rc != 0 and fm) else 'NOT SHOWN'
        if verdict != 'KILLED-BY-HAND': bad += 1
        print('KBH %s :: %s :: %s :: clean exit %d ok-line %s :: mutant exit %d :: %s' % (name, killer, verdict, c_rc, 'yes' if okre.search(c_out) else 'NO', m_rc, (fm.group(0)[:200] if fm else 'no FAIL line of the killer: ' + ' | '.join(m_out.strip().splitlines()[-3:])[:300])))
print('KBH-END bad %d' % bad)
sys.exit(1 if bad else 0)
EOF
rc=$?
# a mutant's refuted case is stored in the cases file: that is the mutant's, never the tree's
for cf in compiler/ergo.cases std/ergo.cases modules/ergo.cases; do git checkout -q -- "$cf" 2>/dev/null; done
git status --short | grep -v '^?? bin' | head -n 3
exit $rc

)
