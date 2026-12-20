for i in 2 4 5 6; do
  line=$(sed -n "${i}p" tmp-accept.lines)
  sh -c "$line" > /tmp/opencode/acc-$i.log 2>&1; e=$?
  echo "ACCEPT $i exit=$e"
  tail -n 2 /tmp/opencode/acc-$i.log | cut -c1-300
done
