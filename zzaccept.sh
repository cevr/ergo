set -u
for i in 1 2 3 4 5 6; do
  sed -n "${i}p" zzaccept.lines > /tmp/zzacc.line
  sh /tmp/zzacc.line > /tmp/zzacc.out 2>&1
  e=$?
  tail -n 4 /tmp/zzacc.out | cut -c1-250
  echo "ACCEPT $i exit $e"
done
