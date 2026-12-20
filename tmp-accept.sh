i=0
while IFS= read -r line; do
  i=$((i+1))
  [ -n "$line" ] || continue
  sh -c "$line" > /tmp/opencode/acc-$i.log 2>&1; e=$?
  echo "ACCEPT $i exit=$e"
  tail -n 4 /tmp/opencode/acc-$i.log | cut -c1-300
done < tmp-accept.lines
