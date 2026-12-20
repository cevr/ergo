o=$(mktemp -d /tmp/probeXXXX)
NB2AGREE_LIST=$PWD/conformance/agree/probe-list.txt NB2AGREE_ONLY_LIST=1 NB2AGREE_JOBS=2 sh compiler/nb2/nb2agree.sh "$o/out" > "$o/log" 2>&1; echo "exit $?"
ls "$o/out" "$o/out/corpus" | head -40
for n in lent_head lent_tail lent_field lent_pass; do
  echo "== $n"; cat "$o/out/corpus/$n.nb2" 2>/dev/null; echo
  [ -x "$o/out/corpus/$n.native.rc" ] && { "$o/out/corpus/$n.native.rc"; echo "rc status $?"; }
  [ -x "$o/out/corpus/$n.native" ] && { "$o/out/corpus/$n.native"; echo "native status $?"; }
  "$o/out/goroute.bin" "$n"; echo "go status $?"
  cat "$o/out/corpus/$n".*why 2>/dev/null
done
