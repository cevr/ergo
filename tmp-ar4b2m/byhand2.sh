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
IC=compiler/nb2/interp/testdata/mutants.json
LC=compiler/nb2/laws/testdata/mutants.json
one $IC interp-actor-leave-died-ignores-the-mark "cd compiler && ../bin/ergo test --fresh ./nb2/interp -k ActorLeaveOwedIsTheLastMark"
KL="cd compiler && ../bin/ergo test --fresh ./nb2/laws -k ClassifyNodeReadsTheRuntimesRefusalByItsForm"
one $LC laws-native-runtime-refusal-read-as-a-disagree "$KL"
one $LC laws-native-users-defect-read-as-refused "$KL"
echo "== clean"; (cd compiler && ../bin/ergo test --fresh ./nb2/interp -k ActorLeaveOwedIsTheLastMark; sh -c "cd .. && $KL") 2>&1 | grep -a -E "ok law|FAIL" | cut -c1-200
git status --short | grep -v tmp-ar4b2m
