R=$PWD
(cd compiler && ../bin/ergo check ./... > /tmp/ck 2>&1); e=$?; echo "CHECK compiler exit $e"
[ $e -eq 0 ] || { grep -a -E '"(code|message|file|line)"' /tmp/ck | head -20 | cut -c1-500; tail -n 3 /tmp/ck | cut -c1-600; exit 1; }
(cd std && ../bin/ergo check ./... > /tmp/ck 2>&1; echo "CHECK std exit $?")
(cd compiler && ../bin/ergo test --fresh -k ACasesReplayCopiesNoEarlierCasesTape ./nb2/laws > /tmp/tp 2>&1; echo "TAPE exit $?"; grep -a ACasesReplay /tmp/tp | cut -c1-300)
for i in 1 2 3 4 5; do
  line=$(sed -n "${i}p" .shh-accept.lines | sed 's/^[0-9]*\. //; s/^systemd-run .* -- nice -n 19 //')
  sh -c "$line" > /tmp/acc-$i 2>&1 < /dev/null; echo "ACCEPT $i exit $?: $(tail -n 2 /tmp/acc-$i | tr '\n' ' ' | cut -c1-300)"
done
sh .shh-kbh1.sh; echo "KBH laws exit $?"
sh .shh-kbh2.sh; echo "KBH interp exit $?"
cd "$R"; sh .shh-done.cmd; echo "DONE exit $?"
