set +e
mkdir -p /tmp/opencode
sh zzdone.sh > /tmp/done.log 2>&1; echo "DONE exit=$?"; tail -3 /tmp/done.log | cut -c1-300
i=0
while IFS= read -r line; do
  case "$line" in ''|'#'*) continue;; esac
  i=$((i+1))
  [ $i -le 4 ] || continue
  sh -c "$line" > /tmp/acc.log 2>&1; echo "ACCEPT $i exit=$?"; tail -6 /tmp/acc.log | cut -c1-300
done < zzaccept.lines
exit 0
