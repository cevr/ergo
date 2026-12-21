#!/bin/sh
# slot.sh P K LIST KEEP (afterbox, 2026-12-18, AFTER-LANDING-RUN-RUNS-IN-BOXES; from v5box/v14box box-slot.sh): slot K of the run P. It takes
# the items of P/list.LIST one by one (a claim is "mkdir P/claim/ID" under P/claim.lock), runs each in its box row-ab-<name>-K (made on the
# first item: create from the snapshot, the kit, setup.sh), and writes the item's log to its hel path (P/items/ID.out), its exit to P/rc/ID and
# "box <b> seconds <s> peak <MiB>" to P/where/ID. NOTHING RUNS ON HEL. A failed box (create, setup, kit, start, a job lost, killed by memory
# or past MIN minutes, a result or log that cannot be read) is removed; the item it held is given back, and an item whose box failed twice is
# NOT RUN: P/notrun/ID holds the two failures (never an exit, never a red, never a green). A slot makes at most MAKES boxes; setup exit 11
# (M's bin/ergo does not build) writes P/fatal and every slot stops. KEEP=1: the box stays for the next list (P/slot.K.box).
# A stop (TERM, INT, HUP): a create in flight is waited for, then the box goes; a wait in flight is cut; the box goes.
P=$1; k=$2; li=$3; keep=$4; . "$P/env"
command -v instabox > /dev/null 2>&1 || PATH=$HOME/.local/bin:$PATH; export PATH
S=$P/slot.$k; L=$S.log; I=$P/items; me="$k $$"
say() { echo "$(date -u +%H:%M:%SZ) $*" >> "$L"; }
cp=; cpk=
# bgw: run a command in the background and wait for it, so a stop is taken at once (sh defers a trap until a foreground command returns)
bgw() { "$@" & cp=$!; wait $cp; r=$?; while kill -0 $cp 2> /dev/null; do wait $cp; r=$?; done; cp=; return $r; }
rmbox() { [ -s "$S.box" ] || return 0; rb=$(cat "$S.box"); instabox rm "$rb" --yes >> "$L" 2>&1; echo "$rb" >> "$P/boxes.removed"; : > "$S.box"; say "removed $rb"; }
stop() { trap '' TERM INT HUP; if [ -n "$cp" ]; then if [ "$cpk" = create ]; then wait $cp 2> /dev/null; else kill $cp 2> /dev/null; wait $cp 2> /dev/null; fi; fi; rmbox; exit 143; }
trap stop TERM INT HUP
jobid() { sed -n 's/.*"jobId" *: *"\([^"]*\)".*/\1/p; s/.*started job \([0-9A-Za-z_-]*\).*/\1/p' | head -n 1; }
# mk: 0 a ready box in S.box; 1 no more boxes for this slot (or the run is fatal); 2 this box failed (removed)
mk() { [ -f "$P/fatal" ] && return 1; n=$(( $(cat "$S.made" 2> /dev/null || echo 0) + 1 )); [ $n -le "$MAKES" ] || return 1; echo $n > "$S.made"
  b=row-ab-$name-$k; [ $n = 1 ] || b=$b-$n
  [ $n = 1 ] && [ "$STAGGER" -gt 0 ] && case $k in *[!0-9]*) ;; *) sleep $(( (k - 1) * STAGGER ));; esac
  echo "$b" >> "$P/boxes.made"; echo "$b" > "$S.box"; t0=$(date +%s)
  cpk=create; bgw instabox create --name "$b" --snapshot "$snap" --secrets GH_TOKEN --delete-after 6h --meta "after=$name" >> "$L" 2>&1; r=$?; cpk=
  [ $r = 0 ] || { say "$b create failed"; echo "$b: create" >> "$P/boxfail"; rmbox; return 2; }
  instabox exec --stdin --timeout 120 "$b" -- 'mkdir -p ~/mq && tar -C ~/mq -xf -' < "$P/kit.tar" >> "$L" 2>&1 || { say "$b kit upload failed"; echo "$b: kit" >> "$P/boxfail"; rmbox; return 2; }
  j=$(instabox exec --background --json "$b" -- "sh ~/mq/setup.sh $REF $M" 2>> "$L" | jobid); [ -n "$j" ] || { say "$b setup did not start"; echo "$b: setup start" >> "$P/boxfail"; rmbox; return 2; }
  bgw instabox jobs wait "$b" "$j" --timeout 40m > /dev/null 2>&1; r=$?; instabox jobs logs "$b" "$j" > "$S.setup.$n.log" 2>&1
  if [ $r = 11 ]; then say "$b: M's bin/ergo does not build"; grep -a '^SETUP' "$S.setup.$n.log" > "$P/fatal"; echo "bin/ergo does not build at M" >> "$P/fatal"; rmbox; return 1; fi
  [ $r = 0 ] || { say "$b setup exit $r"; echo "$b: setup exit $r $(grep -a '^SETUP' "$S.setup.$n.log" | tail -n 1)" >> "$P/boxfail"; rmbox; return 2; }
  echo "$b ready_s=$(( $(date +%s) - t0 )) :: $(grep -a '^SETUP' "$S.setup.$n.log" | tail -n 1)" >> "$P/boxes.ready"; say "$b ready"; return 0; }
