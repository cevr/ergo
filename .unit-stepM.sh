set +e
D=/data/tmp/tmp.0gzRhm3O4n
cd ~/ergo/.unit-mini/a
for s in s1 s2; do
  rm -rf /tmp/mm-$s
  nm $D/$s | grep -E " compiler/nb2/fromcheck\.(fallibleCall|callHandler|passOn|raise|forward|tagIs|fallible|tryExpr|lowerTry)[#a-z]*$| nb2\.[0-9]+\.compiler/nb2/fromcheck\.(fallibleCall|callHandler|passOn|raise|forward)(#place)?$" > /tmp/syms-$s
  : > /tmp/gdb-$s.cmd
  while read a t n; do echo "break *0x$a" >> /tmp/gdb-$s.cmd; done < /tmp/syms-$s
  n=$(wc -l < /tmp/syms-$s); i=1; while [ $i -le $n ]; do echo "ignore $i 1000000" >> /tmp/gdb-$s.cmd; i=$((i+1)); done
  echo "run" >> /tmp/gdb-$s.cmd; echo "info breakpoints" >> /tmp/gdb-$s.cmd
  echo "=== $s"; awk '{print NR, $3}' /tmp/syms-$s
  ERGO_STD=$HOME/ergo/std ERGO_CACHE=/tmp/mm-$s XDG_CACHE_HOME=/tmp/mm-$s/x HOME=/tmp/mm-$s/h ERGO_IRC=/tmp/mm-$s/irc ERGO_BUILD=full sudo -n -E gdb -batch -x /tmp/gdb-$s.cmd --args $D/$s build -o /tmp/mm-a-$s . 2>&1 | grep -E "^[0-9]+ +breakpoint|already hit" | cut -c1-120
done
