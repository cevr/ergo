#!/bin/sh
# item.sh ID (afterbox, 2026-12-18): run ~/mq/ID.sh in a CLEAN tree at M: ~/t is made afresh for every item (a shared clone of ~/ergo
# checked out at M, bin/ergo copied from setup's build), so a line never sees another line's edits (a mutant row edits its tree). The path
# ~/t is the same for every item (the Go build cache keys on it). Output ~/mq/ID.log; files a line wrote under LA/N-logs/ (its rows-*.log)
# go to ~/mq/ID.extra (a base64 tgz); then ~/mq/ID.rc "RC <exit> SECONDS <s>", written last: no rc file = the item did not run to an exit,
# and the caller counts a failed box. ~/mq/ID.peak: the box's peak used memory (MiB) while the item ran.
id=$1; m=$HOME/mq; M=; N=; LA=; . "$m/box.env"; . "$m/setup.env"
[ "$scope" = 1 ] || PATH=$m/bin:$PATH
# (a box's /tmp is a 4 GB tmpfs; hel's /tmp is a disk: test binaries and t.TempDir go to ~/tmp, made empty for each item; umask as a lane's)
GOMAXPROCS=8; TMPDIR=$HOME/tmp; GOTMPDIR=$HOME/tmp; export PATH GOMAXPROCS TMPDIR GOTMPDIR; unset GOMEMLIMIT GOFLAGS; umask 022
if [ -e "$TMPDIR" ]; then chmod -R u+w "$TMPDIR" 2> /dev/null; rm -r -f "$TMPDIR"; fi; mkdir -p "$TMPDIR" || exit 3
t=$HOME/t
if [ -e "$t" ]; then chmod -R u+w "$t" 2> /dev/null; rm -r -f "$t"; fi
[ -e "$t" ] && { echo "ITEM $id: the old tree $t could not be removed" > "$m/$id.log"; exit 3; }
git clone -q --shared --no-checkout "$HOME/ergo" "$t" > "$m/$id.log" 2>&1 && git -C "$t" checkout -q --detach "$M" >> "$m/$id.log" 2>&1 || { echo "ITEM $id: no clean tree at $M" >> "$m/$id.log"; exit 3; }
mkdir -p "$t/bin" && cp "$HOME/ergo/bin/ergo" "$t/bin/ergo" || exit 3
x=; [ -n "$LA" ] && x=$LA/$N-logs && mkdir -p "$x" && find "$x" -maxdepth 1 -type f -name 'rows-*' -exec rm -f {} +
( pk=0; while :; do u=$(awk '/^MemTotal:/{t=$2} /^MemAvailable:/{a=$2} END{print int((t-a)/1024)}' /proc/meminfo 2> /dev/null); [ "${u:-0}" -gt "$pk" ] && pk=$u && echo $pk > "$m/$id.peak"; sleep 5; done ) &
smp=$!
cd "$t" || exit 3
s=$(date +%s); LANE_ROOT=$t sh "$m/$id.sh" > "$m/$id.log" 2>&1 < /dev/null; r=$?; e=$(( $(date +%s) - s ))
kill $smp 2> /dev/null
# (the root, 16:16Z) a line that tees its output to a file under LA/N-logs (the mutant-judge lines) gets that file whole in its own log too
if [ -n "$x" ] && [ -n "$(find "$x" -maxdepth 1 -type f -name 'rows-*' 2> /dev/null | head -n 1)" ]; then (cd "$x" && tar -czf - rows-*) | base64 > "$m/$id.extra"
  for rf in "$x"/rows-*; do printf '\n--- %s (the file this line wrote with tee; it comes back beside this log too) ---\n' "${rf##*/}"; cat "$rf"; done >> "$m/$id.log"; fi
echo "RC $r SECONDS $e" > "$m/$id.rc.t" && mv "$m/$id.rc.t" "$m/$id.rc"
