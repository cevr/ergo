A=.cfor-accept.lines
i=0
while IFS= read -r line; do
  i=$((i+1))
  [ -z "$line" ] && continue
  sh -c "$line" > /tmp/acc$i.out 2>&1 < /dev/null
  echo "ACCEPT $i EXIT $?: $(tail -n 1 /tmp/acc$i.out | cut -c1-250)"
done < $A
