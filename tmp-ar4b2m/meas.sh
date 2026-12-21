set -u
R=$PWD
export GOMAXPROCS=4
W=$(mktemp -d /tmp/ar4meas.XXXXXX)
echo "HEAD $(git rev-parse HEAD)"
for s in c2afd0577b:c2af 93ab6f45aa:tip f1898b7742:base; do
  c=${s%%:*}; n=${s#*:}; mkdir -p "$W/$n"; git archive "$c" | tar -x -C "$W/$n"
done
cp -r tmp-ar4b2m "$W/c2af/"; cp -r tmp-ar4b2m "$W/tip/"; cp -r tmp-ar4b2m "$W/base/"
for n in head c2af tip base; do
  D=$R; [ $n = head ] || D=$W/$n
  echo "=== DONE $n"
  (cd "$D" && sh tmp-ar4b2m/done.sh) > "$W/done-$n" 2>&1; e=$?
  cut -c1-260 "$W/done-$n" | tail -40; echo "DONE $n EXIT $e"
  (cd "$D/compiler" && ../bin/ergo build -o "$W/nb2-$n" ./nb2/cmd/nb2) || echo "NB2BUILD $n FAIL"
done
for n in head c2af tip; do
  D=$R; [ $n = head ] || D=$W/$n
  mkdir -p "$W/bin-$n"
  for t in actor:./std/actor jobs:./std/jobs; do
    k=${t%%:*}; p=${t#*:}
    (cd "$D" && timeout 3000 "$W/nb2-$n" laws -std "$D/std" -native-dir "$W/bin-$n" "$p" > "$W/$k-$n" 2>&1); echo "$n $k exit $?"
    grep -a -E "^(native |rc native )?laws holds" "$W/$k-$n"; grep -a "^FOUND" "$W/$k-$n" | cut -c1-200
    grep -a -E "^native.refused" "$W/$k-$n" | cut -c1-200
  done
  (cd "$D/modules/board" && timeout 3000 "$W/nb2-$n" laws -std "$D/std" -native-dir "$W/bin-$n" ./serve > "$W/board-$n" 2>&1); echo "$n board exit $?"
  grep -a -E "^(native |rc native )?laws holds" "$W/board-$n"; grep -a "^FOUND" "$W/board-$n" | cut -c1-200
  echo "== $n ergo-self test ./actor"
  (cd "$D/std" && ERGO_STD=$D/std timeout 2400 ../bin/ergo-self test --fresh -j 2 ./actor > "$W/self-$n" 2>&1); echo "$n self exit $?"
  grep -a -E "^ok " "$W/self-$n" | sed -E 's/ \(.*//' | sort > "$W/ok-$n"; wc -l < "$W/ok-$n"; cat "$W/ok-$n" | tr "\n" "," ; echo
  grep -a -E "^(FAIL|REFUSED)" "$W/self-$n" | cut -c1-200
done
echo "== ok diffs"; diff "$W/ok-c2af" "$W/ok-head"; echo "vs c2af $?"; diff "$W/ok-tip" "$W/ok-head"; echo "vs tip $?"
echo "== cat -A of two actor refusal rows at head"
grep -a -E "^native.refused.[0-9]+.*ergo_actor_" "$W/actor-head" | head -n 2 | cat -A | cut -c1-300
echo "== EmitSeqCapGrowthNative at the merged tip"
(cd "$W/tip/compiler" && ../bin/ergo test ./nb2/emit -k EmitSeqCapGrowthNative 2>&1 | tail -6)
git status --short | head
