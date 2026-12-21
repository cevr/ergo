set -u
R=$PWD
i=0
grep -v '^$' tmp-ar4b2m/accept.lines | while IFS= read -r line; do
  i=$((i+1)); echo "== accept $i"
  (cd "$R" && sh -c "$line") > /tmp/acc-$i.log 2>&1; e=$?
  tail -6 /tmp/acc-$i.log | cut -c1-300; echo "ACCEPT $i EXIT $e"
done
git status --short | grep -v tmp-ar4b2m | head
