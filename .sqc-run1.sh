cd modules/sqlite
rm -f /tmp/zzc /tmp/zzg
../../bin/ergo-self build -o /tmp/zzc ./native/zzcmp 2>&1 | grep -v 'lane ' | grep -v '^nb2 refused' | tail -5
../../bin/ergo build -o /tmp/zzg ./zzcmpgo 2>&1 | grep -E 'S[0-9]+|error' | tail -5
/tmp/zzc > /tmp/c.txt 2>&1; echo "c exit $?"
/tmp/zzg > /tmp/g.txt 2>&1; echo "g exit $?"
wc -l /tmp/c.txt /tmp/g.txt
sed 's/ | msg .*//' /tmp/g.txt > /tmp/g2.txt
sed 's/ | msg .*//' /tmp/c.txt > /tmp/c2.txt
echo "== diff (messages cut)"
diff /tmp/g2.txt /tmp/c2.txt | cut -c1-400 | head -60
echo "== message pairs"
paste -d '\n' /tmp/g.txt /tmp/c.txt | grep -o ' | msg .*' | sort | uniq -c | sort -rn | cut -c1-200 | head -30
echo "== sample"
grep '^seed 1 ' /tmp/c.txt | cut -c1-300 | head -30
