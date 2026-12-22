(cd std && ../bin/ergo check ./... > /tmp/ck 2>&1; echo "CHECK std exit $?"; python3 -c '
import re
t=open("/tmp/ck",errors="replace").read()
print(len(t))
for l in t.splitlines():
    if re.search(r"S\d{3}|\"(code|message|file)\"|refut|FAIL|check failed|incomplete:|error",l) and "no proof of it" not in l: print(l[:500])
' | head -40; tail -n 2 /tmp/ck | cut -c1-400)
cd compiler
../bin/ergo lint ./nb2/laws > /tmp/l 2>&1; echo "LINT laws exit $?"; tail -n 6 /tmp/l | cut -c1-500
../bin/ergo lint ./nb2/interp > /tmp/l 2>&1; echo "LINT interp exit $?"; tail -n 6 /tmp/l | cut -c1-500
../bin/ergo fmt --check ./nb2/laws ./nb2/interp > /tmp/l 2>&1; echo "FMT exit $?"; tail -n 6 /tmp/l | cut -c1-500
../bin/ergo test --fresh -j 2 ./nb2/laws ./nb2/interp > /tmp/l 2>&1; echo "TEST exit $?"; grep -a -E '^(FAIL|REFUSED|PASS)|refused:|panic' /tmp/l | cut -c1-500 | head -20
