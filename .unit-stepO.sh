set +e
for D in /data/tmp/tmp.DIooUFK6ra /data/tmp/tmp.vEKtwAtEop; do
  ls -l $D/s2 2>&1 | cut -c1-100
  for k in a b c; do
    cd ~/ergo/.unit-mini/$k
    rm -rf /tmp/oo; ERGO_STD=$HOME/ergo/std ERGO_CACHE=/tmp/oo XDG_CACHE_HOME=/tmp/oo/x HOME=/tmp/oo/h ERGO_IRC=/tmp/oo/irc ERGO_BUILD=full $D/s2 build -o /tmp/oo-$k . > /tmp/oo.log 2>&1; echo "$D $k build $?"; /tmp/oo-$k; echo " run $?"
  done
done
