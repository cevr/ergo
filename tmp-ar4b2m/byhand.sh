set -u
R=$PWD
B=$(mktemp -d /tmp/ar4bh.XXXXXX)
one() { led=$1; name=$2; shift 2
  f=$(python3 -c "import json,sys; d=json.load(open('$led')); rows=d if isinstance(d,list) else next(v for v in d.values() if isinstance(v,list)); print(next(x for x in rows if x['name']=='$name')['file'])")
  cp "$f" "$B/orig"
  python3 tmp-ar4b2m/mut.py "$led" "$name" || { echo "APPLY FAIL $name"; return; }
  out=$( (sh -c "$*") 2>&1 ); e=$?
  cp "$B/orig" "$f"
  echo "== $name: killer exit $e"; echo "$out" | grep -a -E "FAIL|failed|ok law|check failed|=1$" | head -4 | cut -c1-260
}
FC=compiler/nb2/fromcheck/testdata/mutants.json
IC=compiler/nb2/interp/testdata/mutants.json
EC=compiler/nb2/emit/testdata/mutants.json
NC=compiler/nativert/testdata/mutants.json
LAW7="cd compiler && ../bin/ergo test --fresh ./nb2/fromcheck -k ActorExitRunsOncePerEntryAtItsLastState"
for n in fromcheck-actor-leave-runs-twice fromcheck-actor-leave-sees-the-state-before-the-last-step fromcheck-actor-leave-skips-the-stopped-entry fromcheck-actor-leave-sees-the-next-entry fromcheck-actor-leave-marks-no-owed-entry; do one $FC $n "$LAW7"; done
one $FC fromcheck-actorclo-turn-keeps-the-decision-on-a-timer "cd compiler && ../bin/ergo test --fresh ./nb2/fromcheck -k TurnHandsEachBoxOnOnce"
one $IC interp-actor-loop-done-skips-the-end-probe "$LAW7"
K7="cd compiler && ../bin/ergo test --fresh ./nb2/emit -k TurnRefusalEndsTheCompiledRunAsTheInterpretersEnds"
one $EC emit-actor-clo-end-answers-yes "$K7"
MK="make -C compiler/nativert test-actor"
one $NC nativert-actor-clo-spec-block-is-the-programs "$MK"
one $NC nativert-actor-clo-kind-7-drops-its-text "$MK"
one $NC nativert-actor-clo-kind-7-drops-its-text "$K7"
one $NC nativert-actor-clo-kind-7-ends-as-a-value "$MK"
one $NC nativert-actor-clo-kind-7-ends-as-a-value "$K7"
echo "== clean"; (sh -c "$LAW7"; sh -c "$K7") 2>&1 | grep -a -E "ok law|FAIL" | cut -c1-200
git status --short | grep -v tmp-ar4b2m
