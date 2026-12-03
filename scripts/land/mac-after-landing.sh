#!/bin/sh
# mac-after-landing.sh <full main hash>: start the Mac's background
# verification of a landed head (MAC-WIRE). It sends the Mac-side runner
# (mac-runner.sh beside this file) to MAC_HOST's ~/.cache/ergo-verify/bin/
# with this host's names in its first lines, and queues the hash there: the
# Mac fetches it, runs mac-quick.sh, then scripts/linked/background.sh, one
# at a time (a newer hash replaces a queued one, never the running one).
# It returns within 10 s and always exits 0 (a landing never waits on the
# Mac). Results come back to MAC_RESULTS/<hash>/{summary,steps,fails}.txt;
# an unreachable or refused Mac is one line in MAC_RESULTS/unreachable.log.
#
#   MAC_HOST     the Mac, as ssh names it          (cvr@cristians-macbook-pro)
#   MAC_BOX      this host, as the Mac's ssh names it (bite-workbox)
#   MAC_RESULTS  this host's results folder        ($HOME/.cache/baton/wf10/verdict-debt/mac)
#   MAC_HUB      this host's main checkout, the Mac's fetch fallback (/home/exedev/Developer/personal/ergo)
set -u
H=${1:-}
MAC=${MAC_HOST:-cvr@cristians-macbook-pro}
BOX=${MAC_BOX:-bite-workbox}
D=${MAC_RESULTS:-$HOME/.cache/baton/wf10/verdict-debt/mac}
HUB=${MAC_HUB:-/home/exedev/Developer/personal/ergo}
R=$(cd "$(dirname "$0")" && pwd)/mac-runner.sh
if ! echo "$H" | grep -Eq '^[0-9a-f]{40}$'; then echo "usage: sh $0 <full 40-hex hash>" >&2; exit 2; fi
mkdir -p "$D"
LOG=$D/unreachable.log
B='~/.cache/ergo-verify/bin'
out=$({
  printf 'ERGO_VERIFY_BOX=%s\nERGO_VERIFY_DEST=%s\nERGO_VERIFY_HUB=%s\n' "$BOX" "$D" "$HUB"
  cat "$R"
} | timeout -k 1 8 ssh -o BatchMode=yes -o ConnectTimeout=5 "$MAC" \
  "mkdir -p $B && cat > $B/after-landing.sh.new && mv -f $B/after-landing.sh.new $B/after-landing.sh && sh $B/after-landing.sh enqueue $H" 2>&1)
rc=$?
if [ "$rc" -ne 0 ]; then
  echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) $H ssh exit $rc: $(printf '%s' "$out" | tr '\n' ' ' | cut -c1-200)" >>"$LOG"
  echo "mac unreachable (exit $rc): logged in $LOG"
  exit 0
fi
echo "$out"
echo "results: $D/$H/summary.txt"
exit 0
