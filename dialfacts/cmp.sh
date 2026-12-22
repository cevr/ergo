# std net and http under --emitted, whole, at base and head, by name
R=$PWD
mkdir -p /tmp/bt && tar cf - --exclude=.git . | tar xf - -C /tmp/bt || exit 9
cp dialfacts/base/control.txt /tmp/bt/compiler/nb2/fromcheck/control.ergo
cp dialfacts/base/sendnative.txt /tmp/bt/std/http/sendnative.ergo
cp dialfacts/base/remote.txt /tmp/bt/std/http/fetchremotenative.ergo
cp dialfacts/base/tape.txt /tmp/bt/compiler/nb2/interp/hosttape.ergo
for T in $R /tmp/bt; do
  cd $T/compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 9
  cd $T/std
  n=head; [ $T = /tmp/bt ] && n=base
  for p in net http; do ERGO_STD=$T/std CI=1 timeout 5400 ../bin/ergo-self test --emitted --fresh ./$p > /tmp/$n.$p 2>&1 < /dev/null; echo "$n $p exit $?"; done
done
for p in net http; do
  for n in base head; do grep -a -E '^(ok|FAIL|REFUSED|DISAGREE) ' /tmp/$n.$p | sed -E 's/ \([0-9]+ cases\).*//; s/ \(proved.*//; s/^(FAIL|REFUSED|DISAGREE)( (law|test) [^ (:]+( (under|for) [^ (:]+)?).*/\1\2/' | sort > /tmp/$n.$p.v; echo "$n $p: $(cut -d' ' -f1 /tmp/$n.$p.v | sort | uniq -c | tr '\n' ' ')"; done
  echo "== diff $p"; diff /tmp/base.$p.v /tmp/head.$p.v
done
echo "== not ok at head"; grep -a -h -E '^(FAIL|REFUSED|DISAGREE) ' /tmp/head.net /tmp/head.http | cut -c1-300; echo "== not ok at base"; grep -a -h -E '^(FAIL|REFUSED|DISAGREE) ' /tmp/base.net /tmp/base.http | cut -c1-300
true
