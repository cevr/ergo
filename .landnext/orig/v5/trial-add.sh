#!/bin/sh
# Merge accepted heads onto the rolling trial of the open group: sh trial-add.sh BRANCH=HASH ...
# A conflict in derived files alone takes ours; a source conflict is aborted and named. One run at a time (flock).
#
# The check is part of the merge. Each head is merged WITHOUT committing; if it
# brings a change to a .go file under runtime/v1 its body table is regenerated
# by the generator and added to the merge; then trial-check.sh runs on the
# uncommitted tree. The merge is kept only when its set of red checks adds none
# to the tip's set (a set that shrinks is kept: a fixing head must get in):
#   TRIAL IN <branch>                    the merge is committed as "merge: <branch>"
#   TRIAL CHECK REFUSED <branch>: adds <checks>: <first diagnostic>
#                                        the merge is aborted, the lane is as before, exit 1
# Environment (the live values are the defaults):
#   TRIAL_LANE      the lane to merge onto        (/workspaces/.work/ergo/pf-trial505)
#   TRIAL_LOCK      the one-run lock              (/tmp/opencode/trial505.lock)
#   TRIAL_REDS      "<tip hash> <set>" kept here  (/tmp/opencode/trial-reds.txt)
#   TRIAL_PUBLISH   0 skips the final fetch/push  (1)
#   TRIAL_CHECK     path of trial-check.sh; off skips it and prints TRIAL CHECK OFF once
#   TRIAL_BODY_TABLE=force reruns the body table step after the loop
export PATH="$HOME/.local/bin:$PATH"; w=$(command -v work); T=/workspaces/.work/ergo/pf-tool
export GIT_CONFIG_COUNT=3 GIT_CONFIG_KEY_0=merge.ergo-rows.driver GIT_CONFIG_VALUE_0="$w merge-file -path %P rows %O %A %B >&2" GIT_CONFIG_KEY_1=merge.ergo-lines.driver GIT_CONFIG_VALUE_1="$w merge-file -path %P lines %O %A %B >&2" GIT_CONFIG_KEY_2=merge.ergo-derived.driver GIT_CONFIG_VALUE_2="$w merge-file -path %P derived %O %A %B >&2"
L=${TRIAL_LANE:-/workspaces/.work/ergo/pf-trial505}
LOCK=${TRIAL_LOCK:-/tmp/opencode/trial505.lock}
REDS=${TRIAL_REDS:-/tmp/opencode/trial-reds.txt}
PUBLISH=${TRIAL_PUBLISH:-1}
CHECK=${TRIAL_CHECK:-$(cd "$(dirname "$0")/../v8" && pwd)/trial-check.sh}
cd "$L" || { echo "TRIAL: no lane $L"; exit 1; }
mkdir -p "$(dirname "$LOCK")" 2>/dev/null
exec 9> "$LOCK"; flock 9
[ -z "$(git status --short | grep -v '^?? bin')" ] || { echo "TRIAL: the lane is dirty"; exit 1; }
G="git -c user.name=root -c user.email=seeve.c@gmail.com"; bad=0
tmp=$(mktemp -d /tmp/opencode/trial-add.XXXXXX) || { echo "TRIAL: no temp folder"; exit 1; }
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
checkoff=0

# set_of runs trial-check.sh on the working tree and prints its red set. Its
# per-check diagnostics stay in $tmp/check.log; a check script that prints no
# reds line at all is refused as all five, its first line the diagnostic.
set_of() {
  TRIAL_CHECK_DIAGS=1 sh "$CHECK" >"$tmp/check.log" 2>&1
  if ! grep -q '^TRIAL CHECK REDS:' "$tmp/check.log"; then
    head -n 1 "$tmp/check.log" >"$tmp/check.fallback"
    printf 'compiler std ratchet hygiene authority'
    return
  fi
  sed -n 's/^TRIAL CHECK REDS: //p' "$tmp/check.log" | tail -n 1
}

diag_of() { # diag_of CHECK: its first diagnostic from the last check run, <=300 chars
  if [ -s "$tmp/check.log" ]; then
    d=$(sed -n "s/^TRIAL CHECK DIAG $1: //p" "$tmp/check.log" | head -n 1)
    [ -n "$d" ] && { printf '%s' "$d" | cut -c1-300; return; }
  fi
  d=$(head -n 1 "$tmp/check.fallback" 2>/dev/null)
  [ -n "$d" ] || d="no diagnostic"
  printf '%s' "$d" | cut -c1-300
}