pick() { ( flock 9; while IFS= read -r c; do { [ -f "$P/rc/$c" ] || [ -f "$P/notrun/$c" ] || [ -d "$P/claim/$c" ]; } && continue; mkdir "$P/claim/$c" 2> /dev/null && { echo "$me" > "$P/claim/$c/owner"; echo "$c"; exit 0; }; done < "$P/list.$li"; exit 1 ) 9> "$P/claim.lock"; }
mine() { [ "$(cat "$P/claim/$id/owner" 2> /dev/null)" = "$me" ] && [ ! -f "$P/rc/$id" ] && [ ! -f "$P/notrun/$id" ]; }
giveback() { mine || return 0; ( flock 9; rm -f "$P/claim/$id/owner"; rmdir "$P/claim/$id" 2> /dev/null ) 9> "$P/claim.lock"; say "gave back $id"; }
boxfail() { echo "$b: $1" >> "$P/tries/$id"; say "$id box failed: $1"; rmbox
  if [ "$(wc -l < "$P/tries/$id")" -ge 2 ]; then ( flock 9; tr '\n' ';' < "$P/tries/$id" > "$P/notrun/$id.t" && mv "$P/notrun/$id.t" "$P/notrun/$id" ) 9> "$P/claim.lock"; say "$id NOT RUN: its box failed twice"; else giveback; fi; }
run() { b=$(cat "$S.box")
  ( cd "$I" && if [ -f "$id.cmd" ]; then tar -cf - "$id.sh" "$id.cmd"; else tar -cf - "$id.sh"; fi ) | instabox exec --stdin --timeout 300 "$b" -- 'tar -C ~/mq -xf -' >> "$L" 2>&1 || { boxfail "upload"; return; }
  mine || { say "$id is no longer mine: not run"; return; }
  j=$(instabox exec --background --json "$b" -- "sh ~/mq/item.sh $id" 2>> "$L" | jobid); [ -n "$j" ] || { boxfail "start"; return; }
  bgw instabox jobs wait "$b" "$j" --timeout "${MIN}m" --json > "$S.wait" 2>> "$L"; wr=$?
  if [ $wr = 124 ]; then instabox jobs kill "$b" "$j" > /dev/null 2>&1; boxfail "no end in $MIN min"; return; fi
  if grep -q -E '"oomKilled" *: *true' "$S.wait"; then boxfail "the job was killed by memory"; return; fi
  res=$(instabox exec --timeout 300 "$b" -- "cat ~/mq/$id.rc 2> /dev/null || :; cat ~/mq/$id.peak 2> /dev/null || :" 2>> "$L") || { boxfail "result unread"; return; }
  r=$(printf '%s\n' "$res" | sed -n 's/^RC \([0-9]*\) SECONDS [0-9]*$/\1/p'); s=$(printf '%s\n' "$res" | sed -n 's/^RC [0-9]* SECONDS \([0-9]*\)$/\1/p'); pk=$(printf '%s\n' "$res" | sed -n '/^[0-9][0-9]*$/p' | tail -n 1)
  if [ -z "$r" ]; then boxfail "the job ended with no exit (wait $wr)"; return; fi
  instabox exec --timeout 300 "$b" -- "gzip -c ~/mq/$id.log | base64" > "$S.b64" 2>> "$L" || { boxfail "log unread"; return; }
  base64 -d < "$S.b64" | gunzip > "$S.log.t" 2>> "$L" || { boxfail "log corrupt"; return; }
  instabox exec --timeout 300 "$b" -- "cat ~/mq/$id.extra 2> /dev/null || :" > "$S.x64" 2>> "$L" || { boxfail "extra unread"; return; }
  mine || { say "$id exit $r in $s s, but it is no longer mine: not written"; return; }
  mv "$S.log.t" "$(cat "$I/$id.out")" || { boxfail "log not written"; return; }
  if [ -s "$S.x64" ] && [ -n "$XDIR" ]; then mkdir -p "$XDIR" && base64 -d < "$S.x64" | tar -C "$XDIR" -xzf - 2>> "$L"; fi
  echo "box $b seconds $s peak ${pk:-?}" > "$P/where/$id"; echo "$r" > "$P/rc/$id.t.$k" && mv "$P/rc/$id.t.$k" "$P/rc/$id"; say "$id exit $r in $s s"; }
while id=$(pick); do say "claimed $id"
  while [ ! -s "$S.box" ]; do mk; m=$?; [ $m = 1 ] && { giveback; say "no more boxes"; exit 0; }; done
  run
done
[ "$keep" = 1 ] || rmbox
exit 0
