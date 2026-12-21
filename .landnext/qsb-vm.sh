X=$PWD/.landnext/land; O=$PWD/.landnext/orig; mkdir -p /tmp/opencode
for t in v5 afterbox unitvm; do echo "== $t"; sh $X/$t/test.sh > /tmp/opencode/t.log 2>&1; r=$?; tail -n 30 /tmp/opencode/t.log | cut -c1-300; echo "$t exit $r"; done
echo "== mutants: one old script back at a time; its new law must be red"
m() { f=$1; t=$2; cp $X/$f /tmp/opencode/keep; cp $O/$f $X/$f; cmp -s $X/$f /tmp/opencode/keep && echo "NO CHANGE $f"
  PROP_SEEDS=1 sh $X/$t/test.sh > /tmp/opencode/m.log 2>&1; r=$?; cp /tmp/opencode/keep $X/$f; echo "mutant old $f: $t exit $r :: $(grep '^FAIL' /tmp/opencode/m.log | cut -c1-110 | tr '\n' ';')"; }
rm -f $X/afterbox/mutants/*.sed
m v5/myrunC.sh v5; m v5/base-lane.sh v5; m v5/async5.sh v5; m afterbox/after.sh afterbox; m afterbox/box/setup.sh afterbox; m unitvm/vmrun.sh unitvm; m tmp-opencode/mq.sh unitvm
sed -i '/^if \[ -f scripts/d' $X/build-tree-ergo.sh; for t in v5 afterbox unitvm; do PROP_SEEDS=1 sh $X/$t/test.sh > /tmp/opencode/m.log 2>&1; echo "mutant helper never calls the script: $t exit $? :: $(grep -c '^FAIL' /tmp/opencode/m.log) FAIL"; done
