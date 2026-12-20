i=0
while IFS= read -r line; do
  i=$((i+1)); [ -z "$line" ] && continue
  sh -c "$line" > zprobe/acc-$i.log 2>&1; e=$?
  echo "ACCEPT $i exit $e"; tail -n 3 zprobe/acc-$i.log | cut -c1-240
done < zprobe/accept.lines
sh zprobe/done.cmd > zprobe/done.log 2>&1; echo "DONE exit $?"; tail -n 4 zprobe/done.log | cut -c1-240
git status --short | grep -v zprobe
