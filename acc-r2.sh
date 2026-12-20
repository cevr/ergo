cd "$(git rev-parse --show-toplevel)"
( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval && ../bin/ergo test --fresh -j 2 ./eval' ) > /tmp/acc-1.log 2>&1; echo "ACC 1 exit $?"; grep -a -E "^(FAIL|REFUSED|error|check-apply)" /tmp/acc-1.log | tail -6 | cut -c1-400; tail -6 /tmp/acc-1.log | cut -c1-400; for cf in compiler/ergo.cases std/ergo.cases; do git checkout -q -- $cf; done
( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./eval' ) > /tmp/acc-2.log 2>&1; echo "ACC 2 exit $?"; grep -a -E "^(FAIL|REFUSED|error|check-apply)" /tmp/acc-2.log | tail -6 | cut -c1-400; tail -6 /tmp/acc-2.log | cut -c1-400; for cf in compiler/ergo.cases std/ergo.cases; do git checkout -q -- $cf; done
( systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 timeout 3600s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root .' ) > /tmp/acc-3.log 2>&1; echo "ACC 3 exit $?"; grep -a -E "^(FAIL|REFUSED|error|check-apply)" /tmp/acc-3.log | tail -6 | cut -c1-400; tail -6 /tmp/acc-3.log | cut -c1-400; for cf in compiler/ergo.cases std/ergo.cases; do git checkout -q -- $cf; done
KBH_PKG=eval
KBH_ROWS="eval-externrows-agree-runs-the-native-twice eval-externrows-undrawn-counts-as-agreeing"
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
for cf in compiler/ergo.cases std/ergo.cases modules/ergo.cases; do git checkout -q -- "$cf" 2>/dev/null; done
git status --short | grep -v '^?? bin' | head -n 3
echo KBH rc=$rc

git status --short