# baseline prints the set of the tip at HEAD: read from $REDS when its first
# field is that tip, else measured on the clean tip (once) and written there.
baseline() {
  tip=$(git rev-parse HEAD)
  if [ -s "$REDS" ]; then
    f1=$(head -n 1 "$REDS" | cut -d' ' -f1)
    if [ "$f1" = "$tip" ]; then
      head -n 1 "$REDS" | sed -n 's/^[^ ]* //p'
      return
    fi
  fi
  s=$(set_of)
  if [ -z "$s" ]; then printf '%s\n' "$tip" >"$REDS"; else printf '%s %s\n' "$tip" "$s" >"$REDS"; fi
  printf '%s' "$s"
}

for x in "$@"; do b=${x%%=*}; h=${x##*=}
  git cat-file -e "$h^{commit}" 2>/dev/null || git fetch -q /home/exedev/Developer/personal/ergo "$h" 2>/dev/null || { echo "TRIAL: cannot fetch $b $h"; bad=1; continue; }
  if git merge-base --is-ancestor "$h" HEAD; then echo "TRIAL: already in: $b"; continue; fi
  base=""
  if [ "$CHECK" != off ]; then base=$(baseline); fi
  # the merge, not yet committed: a clean merge stages it, a conflict waits below
  if $G merge -q --no-ff --no-commit "$h" >/dev/null 2>&1; then
    ours=""
  else
    u=$(git diff --name-only --diff-filter=U)
    [ -n "$u" ] || { echo "TRIAL MERGE FAILED with no conflicted file: $b"; git merge --abort 2>/dev/null; bad=1; continue; }
    src=""; for f in $u; do sh $T/scripts/land/land.sh derived "$f" >/dev/null 2>&1 || src="$src $f"; done
    if [ -n "$src" ]; then echo "TRIAL SOURCE CONFLICT $b:$src"; git merge --abort 2>/dev/null; bad=1; continue; fi
    if git checkout --ours -- $u && git add -- $u; then ours=" (derived only, ours)"; else echo "TRIAL COULD NOT KEEP OURS: $b"; git merge --abort 2>/dev/null; bad=1; continue; fi
  fi
  # the body table, inside the merge: a runtime/v1 Go file the merge brings
  # means the derived table is stale until its own generator rewrites it
  if git diff --cached --name-only -- runtime/v1 | grep -q '\.go$'; then
    if ! ( . .git/lane.env 2>/dev/null; unset GOMEMLIMIT GOFLAGS; GOMAXPROCS=8 timeout 600 go test -count=1 ./runtime/v1 -run '^TestBodyTableIsCurrent$' -update-bodies >/dev/null 2>&1 ); then
      echo "TRIAL BODY TABLE FAILED $b"; git merge --abort 2>/dev/null; bad=1; continue
    fi
    if [ -n "$(git status --porcelain -- runtime/v1/files_gen.go)" ]; then git add -- runtime/v1/files_gen.go; fi
  fi
  # the prebuilt runtime tables, inside the merge (the root, 2026-12-13: stale twice
  # after merges, a5acc19f95 and c0883675f3): two heads that each regenerate the
  # table at their own base leave it stale once merged, since ours is kept
  if git diff --cached --name-only -- compiler/nativert | grep -q -E '\.(c|h)$|prebuilt_'; then
    if ! ( . .git/lane.env 2>/dev/null; unset GOMEMLIMIT GOFLAGS; GOMAXPROCS=8 timeout 600 go run ./scripts/nativert-prebuilt >/dev/null 2>&1 ); then
      echo "TRIAL PREBUILT TABLE FAILED $b"; git merge --abort 2>/dev/null; git checkout -- compiler/nativert 2>/dev/null; bad=1; continue
    fi
    git add -- compiler/nativert/prebuilt_linux_amd64.ergo 2>/dev/null; git add -- compiler/nativert/prebuilt_linux_arm64.ergo 2>/dev/null
  fi
  if [ "$CHECK" = off ]; then
    [ "$checkoff" = 1 ] || { echo "TRIAL CHECK OFF"; checkoff=1; }
    if $G commit -q -m "merge: $b"; then echo "TRIAL IN $b$ours"; else echo "TRIAL COULD NOT COMMIT: $b"; git merge --abort 2>/dev/null; bad=1; fi
    continue
  fi
  merged=$(set_of)
  adds=""
  for c in compiler std ratchet hygiene authority; do
    case " $merged " in *" $c "*) case " $base " in *" $c "*) ;; *) adds="$adds $c";; esac;; esac
  done
  adds=${adds# }
  if [ -n "$adds" ]; then
    d=$(diag_of "${adds%% *}")
    if ! git merge --abort 2>/dev/null; then echo "TRIAL: could not abort the refused merge $b"; fi
    echo "TRIAL CHECK REFUSED $b: adds $adds: $d"
    bad=1
    continue
  fi
  if $G commit -q -m "merge: $b"; then
    tip=$(git rev-parse HEAD)
    if [ -z "$merged" ]; then printf '%s\n' "$tip" >"$REDS"; else printf '%s %s\n' "$tip" "$merged" >"$REDS"; fi
    echo "TRIAL IN $b$ours"
  else
    echo "TRIAL COULD NOT COMMIT: $b"; git merge --abort 2>/dev/null; bad=1
  fi
done
# a law with no Go runner has no line (STD-LAW-LEDGER-LISTS-ONLY-LAWS-A-GO-TEST-RUNS): a head made before that rule may bring "none" lines; they are swept here
if [ -z "$(git status --short | grep -v '^?? bin')" ] && grep -q -P '\tnone$' internal/lawledger/testdata/runners.txt 2>/dev/null && grep -q 'none. is no runner' docs/spec/stdlib.md; then sed -i -E '/\tnone$/d' internal/lawledger/testdata/runners.txt && $G commit -q -m "chore(lawledger): a law with no Go runner has no line (swept at the trial)" -- internal/lawledger/testdata/runners.txt && echo "TRIAL SWEPT none lines"; fi
# a line the Mac's sql merge round brought back (7d2ffd766c) and every head that merged it carries: the law is a test since main 511
if [ -z "$(git status --short | grep -v '^?? bin')" ] && grep -q -P '^ui SessionCrashFollowsTheEnd\tTestUIHostModel$' internal/lawledger/testdata/runners.txt 2>/dev/null && grep -q '^test SessionCrashFollowsTheEnd' std/ui/session.ergo; then sed -i -E '/^ui SessionCrashFollowsTheEnd\tTestUIHostModel$/d' internal/lawledger/testdata/runners.txt && $G commit -q -m "fix(lawledger): drop the line of ui SessionCrashFollowsTheEnd again (a test since main 511)" -- internal/lawledger/testdata/runners.txt && echo "TRIAL SWEPT the SessionCrash line"; fi
# the body table now moves inside the merge (above); TRIAL_BODY_TABLE=force reruns it here as a step of its own, as the live script did on request
if [ -z "$(git status --short | grep -v '^?? bin')" ] && [ "${TRIAL_BODY_TABLE:-}" = force ]; then ( . .git/lane.env 2>/dev/null; unset GOMEMLIMIT GOFLAGS; GOMAXPROCS=8 timeout 600 go test -count=1 ./runtime/v1 -run '^TestBodyTableIsCurrent$' -update-bodies >/dev/null 2>&1 ); if [ -n "$(git status --short -- runtime/v1/files_gen.go)" ]; then $G commit -q -m "chore(runtime/v1): rewrite the body table on the trial (a derived conflict kept ours)" -- runtime/v1/files_gen.go && echo "TRIAL BODY TABLE rewritten"; fi; [ -z "$(git status --short | grep -v '^?? bin')" ] || { echo "TRIAL: the body table step left the lane dirty: $(git status --short | grep -v '^?? bin' | head -n 2 | tr '\n' ' ')"; git checkout -- . 2>/dev/null; }; fi
echo "trial tip $(git rev-parse --short=10 HEAD) heads $(git rev-list --first-parent --count 25ba5e4155fb640057ede2af9d0c4fbf18d6aec5..HEAD)"
# publish the tip so a worker on another host can merge it (a merge round): origin wf10-keep/trial; a failed push is not the merge's failure
if [ "$PUBLISH" != 0 ]; then t=$(git rev-parse HEAD); ( cd /home/exedev/Developer/personal/ergo && git fetch -q "$L" "+$t:refs/heads/wf10-check/trial-tip" && git push -q origin "$t:refs/heads/wf10-keep/trial" ) >/dev/null 2>&1 & fi   # in the background: the push took the merge past the caller's 10 s
exit $bad
