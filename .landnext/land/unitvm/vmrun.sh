#!/bin/sh
# vmrun.sh [-t MINUTES] 'COMMAND' | -f COMMAND-FILE (a file of shell, for a command with quotes in it: your done.cmd as it is): run COMMAND for THIS lane in the lane's own instabox VM, not on hel
# (the owner, 2026-12-18: "there should be little to no load in this box at all"). Run it from inside the lane,
# in the directory the command should run in. It: (1) makes the lane's VM on first use (8 vCPU, 16 GB, the newest
# ready ergo-main snapshot, deleted by instabox 12 h after it was MADE: see the guard before the create); (2) carries the lane's tree AS IT IS, uncommitted and
# untracked files included (bin/ left out), to the VM by one commit on GitHub ref hel/vm/<lane>; (3) rebuilds
# bin/ergo there (stage 0; cached; by the tree's own scripts/build-ergo.sh, see ../build-tree-ergo.sh); bin/ergo-self is NOT rebuilt: build it in COMMAND when you need it;
# (4) runs COMMAND in the same directory of the tree, with any "systemd-run … nice -n 19" and waitload prefix
# removed (the VM is the scope); (5) prints the output's last 300 lines and exits with COMMAND's exit code;
# (6) brings back, as a patch applied to the lane, whatever COMMAND changed in the tree (a formatter, a generator), of any size.
# Every fetch and push to GitHub is tried up to five or six times, 20 s apart (12-18 20:0xZ: GitHub answered git with 502/503 from the boxes and from hel).
# A file COMMAND writes outside the tree stays in the VM: print what you need. One command at a time per lane.
export PATH=$HOME/.local/bin:$PATH
mins=60; [ "$1" = "-t" ] && { mins=$2; shift 2; }
if [ "$1" = "-f" ]; then [ -s "$2" ] || { echo "vmrun: no command file $2"; exit 2; }; cmd=$(cat "$2"); else cmd=$1; fi
[ -n "$cmd" ] || { echo "usage: vmrun.sh [-t MINUTES] 'COMMAND' | vmrun.sh [-t MINUTES] -f COMMAND-FILE"; exit 2; }
BT=$(cd "$(dirname "$0")/.." && pwd)/build-tree-ergo.sh; [ -s "$BT" ] || { echo "vmrun: no $BT"; exit 2; }
top=$(git rev-parse --show-toplevel 2>/dev/null) || { echo "vmrun: not inside a lane"; exit 2; }
rel=$(git rev-parse --show-prefix); name=$(basename "$top"); box=w-$(printf %s "$name" | cut -c1-48 | sed 's/-*$//')
# (12-20, a worker's find) two lanes whose names share their first 48 characters shared ONE VM (the lock is per lane): a name longer than 48
# gets its own box name, 39 characters and 8 of its SHA-1, unless the box of the old rule exists and its metadata says it is THIS lane's (kept warm until it expires).
if [ ${#name} -gt 48 ]; then own=$(instabox ls --json 2>/dev/null | jq -r --arg n "$box" '(if type=="array" then . else (.items // []) end)[] | select(.name==$n) | (.metadata.lane // "")' 2>/dev/null | head -n 1); [ "$own" = "$name" ] || box=w-$(printf %s "$name" | cut -c1-39 | sed 's/-*$//')-$(printf %s "$name" | sha1sum | cut -c1-8); fi
S=/tmp/opencode/vmrun/$name; mkdir -p "$S"
exec 9> "$S/lock"; flock 9
gh=https://github.com/cevr/ergo.git
t=$(mktemp "$S/index.XXXXXX"); cp "$(git rev-parse --git-path index)" "$t"
( cd "$top" && GIT_INDEX_FILE=$t git add -A 2> "$S/add.err" ) || { rm -f "$t"; echo "vmrun: could not stage the tree"; exit 2; }
tree=$(GIT_INDEX_FILE=$t git write-tree); rm -f "$t"
c=$(git commit-tree "$tree" -p HEAD -m "vmrun: $name as it is") || { echo "vmrun: no commit"; exit 2; }
pk=0; for try in 1 2 3 4 5; do timeout 300 git push -q -f $gh "$c:refs/heads/hel/vm/$name" 2> "$S/push.err" && { pk=1; break; }; sleep 20; done; [ $pk = 1 ] || { echo "vmrun: the tree did not reach GitHub: $(tail -n 2 "$S/push.err" | tr '\n' ' ')"; exit 2; }
# (12-21, a worker's run lost at minute 147) instabox deletes a VM 12 h after it was MADE, whatever its state: a VM whose life ends before this
# command's bound is removed and made again here, never used (its caches are cold: say so).
da=$(instabox ls --json 2>/dev/null | jq -r --arg n "$box" '(if type=="array" then . else (.items // []) end)[] | select(.name==$n) | (.deleteAt // "")' 2>/dev/null | head -n 1)
if [ -n "$da" ]; then lf=$(( $(date -u -d "$da" +%s 2>/dev/null || echo 0) - $(date -u +%s) )); if [ "$lf" -lt $(( (mins + 20) * 60 )) ]; then echo "vmrun: this lane's VM would be deleted in $((lf / 60)) min, before this command's bound ($mins min): a new VM is made first (its caches are cold)"; instabox rm "$box" --yes > "$S/rm-expiring.out" 2>&1; w=0; while [ $w -lt 30 ] && instabox ls --json 2>/dev/null | grep -q "\"name\": *\"$box\""; do sleep 10; w=$((w + 1)); done; fi; fi
if ! instabox ls --json 2>/dev/null | grep -q "\"name\": *\"$box\""; then
  snap=$(instabox snapshot ls --json 2>/dev/null | jq -r '(if type=="array" then . else .items end)[] | select(.name|test("^ergo-main-")) | select((.status//.state//"ready")=="ready") | [.createdAt,.name] | @tsv' | sort | tail -1 | cut -f2)
  instabox create --name "$box" --snapshot "$snap" --vcpus 8 --mem-mib 16384 --auto-suspend 5m --secrets GH_TOKEN --delete-after 12h --meta "lane=$name" > "$S/create.out" 2>&1 || { echo "vmrun: no VM: $(tail -n 2 "$S/create.out" | tr '\n' ' ' | cut -c1-300)"; exit 2; }
else
  # (12-19, the cost read) a lane's VM pauses after 10 idle minutes: resume a paused one before the upload; both calls are harmless on a running box
  instabox resume "$box" > "$S/resume.out" 2>&1; instabox auto-suspend "$box" 10m > /dev/null 2>&1
fi
{ echo 'mkdir -p /tmp/opencode; cd ~/ergo || exit 97'
  echo "fk=0; for try in 1 2 3 4 5 6; do git fetch -q origin +refs/heads/hel/vm/$name 2> ~/fetch.err && { fk=1; break; }; sleep 20; done; [ \$fk = 1 ] && git checkout -q -f --detach FETCH_HEAD && git clean -q -fd -e bin || { echo VMRUN-SYNC-FAILED; tail -n 3 ~/fetch.err; exit 97; }"
  echo '[ "$(git rev-parse HEAD)" = "'"$c"'" ] || { echo VMRUN-SYNC-FAILED: wrong commit; exit 97; }'
  echo 'fr=$(df -Pm "$HOME" | awk "NR==2{print \$4}"); if [ "${fr:-0}" -lt 12000 ]; then go clean -cache > /dev/null 2>&1; rm -rf "${XDG_CACHE_HOME:-$HOME/.cache}/ergo/staging" /data/home/.cache/ergo/staging 2> /dev/null; echo "VMRUN-DISK free ${fr} MB before the command: the Go build cache was cleaned: free $(df -Pm "$HOME" | awk "NR==2{print \$4}") MB"; fi'
  echo "cat > ~/build-tree-ergo.sh << 'VMRUN-BT'"; cat "$BT"; echo VMRUN-BT
  echo 'sh ~/build-tree-ergo.sh --only-stage0 > ~/stage0.log 2>&1 || { echo "VMRUN: bin/ergo does not build"; tail -n 20 ~/stage0.log; exit 96; }'
  echo "cd ~/ergo/$rel || exit 97"
  printf '%s\n' "$cmd" | sed -E 's/SLOTS="[0-9 ]*" sh \/tmp\/opencode\/waitload[0-9]*\.sh //g; s/systemd-run --user --scope -q (-p [A-Za-z]+=[0-9A-Za-z]+ )*(-E [A-Z_]+=[0-9]+ )*-- (nice -n [0-9]+ )?//g' > "$S/cmd.txt"
  echo 'sh ~/vmcmd.sh; rc=$?'
  echo 'cd ~/ergo && git add -A 2>/dev/null; if git diff --cached --quiet HEAD; then echo "VMRUN-BACK none"; else bt=$(git write-tree) && bc=$(git -c user.name=vmrun -c user.email=vmrun@ergo.invalid commit-tree "$bt" -p HEAD -m "vmrun: what the command changed") && { bk=0; for try in 1 2 3 4 5; do git push -q -f origin "$bc:refs/heads/hel/vmback/'"$name"'" 2> ~/push.err && { bk=1; break; }; sleep 20; done; [ $bk = 1 ]; } && echo "VMRUN-BACK $bc" || { echo "VMRUN-BACK failed"; tail -n 2 ~/push.err; }; fi; git reset -q'
  echo 'echo "VMRUN-EXIT $rc"'
} > "$S/run.sh"
instabox exec --stdin --timeout 60 "$box" -- 'cat > ~/vmcmd.sh' < "$S/cmd.txt" > "$S/up.out" 2>&1 && instabox exec --stdin --timeout 60 "$box" -- 'cat > ~/vmrun.sh' < "$S/run.sh" >> "$S/up.out" 2>&1 || { echo "vmrun: the VM did not take the command: $(tail -n 2 "$S/up.out" | tr '\n' ' ' | cut -c1-300)"; exit 2; }
j=""; for try in 1 2 3; do instabox exec --background "$box" -- 'sh $HOME/vmrun.sh' > "$S/start.out" 2>&1; j=$(sed -n 's/.*started job \([0-9a-f]*\).*/\1/p' "$S/start.out"); [ -n "$j" ] && break; sleep $((try * 5)); done; [ -n "$j" ] || { echo "vmrun: the command did not start (3 tries): $(tail -n 2 "$S/start.out" | tr '\n' ' ' | cut -c1-300)"; exit 2; }
# (12-21, a sweep slice read as "lost" at minute 63 while its job ran on for three hours) a wait that ends with no exit line while the job still
# runs was a lost poll, not the end: wait again, until the bound. last.log is emptied first: an old run's exit line must never end this one.
: > "$S/last.log"; dl=$(( $(date +%s) + mins * 60 )); w=0
while :; do
  left=$(( (dl - $(date +%s)) / 60 )); [ "$left" -lt 1 ] && break
  instabox jobs wait "$box" "$j" --timeout "${left}m" > /dev/null 2>&1; w=$?
  instabox jobs logs "$box" "$j" > "$S/last.log.new" 2>&1 && mv "$S/last.log.new" "$S/last.log"
  grep -aq '^VMRUN-EXIT ' "$S/last.log" && break
  st=$(instabox jobs ls "$box" 2>/dev/null | jq -r --arg j "$j" '.jobs[]? | select(.jobId==$j) | .status' 2>/dev/null | head -n 1)
  if [ "$st" != running ]; then sleep 30; st=$(instabox jobs ls "$box" 2>/dev/null | jq -r --arg j "$j" '.jobs[]? | select(.jobId==$j) | .status' 2>/dev/null | head -n 1); [ "$st" = running ] || { instabox jobs logs "$box" "$j" > "$S/last.log.new" 2>&1 && mv "$S/last.log.new" "$S/last.log"; break; }; fi
  echo "vmrun: the wait ended (exit $w) with the job still running: waiting again ($left min left)" >&2; sleep 20
done
tail -n 300 "$S/last.log"
rc=$(grep -a '^VMRUN-EXIT ' "$S/last.log" | tail -n 1 | cut -d' ' -f2)
[ -n "$rc" ] || { echo "vmrun: no exit line (wait $w): the command ran past $mins minutes or the VM was lost; -t MINUTES gives it longer"; exit 124; }
# what the command changed comes back as a commit on GitHub ref hel/vmback/<lane>, not through exec's output (cut at 1 MiB: 12-18, a regenerated prebuilt table)
bk=$(grep -a '^VMRUN-BACK ' "$S/last.log" | tail -n 1 | cut -d' ' -f2); : > "$S/back.patch"
case "$bk" in none|"") ;; failed) echo "vmrun: the command changed the tree but the change did NOT come back (the VM's push failed): $(grep -a -A 2 '^VMRUN-BACK failed' "$S/last.log" | tail -n 2 | tr '\n' ' ' | cut -c1-240)";; *) fb=0; for try in 1 2 3 4 5; do timeout 300 git fetch -q $gh "refs/heads/hel/vmback/$name" 2> "$S/back.err" && { fb=1; break; }; sleep 20; done; if [ $fb = 1 ] && [ "$(git rev-parse FETCH_HEAD)" = "$bk" ]; then git diff --binary "$c" "$bk" > "$S/back.patch"; else echo "vmrun: the command changed the tree but the change did NOT come back (the fetch of hel/vmback/$name failed): $(tail -n 1 "$S/back.err" | cut -c1-200)"; fi;; esac
if [ -s "$S/back.patch" ]; then ( cd "$top" && git apply --binary --whitespace=nowarn "$S/back.patch" ) && echo "vmrun: the command changed $(grep -c '^diff --git' "$S/back.patch") file(s) in the tree; the change is applied to your lane" || echo "vmrun: the command changed the tree but its patch did not apply here: $S/back.patch"; fi
exit "$rc"
