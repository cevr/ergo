command -v bunx || { curl -fsSL https://bun.sh/install | bash >/dev/null 2>&1; export PATH=$HOME/.bun/bin:$PATH; }
command -v java | head -1
export PATH=/usr/local/bin:$HOME/.bun/bin:$PATH
for i in 1 2 3 4 5; do (cd /tmp && bunx everystate@0.4.6 --help >/tmp/h 2>&1); head -c 200 /tmp/h; grep -q ConnectionClosed /tmp/h || break; done
curl -sS -m 20 -o /dev/null -w "npm %{http_code}\n" https://registry.npmjs.org/everystate
env | grep -i "registry\|proxy"; cat ~/.npmrc 2>/dev/null | grep -i registry
cd compiler/nativert/testdata/tla
for c in RefWait RefWaitBugBlocksWorker RefWaitBugReleaseWakesNone RefWaitBugStopCutsWaiter RefWaitBugDefectKeepsHold RefWaitBugSelfNoReport; do
  timeout 900 bunx everystate@0.4.6 -json -config $c.cfg RefWait.tla > /tmp/$c.json 2>/tmp/$c.err; echo "$c exit $?"; head -c 700 /tmp/$c.json; echo; tail -3 /tmp/$c.err
done
true
