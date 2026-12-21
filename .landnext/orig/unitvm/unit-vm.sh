#!/bin/sh
# unit-vm.sh ID HASH [MINUTES]: verify ONE accepted unit head alone in its own VM (the owner, 2026-12-18:
# "they should all just be verified in their own vm quickly"; no batches). The VM (8 vCPU, 16 GB, the newest ready
# ergo-main snapshot) checks the head out, builds, and runs the unit's Done and each accept line; a line that
# fails is rerun at the unit's base in the same VM. One verdict line goes to mq/results.txt:
#   UNITVM <ID> <head10> VERIFIED (n lines, s seconds)
#   UNITVM <ID> <head10> RED ITS OWN: line i exit r :: <last line>   (green at its base, red at its head)
#   UNITVM <ID> <head10> VERIFIED BUT FOR THE BASE: line i (an ACCEPT line red at base and head alike; a Done red at the head is always RED ITS OWN)
#   UNITVM <ID> <head10> NOT RUN: <why>
# Logs: /tmp/opencode/unitvm/<ID>-<head10>/. Nothing but git and instabox runs on hel.
export PATH=$HOME/.local/bin:$PATH
ID=$1; HD=$2; mins=${3:-150}; S10=$(echo "$HD" | cut -c1-10)
U=/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/units/$ID; HUB=/home/exedev/Developer/personal/ergo
O=/tmp/opencode/unitvm/$ID-$S10; mkdir -p "$O"; R=/tmp/opencode/mq/results.txt; gh=https://github.com/cevr/ergo.git
say() { echo "$(date -u +%H:%MZ) UNITVM $ID $S10 $*" | cut -c1-600 | tee -a $R; }
[ -s "$U/done.cmd" ] || { say "NOT RUN: the unit has no done.cmd"; exit 2; }
base=$(python3 -c "import json;print(json.load(open('$U/unit.json')).get('base',''))" 2>/dev/null)
git -C $HUB cat-file -e "$HD^{commit}" 2>/dev/null || { say "NOT RUN: the head is not in the hub"; exit 2; }
[ -n "$base" ] && git -C $HUB cat-file -e "$base^{commit}" 2>/dev/null || base=$(git -C $HUB merge-base "$HD" refs/heads/main)
for h in $HD $base; do s=$(echo $h | cut -c1-10); git ls-remote $gh refs/heads/hel/box-base-$s 2>/dev/null | grep -q "^$h" || timeout 300 git -C $HUB push -q $gh $h:refs/heads/hel/box-base-$s 2> "$O/push.err" || { say "NOT RUN: $s did not reach GitHub"; exit 2; }; done
# a Done of more than one line (a heredoc) is ONE command: it goes to the VM as a file and runs as "sh <file>" (12-20: the method-value head was called RED for "import: not found", each line of its python run as a shell line)
SEDL='s/SLOTS="[0-9 ]*" sh \/tmp\/opencode\/waitload[0-9]*\.sh //g; s/systemd-run --user --scope -q (-p [A-Za-z]+=[0-9A-Za-z]+ )*(-E [A-Z_]+=[0-9]+ )*-- (nice -n [0-9]+ )?//g'
if [ "$(grep -c . "$U/done.cmd")" -gt 1 ]; then sed -E "$SEDL" "$U/done.cmd" > "$O/done-multi.sh"; { echo "sh $O/done-multi.sh"; [ -s "$U/accept.lines" ] && cat "$U/accept.lines"; } | grep -v '^[[:space:]]*$' | sed -E "$SEDL" > "$O/lines.txt"; ndm=1; else { cat "$U/done.cmd"; echo; [ -s "$U/accept.lines" ] && cat "$U/accept.lines"; } | grep -v '^[[:space:]]*$' | sed -E "$SEDL" > "$O/lines.txt"; ndm=$(grep -c . "$U/done.cmd"); fi
n=$(grep -c . "$O/lines.txt"); nd=$ndm
# files of hel a line names (a Done's helper script, a names file) go to the VM at the same path; a script brings its folder (5 MB at most)
: > "$O/hel-files.txt"
grep -a -o -E '(/home/exedev/Developer/personal/ergo/tmp|/tmp/opencode)/[A-Za-z0-9._/+@%=,:~-]+' "$O/lines.txt" | sort -u | while read -r p; do
  [ -f "$p" ] || continue; echo "$p" >> "$O/hel-files.txt"
  case "$p" in /home/exedev/*.sh|/home/exedev/*.py) d=$(dirname "$p"); [ "$(du -sm "$d" | cut -f1)" -le 5 ] && find "$d" -maxdepth 2 -type f >> "$O/hel-files.txt";; esac
done
# a line that runs the landing scripts needs hel's two tools (orchestrate, work): they go to the VM at their own path (the root, 12-18: LANDING-CHECK's Done was "orchestrate: not found")
grep -a -q -E 'scripts/land/[a-z-]+\.sh|scripts/gate\.sh --merge' "$O/lines.txt" && for p in /home/exedev/.local/bin/orchestrate /home/exedev/.local/bin/work; do [ -f "$p" ] && echo "$p" >> "$O/hel-files.txt"; done
sort -u -o "$O/hel-files.txt" "$O/hel-files.txt"; rm -f "$O/hel-files.tar"; [ -s "$O/hel-files.txt" ] && tar -cPf "$O/hel-files.tar" -T "$O/hel-files.txt" 2> "$O/tar.err"
cat > "$O/run.sh" <<EOF
mkdir -p /tmp/opencode; cd ~/ergo || exit 97
export PATH=/home/exedev/.local/bin:\$PATH
if [ -s ~/hel-files.tar ]; then sudo -n mkdir -p /home/exedev && sudo -n chown "\$(id -u)" /home/exedev && tar -xPf ~/hel-files.tar || { echo "VM-NOFILES the files of hel did not unpack"; echo "UNITVM-END"; exit 0; }; fi
at() { n=0; until git fetch -q origin "\$1" 2> ~/fetch.err; do n=\$((n+1)); [ \$n -ge 3 ] && return 9; sleep 10; done; git checkout -q -f --detach FETCH_HEAD && git clean -q -fd -e bin && sh scripts/build-ergo.sh > ~/build-\$2.log 2>&1; }
runl() { i=0; while IFS= read -r line; do i=\$((i+1)); if [ "\$1" = base ] && ! grep -q "^\$i \$" ~/redlines.txt; then continue; fi; s=\$(date +%s); ( cd ~/ergo && sh -c "\$line" ) > ~/\$1-\$i.log 2>&1 < /dev/null; rc=\$?; echo "LINE \$i \$1 exit \$rc seconds \$(( \$(date +%s) - s )) :: \$(grep -a . ~/\$1-\$i.log | tail -n 1 | cut -c1-200)"; [ \$rc -eq 0 ] || [ "\$1" = base ] || echo "\$i " >> ~/redlines.txt; git -C ~/ergo checkout -q -f -- . 2>/dev/null; done < ~/lines.txt; }
: > ~/redlines.txt; t0=\$(date +%s)
at $HD head || { if [ -f ~/build-head.log ]; then echo "VM-FAIL the head does not build"; tail -n 8 ~/build-head.log | cut -c1-300; else echo "VM-NOFETCH \$(tail -n 1 ~/fetch.err 2>/dev/null | cut -c1-200)"; fi; echo "UNITVM-END"; exit 0; }
runl head
if [ -s ~/redlines.txt ]; then at $base base || { echo "BASE-FAIL the base does not build"; echo "UNITVM-END"; exit 0; }; runl base; fi
echo "TOTAL seconds \$(( \$(date +%s) - t0 ))"; echo "UNITVM-END"
EOF
# (12-20 13:0xZ) STALE TAILS: a second run in the same folder kept the first run's head-N.tail; the disk-filled grep below then read the OLD tail and said "NOT RUN" for a run whose dry.sh passed all 43 cases (the ratchet head, third run).
rm -f "$O"/head-*.tail "$O"/base-*.tail "$O"/run.log
box=v-$(echo "$ID" | tr A-Z a-z | cut -c1-40 | sed 's/-*$//')-$(echo $S10 | cut -c1-6)
snap=$(instabox snapshot ls --json 2>/dev/null | jq -r '(if type=="array" then . else .items end)[] | select(.name|test("^ergo-main-")) | select((.status//.state//"ready")=="ready") | [.createdAt,.name] | @tsv' | sort | tail -1 | cut -f2)
instabox create --name "$box" --snapshot "$snap" --vcpus 8 --mem-mib 16384 --secrets GH_TOKEN --delete-after 6h --meta "verify=$ID" > "$O/create.out" 2>&1 || { say "NOT RUN: no VM: $(tail -n 2 "$O/create.out" | tr '\n' ' ' | cut -c1-200)"; exit 2; }
# (12-20) scripts/land/dry.sh checks the trial out once per case: the snapshot's disk fills; grow it first (three tries, as box-row-any.sh). 12-20 12:4xZ: the verify VM is 90 GB already and dry.sh filled it at case 37 of 43 (it keeps every case's scratch): 250.
# (12-20 18:0xZ) the fixpoint line (nb2fixpoint.sh: three stages, each with its own cache and toolchain) fills the 90 GB disk after seven lines: grow for it too.
# (12-20 19:3xZ) "ergo test --fresh ./cmd/ergo" (196 tests, each building images) fills the 90 GB disk in ONE head run: the base's go build then ends "no space left" (the second-tier head 89cbe62668): grow for it too.
if grep -q -e 'scripts/land/dry.sh' -e 'nb2fixpoint.sh' -e 'test --fresh[^&|;]* \./cmd/ergo' "$O/lines.txt"; then for i in 1 2 3; do instabox resize "$box" --disk 250 > "$O/resize.out" 2>&1 && break; sleep 25; done; fi
instabox exec --stdin --timeout 60 "$box" -- 'cat > ~/lines.txt' < "$O/lines.txt" > "$O/up.out" 2>&1 && instabox exec --stdin --timeout 60 "$box" -- 'cat > ~/run.sh' < "$O/run.sh" >> "$O/up.out" 2>&1 || { instabox rm "$box" --yes > /dev/null 2>&1; say "NOT RUN: the VM did not take the lines"; exit 2; }
if [ -s "$O/hel-files.tar" ]; then instabox exec --stdin --timeout 180 "$box" -- 'cat > ~/hel-files.tar' < "$O/hel-files.tar" >> "$O/up.out" 2>&1 || { instabox rm "$box" --yes > /dev/null 2>&1; say "NOT RUN: the VM did not take the files of hel"; exit 2; }; fi
j=$(instabox exec --background "$box" -- 'sh $HOME/run.sh' 2>&1 | sed -n 's/.*started job \([0-9a-f]*\).*/\1/p'); [ -n "$j" ] || { instabox rm "$box" --yes > /dev/null 2>&1; say "NOT RUN: the run did not start"; exit 2; }
# (12-21 08:0xZ) "jobs wait" polls by short exec calls and exits 1 when ONE poll fails (the supervise head e2035e24ed: wait 1 after 47 of 150 minutes, in its fixpoint line; the VM was then removed with the run alive): wait again while "jobs ls" says running or cannot say, inside the same bound.
tE=$(( $(date +%s) + mins * 60 )); while :; do rem=$(( (tE - $(date +%s)) / 60 + 1 )); instabox jobs wait "$box" "$j" --timeout "${rem}m" > /dev/null 2>&1; w=$?; [ $w -eq 0 ] && break; [ $w -eq 124 ] && break; [ "$(date +%s)" -ge "$tE" ] && break; st=$(instabox jobs ls "$box" 2>/dev/null | grep -a -F "$j"); [ -n "$st" ] && ! echo "$st" | grep -a -q running && break; sleep 30; done
instabox jobs logs "$box" "$j" > "$O/run.log" 2>&1
for i in $(grep -a -E '^LINE [0-9]+ head exit [1-9]' "$O/run.log" | cut -d' ' -f2); do for k in head base; do instabox exec --timeout 60 "$box" -- "{ grep -a -E '^(not ok|FAIL|--- FAIL|panic:|fatal error)' ~/$k-$i.log | head -n 40; echo '== tail'; tail -n 60 ~/$k-$i.log; } 2>/dev/null | cut -c1-400" > "$O/$k-$i.tail" 2>/dev/null; done; done
instabox rm "$box" --yes > /dev/null 2>&1
grep -a -q '^UNITVM-END' "$O/run.log" || { say "NOT RUN: no end line after $mins minutes (wait $w); log $O/run.log"; exit 2; }
grep -a -q '^VM-NOFETCH' "$O/run.log" && { say "NOT RUN: the VM could not fetch or check out the head (3 tries) :: $(grep -a '^VM-NOFETCH' "$O/run.log" | head -n 1 | cut -c1-200)"; exit 2; }
grep -a -q '^VM-NOFILES' "$O/run.log" && { say "NOT RUN: the files of hel did not unpack in the VM (sudo?); log $O/run.log"; exit 2; }
# (12-20) a VM whose disk filled judged nothing: the ratchet head's dry.sh filled /data at case 37 and lines 4 and 5 then failed at head and base alike ("verified but for the base" was wrong).
f=$(grep -a -l -i -E 'no space left on device|out of diskspace' "$O"/head-*.tail "$O"/base-*.tail 2>/dev/null | head -n 1); [ -z "$f" ] || { say "NOT RUN: the VM's disk filled ($(basename "$f")); a line that needs more than the snapshot's disk gets the resize (lines.txt names scripts/land/dry.sh); log $O/run.log"; exit 2; }
for i in $(grep -a -E '^LINE [0-9]+ head exit [1-9]' "$O/run.log" | cut -d' ' -f2); do l=$(cat "$O/head-$i.tail" 2>/dev/null | grep -a -E '(No such file or directory|cannot open|not found)' | grep -a -E '/home/exedev|/tmp/opencode|/workspaces' | head -n 1 | cut -c1-200); [ -z "$l" ] || { say "NOT RUN: line $i names a file of hel the VM lacks :: $l"; exit 2; }; done
grep -a -q '^VM-FAIL' "$O/run.log" && { say "RED ITS OWN: the head does not build :: $(grep -a -A 3 '^VM-FAIL' "$O/run.log" | tail -n 1 | cut -c1-200)"; exit 1; }
tot=$(grep -a '^TOTAL' "$O/run.log" | cut -d' ' -f3); own=""; bas=""; unj=""; basefail=$(grep -a -c '^BASE-FAIL' "$O/run.log")
# (12-20, own-scripts 2) BY NAMES, NOT EXIT CODES: an accept line red at head and base alike is the base's only if the head fails no NAME the base does not; a base that does not build judges nothing.
names() { sed '/^== tail/q' "$1" 2>/dev/null | grep -a -E '^(not ok|FAIL|--- FAIL)' | sed -E 's/^(not ok [0-9]+ (- )?|--- FAIL: |FAIL[[:space:]]+(law |test )?)//; s/[[:space:](:].*//' | grep -v '^$' | LC_ALL=C sort -u; }
for i in $(grep -a -E '^LINE [0-9]+ head exit [1-9]' "$O/run.log" | cut -d' ' -f2); do
  hx=$(grep -a -E "^LINE $i head " "$O/run.log" | cut -d' ' -f5); last=$(grep -a -E "^LINE $i head " "$O/run.log" | sed 's/.*:: //' | cut -c1-160)
  if [ "$i" -le "$nd" ]; then own="$own THE DONE, line $i exit $hx :: $last;"
  elif [ "$basefail" != 0 ]; then unj="$unj line $i;"
  elif grep -a -q -E "^LINE $i base exit 0 " "$O/run.log"; then own="$own line $i exit $hx :: $last;"
  else names "$O/head-$i.tail" > "$O/h-$i.names"; names "$O/base-$i.tail" > "$O/b-$i.names"; new=$(LC_ALL=C comm -23 "$O/h-$i.names" "$O/b-$i.names" | tr '\n' ' ' | cut -c1-200)
    if [ -n "$new" ]; then own="$own line $i NEW NAMES AT THE HEAD (its base is red too): $new;"; else bas="$bas line $i$( [ -s "$O/h-$i.names" ] || echo ' (no names read: by exit code)');"; fi
  fi; done
if [ -n "$own" ]; then say "RED ITS OWN:$own$( [ -n "$bas" ] && echo " (also red at its base:$bas)")$( [ -n "$unj" ] && echo " (UNJUDGED, the base does not build:$unj)") logs $O"; exit 1; fi
if [ -n "$unj" ]; then say "BASE NOT BUILT:$unj UNJUDGED (red at the head; the base does not build, so nothing says whose) logs $O"; exit 0; fi
if [ -n "$bas" ]; then say "VERIFIED BUT FOR THE BASE:$bas ($n lines, $tot seconds) logs $O"; exit 0; fi
say "VERIFIED ($n lines, $tot seconds)"; exit 0
