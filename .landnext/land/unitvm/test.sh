#!/bin/sh
# unitvm/test.sh (QUEUE-SCRIPTS-BUILD-ERGO-BY-THE-TREES-ONE-SCRIPT, 2026-12-22): vmrun.sh against a stub instabox (the "VM" is a folder) and a
# local bare repository in GitHub's place, and mq.sh's agreement command in a stub tree. Nothing live, nothing built. The law: bin/ergo is made
# by the scripts/build-ergo.sh of the tree judged (the stub leaves its mark), and by go build only in a tree older than that script.
H=$(cd "$(dirname "$0")" && pwd); LAND=$(dirname "$H"); STUB=$LAND/v5/fixtures; fail=0
MQ=${MQ:-$LAND/tmp-opencode/mq.sh}; [ -f "$MQ" ] || MQ=/tmp/opencode/mq.sh
ok() { echo "ok: $*"; }; no() { echo "FAIL: $*"; fail=1; }
T=$(mktemp -d /tmp/opencode/vmruntest.XXXXXX) || exit 9
case $T in /tmp/opencode/vmruntest.*) ;; *) echo "no temp folder"; exit 9;; esac
export HOME=$T/home GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t GIT_CONFIG_NOSYSTEM=1
export STUB_VM=$T/vm STUB_LANE STUB_BUILDS=$T/builds PATH="$STUB/bin:$PATH"; mkdir -p "$HOME/.local/bin" "$STUB_VM"
cat > "$HOME/.local/bin/instabox" << 'STUB'
#!/bin/sh
# stub instabox: one box, $STUB_VM/home; a background job runs at once, its output in $STUB_VM/log
c=$1; shift
case $c in
ls) printf '[{"name": "w-%s","metadata":{"lane":"%s"}}]\n' "$STUB_LANE" "$STUB_LANE" ;;
resume|auto-suspend) ;;
exec) bg=0; while [ "$1" != -- ]; do [ "$1" = --background ] && bg=1; shift; done; shift
  if [ $bg = 0 ]; then HOME=$STUB_VM/home sh -c "$*"; else HOME=$STUB_VM/home sh -c "$*" > "$STUB_VM/log" 2>&1 < /dev/null; echo "started job ab1"; fi ;;
jobs) case $1 in logs) cat "$STUB_VM/log" ;; ls) echo '{"jobs":[]}' ;; esac ;;
*) echo "stub instabox: $c" >&2; exit 2 ;;
esac
STUB
chmod +x "$HOME/.local/bin/instabox" "$STUB/bin/go" "$STUB/bin/systemd-run"
STUB_LANE=$(basename "$T" | tr . -); lane=$T/$STUB_LANE; O=$T/origin.git
git init -q --bare "$O"; git config --global url."$O".insteadOf https://github.com/cevr/ergo.git
cp -R "$STUB/repo" "$lane"; printf 'bin/\n' > "$lane/.gitignore"; git init -q "$lane"
git -C "$lane" add -A; git -C "$lane" commit -q -m base; git clone -q "$lane" "$STUB_VM/home/ergo" 2> /dev/null; git -C "$STUB_VM/home/ergo" remote set-url origin "$O"
vm() { : > "$STUB_BUILDS"; rm -f "$STUB_VM/home/ergo/bin/ergo"; ( cd "$lane/compiler" && sh "$H/vmrun.sh" "$1" ) > "$T/out" 2>&1; rc=$?; }
vm 'test -x ../bin/ergo && pwd && exit 7'
{ [ $rc = 7 ] && [ "$(cat "$STUB_BUILDS")" = "script --only-stage0" ] && grep -q '/home/ergo/compiler$' "$T/out"; } && ok "vmrun builds by the tree's script" || no "vmrun: exit $rc [$(cat "$STUB_BUILDS")] $T"
: > "$lane/NOBUILD"; vm 'exit 0'; rm "$lane/NOBUILD"
{ [ $rc != 0 ] && grep -q 'VMRUN: bin/ergo does not build' "$T/out"; } && ok "vmrun: a failed build runs no command" || no "vmrun NOBUILD: exit $rc $T"
rm "$lane/scripts/build-ergo.sh"; vm 'test -x ../bin/ergo'
{ [ $rc = 0 ] && [ "$(cat "$STUB_BUILDS")" = "go build" ]; } && ok "vmrun: a tree older than the script falls back" || no "vmrun old tree: exit $rc [$(cat "$STUB_BUILDS")] $T"
# mq.sh's agreement command, taken from the script as it is
git -C "$lane" checkout -q -- scripts; mkdir -p "$lane/compiler/nb2"; echo 'bin/ergo && echo "agree $1"' > "$lane/compiler/nb2/nb2agree.sh"; : > "$STUB_BUILDS"
a=$(sed -n 's/.*-- nice -n 19 sh -c "\(.*nb2agree.sh[^"]*\)" > \$Q.*/\1/p' "$MQ")
o=$(cd "$lane" && LD=$LAND N=7 && export LD N && sh -c "$a" 2>&1); rc=$?
{ [ -n "$a" ] && [ $rc = 0 ] && [ "$(cat "$STUB_BUILDS")" = "script --only-stage0" ] && [ "$(echo "$o" | tail -n 1)" = "agree /tmp/opencode/agree7" ]; } && ok "mq.sh's agreement run builds by the tree's script" || no "mq.sh: exit $rc [$(cat "$STUB_BUILDS")] $o"
s=/tmp/opencode/vmrun/$STUB_LANE; rm -f "$s"/*; rmdir "$s"
[ $fail = 0 ] && echo "test.sh: all green" || echo "test.sh: RED (scratch $T)"
[ $fail = 0 ]
