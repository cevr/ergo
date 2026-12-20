set -u
cd compiler
echo "== FIXED"; ../bin/ergo test --fresh ./nb2/fromcheck --law TaskAlarmStopsAParkedTaskAtAdvance 2>&1 | tail -n 4 | cut -c1-300
cp nb2/interp/timeline.ergo /tmp/zzt.bak
sed -i '/^\ttry taskAlarmSettle(m, c)$/d' nb2/interp/timeline.ergo
grep -c "taskAlarmSettle(m, c)" nb2/interp/timeline.ergo
echo "== MUTANT"; ../bin/ergo test --fresh ./nb2/fromcheck --law TaskAlarmStopsAParkedTaskAtAdvance 2>&1 | tail -n 4 | cut -c1-300
cp /tmp/zzt.bak nb2/interp/timeline.ergo
