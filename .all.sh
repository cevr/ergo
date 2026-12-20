root=$PWD
sh .done.cmd; echo "DONE exit $?"
n=0
while IFS= read -r line; do
  [ -n "$line" ] || continue
  n=$((n+1))
  cd "$root"
  sh -c "$line" > /tmp/acc$n.log 2>&1; e=$?
  echo "ACCEPT $n exit $e: $(tail -n 1 /tmp/acc$n.log | cut -c1-200)"
done < .accept.lines
cd "$root"
sh .probe2.sh 2>&1 | grep "^pkgs="
