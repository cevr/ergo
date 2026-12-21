R=$PWD
: > /tmp/acc-summary
for i in 1 3 5; do
  line=$(sed -n "${i}p" mpvscratch/accept.lines)
  sh -c "$line" > /tmp/acc$i.log 2>&1 < /dev/null; echo "ACCEPT $i exit $?: $(tail -n 1 /tmp/acc$i.log | cut -c1-300)" >> /tmp/acc-summary
done
grep -a -h "^FAIL" /tmp/acc1.log | head -10 >> /tmp/acc-summary
KBH_PKG=check/modcheck KBH_ROWS="modcheck-mapsites-finding-in-a-cloned-place-is-said-twice" sh mpvscratch/kbh.sh 2>&1 | grep KBH | cut -c1-300 >> /tmp/acc-summary
sh mpvscratch/done.cmd > /tmp/done.log 2>&1; echo "DONE exit $?: $(tail -n 3 /tmp/done.log | tr '\n' ' ' | cut -c1-300)" >> /tmp/acc-summary
cat /tmp/acc-summary
