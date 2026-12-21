import json, re, subprocess, os
R = os.getcwd()
ROWS = [('nb2/fromcheck', 'fromcheck-actor-changes-loop-drops-the-overflowed')]
def build():
    p = subprocess.run(['../bin/ergo', 'build', '-o', '../bin/ergo-self', './cmd/ergo'], cwd=R + '/compiler', capture_output=True, text=True, errors='replace')
    return p.returncode, (p.stdout + p.stderr)[-300:]
def run(k, kp):
    env = dict(os.environ, ERGO_STD=R + '/std', CI='1')
    try:
        p = subprocess.run(['timeout', '900', R + '/bin/ergo-self', 'test', '--fresh', '-j', '1', '-k', '^%s$' % k, './' + kp], cwd=R + '/std', capture_output=True, text=True, errors='replace', env=env)
    except Exception as e:
        return 99, str(e)
    return p.returncode, p.stdout + p.stderr
bad = 0
rc, out = build()
if rc != 0:
    print('KBH CLEAN ergo-self DID NOT BUILD: ' + out.replace('\n', ' | ')); raise SystemExit(9)
clean = {}
for pkg, name in ROWS:
    d = json.load(open('compiler/%s/testdata/mutants.json' % pkg)); r = next((x for x in d['mutants'] if x.get('name') == name), None)
    if r is None:
        print('KBH %s NO SUCH ROW' % name); bad += 1; continue
    for killer in r['killers']:
        kp, _, k = killer.split(':'); kp = kp[len('std/'):]
        if k not in clean: clean[k] = run(k, kp)
for pkg, name in ROWS:
    d = json.load(open('compiler/%s/testdata/mutants.json' % pkg)); r = next((x for x in d['mutants'] if x.get('name') == name), None)
    if r is None: continue
    f = r['file']; src = open(f).read(); n = src.count(r['from'])
    if n != 1:
        print('KBH %s: the from text is in %s %d times' % (name, f, n))
        if n == 0: bad += 1; continue
    i = src.index(r['from']); open(f, 'w').write(src[:i] + r['to'] + src[i + len(r['from']):])
    try:
        brc, bout = build()
        res = []
        for killer in r['killers']:
            kp, _, k = killer.split(':'); kp = kp[len('std/'):]
            okre = re.compile(r'^ok (law |test )?([A-Za-z0-9_]+[.])*%s(\s|$)' % re.escape(k), re.M)
            failre = re.compile(r'^(FAIL|REFUSED) (law |test )?([A-Za-z0-9_]+[.])*%s\b.*' % re.escape(k), re.M)
            c_rc, c_out = clean[k]; c_ok = okre.search(c_out) is not None
            if brc != 0:
                print('KBH %s :: %s :: MUTANT DID NOT BUILD (a kill by the build, not by the law) :: %s' % (name, killer, bout.replace('\n', ' | '))); bad += 1; continue
            m_rc, m_out = run(k, kp); fm = failre.search(m_out); m_ok = okre.search(m_out) is not None
            verdict = 'KILLED-BY-HAND' if (c_ok and not m_ok and fm and fm.group(1) == 'FAIL') else 'NOT SHOWN'
            if verdict != 'KILLED-BY-HAND': bad += 1
            print('KBH %s :: %s :: %s :: clean exit %d ok-line %s :: mutant exit %d ok-line %s :: %s' % (name, killer, verdict, c_rc, 'yes' if c_ok else 'NO', m_rc, 'yes' if m_ok else 'no', (fm.group(0)[:260] if fm else 'no line of the killer: ' + ' | '.join(m_out.strip().splitlines()[-3:])[:300])))
    finally:
        open(f, 'w').write(src)
print('KBH-END bad %d' % bad)
raise SystemExit(1 if bad else 0)
