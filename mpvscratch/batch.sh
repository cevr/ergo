R=$PWD
i=0
while IFS= read -r line; do
  [ -n "$line" ] || continue
  i=$((i+1)); sh -c "$line" > /tmp/acc$i.log 2>&1 < /dev/null; echo "ACCEPT $i exit $?: $(tail -n 1 /tmp/acc$i.log | cut -c1-300)" >> /tmp/acc-summary
done < mpvscratch/accept.lines
grep -a -h "^FAIL\|survived\|do not apply\|error" /tmp/acc1.log | head -20 > /tmp/acc1-fails
sh mpvscratch/done.cmd > /tmp/done.log 2>&1; echo "DONE exit $?: $(tail -n 3 /tmp/done.log | tr '\n' ' ' | cut -c1-300)" >> /tmp/acc-summary
cd "$R/compiler" && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2 > /dev/null 2>&1
for d in entry cmd/triage cases workload tags; do
  [ -d "$R/examples/triage/$d" ] || continue
  for route in ergo ergo-self ergo-nb2; do
    if [ $route = ergo-nb2 ]; then o=$(cd "$R/examples/triage" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$route" test ./$d 2>&1 < /dev/null); else o=$(cd "$R/examples/triage" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$route" test --fresh -j 1 ./$d 2>&1 < /dev/null); fi
    echo "COUNT triage/$d $route ok $(echo "$o" | grep -a -c '^ok ') FAIL $(echo "$o" | grep -a -c '^FAIL') REFUSED $(echo "$o" | grep -a -c 'REFUSED') :: $(echo "$o" | grep -a '^FAIL\|REFUSED' | head -n 3 | cut -c1-160 | tr '\n' '|')" >> /tmp/acc-summary
  done
done
for route in ergo ergo-self ergo-nb2; do
  if [ $route = ergo-nb2 ]; then o=$(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$route" test ./maps 2>&1 < /dev/null); else o=$(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/$route" test --fresh -j 1 ./maps 2>&1 < /dev/null); fi
  echo "COUNT std/maps $route ok $(echo "$o" | grep -a -c '^ok ') FAIL $(echo "$o" | grep -a -c '^FAIL') REFUSED $(echo "$o" | grep -a -c 'REFUSED')" >> /tmp/acc-summary
done
o=$(cd "$R" && ERGO_STD="$R/std" CI=1 timeout 3000 bin/ergo-self check ./std/... 2>&1 < /dev/null); echo "STDCHECK exit $? errors $(echo "$o" | grep -a -c 'error\|: S1[0-9][0-9]:') :: $(echo "$o" | tail -n 2 | tr '\n' ' ' | cut -c1-300)" >> /tmp/acc-summary
o=$(cd "$R/compiler" && CI=1 timeout 3000 ../bin/ergo-self test --fresh -j 2 ./syntax 2>&1 < /dev/null); echo "SYNTAXSTEPS :: $(echo "$o" | grep -a -i 'steps' | tail -n 3 | cut -c1-200 | tr '\n' '|') :: ok $(echo "$o" | grep -a -c '^ok ') FAIL $(echo "$o" | grep -a -c '^FAIL')" >> /tmp/acc-summary
cd "$R" && git status --short | head -5 >> /tmp/acc-summary
cat /tmp/acc1-fails; cat /tmp/acc-summary
