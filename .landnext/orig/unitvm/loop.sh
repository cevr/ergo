#!/bin/sh
# loop.sh: every accepted head gets its own VM (the owner, 2026-12-18; no batches). It takes the lines of
# mq/pending.txt ("kind hash=UNIT", written by qAccept), and runs unit-vm.sh for each, eight at once at most.
# A head with a UNITVM line in mq/results.txt already is not run again. Stop: touch mq/unitvm.stop.
Q=/tmp/opencode/mq; D=$(dirname "$0"); S=$Q/unitvm; mkdir -p $S; touch $S/queue.txt
while [ ! -f $Q/unitvm.stop ]; do
  if [ -s $Q/pending.txt ]; then mv $Q/pending.txt $S/take.$$ && touch $Q/pending.txt && cat $S/take.$$ >> $S/queue.txt && rm -f $S/take.$$; fi
  while [ -s $S/queue.txt ] && [ ! -f $Q/unitvm.stop ] && [ "$(pgrep -fc 'unitvm/unit-vm\.sh [A-Z]')" -lt 8 ]; do
    l=$(head -n 1 $S/queue.txt); sed -i 1d $S/queue.txt; r=${l#* }; h=${r%%=*}; id=${r#*=}
    [ -n "$id" ] && [ -n "$h" ] || continue
    grep -a -q "UNITVM $id $(echo $h | cut -c1-10) " $Q/results.txt && continue
    setsid sh $D/unit-vm.sh "$id" "$h" > $S/$id-$(echo $h | cut -c1-10).out 2>&1 < /dev/null &
    sleep 5
  done
  sleep 60
done
