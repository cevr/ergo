set +e
D=/data/tmp/tmp.0gzRhm3O4n
for k in a b c; do
  cd ~/ergo/.unit-mini/$k
  for s in s1 s2; do ERGO_STD=$HOME/ergo/std ERGO_CACHE=/tmp/mc-$s XDG_CACHE_HOME=/tmp/mc-$s/x HOME=/tmp/mc-$s/h ERGO_IRC=/tmp/mc-$s/irc ERGO_BUILD=full $D/$s build -o /tmp/mini-$k-$s . > /tmp/mini-$k-$s.log 2>&1; echo "$k $s build $? $(tail -2 /tmp/mini-$k-$s.log | tr '\n' ' ' | cut -c1-200)"; /tmp/mini-$k-$s; echo "$k $s run exit $?"; done
  cmp /tmp/mini-$k-s1 /tmp/mini-$k-s2 > /dev/null && echo "$k SAME" || { echo "$k DIFFER"; nm -S /tmp/mini-$k-s1 | awk 'NF==4{print $4, $2}' | sort > /tmp/m1; nm -S /tmp/mini-$k-s2 | awk 'NF==4{print $4, $2}' | sort > /tmp/m2; join /tmp/m1 /tmp/m2 | awk '$2!=$3' | grep -v "^ergo\|^nb2\.defect" | head -10; }
done
