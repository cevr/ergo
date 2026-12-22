cat /tmp/after.log; ps -eo pid,etime,time,rss,args | grep -E 'cnt-|after.sh|count.sh' | grep -v grep
pkill -f zz-probe/after.sh; pkill -f zz-probe/count.sh; pkill -x cnt-flag; pkill -x cnt-none; sleep 2; ps -eo pid,args | grep cnt- | grep -v grep; true
