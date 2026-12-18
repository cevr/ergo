set -u
root=$(pwd)
git log --oneline -3 | cat
b=$(mktemp -d /tmp/capt-base.XXXXXX)
git archive a31ed4e07fc09fd48ece36e6baae9c87a5f21157 | tar -x -C "$b" || exit 2
grep -c "capturesWalk" "$b/compiler/check/diag/captures.ergo"
(cd "$b/compiler" && "$root/bin/ergo" build -o "$b/ergo-self-base" ./cmd/ergo) || { echo "base build failed"; exit 2; }
echo "== base done fixtures"
"$b/ergo-self-base" check --want conformance/check/reject/std/tasks-transform-callback-is-own.ergo conformance/check/reject/std/timeout-after-callback-is-own.ergo 2>&1 | tail -n 4
for d in std compiler examples modules; do
  out=$( cd "$d" && "$b/ergo-self-base" check ./... 2>&1 ); rc=$?
  echo "== base $d: exit $rc, lines $(printf '%s\n' "$out" | wc -l), S108 $(printf '%s\n' "$out" | grep -c S108)"
done
git status --short | head
