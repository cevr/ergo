#!/usr/bin/env bash
# Laws prototype (#125), review-1 probes. Each probe is a program that the
# round-1 prototype (5f428883) accepted or answered wrongly; each must now be
# refused, or answer correctly, on Go and on JavaScript. A probe prints PASS
# or FAIL with the observation. The script exits non-zero if any probe fails,
# so running it with the round-1 binary records what each fix changed.
# Usage: examples/laws/probes.sh <ef-binary> [scratch-dir]
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
ef=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
scratch=${2:-$(mktemp -d)}
work="$scratch/laws-probes"
rm -rf "$work"
mkdir -p "$work/other"
work=$(cd "$work" && pwd)
cd "$work"
failed=0

pass() { echo "PASS $1: $2"; }
fail() { echo "FAIL $1: $2"; failed=1; }

# make <name> <body-file>: the host-boundary library sorted.ef plus a body.
compose() { cat "$here/sorted.ef" "$here/probes/$2" > "$1"; }

# diagnostics <file> <target>: the diagnostics `ef build` reports, one per line.
diagnostics() {
  "$ef" build --target "$2" "$1" 2>/dev/null | jq -r '.diagnostics[]? | .code + " " + .message' 2>/dev/null
}

# refused <probe> <file> <code> <fragment>: refused at check time on both targets.
refused() {
  local target out ok=1
  for target in go js; do
    out=$(diagnostics "$2" "$target")
    if ! grep -aF -- "$3" <<< "$out" | grep -aqF -- "$4"; then
      ok=0
      fail "$1" "$target: no $3 containing '$4'; got: $(head -c 300 <<< "${out:-checked}")"
    fi
  done
  [[ $ok -eq 1 ]] && pass "$1" "refused on go and js: $3 ... $4"
}

# laws <file>: ef test --target both; prints the comparison; returns its exit.
laws() {
  local status=0
  "$ef" test --target both "$1" > "$1.out" 2> "$1.err" || status=$?
  return $status
}

status_list() { jq -r '[.laws[] | .status] | join(",")' "dist/${1%.ef}.laws.$2.json" 2>/dev/null; }
agree() { jq -r 'select(.lawComparison) | .lawComparison.agree' "$1.out" 2>/dev/null; }

# M1: Order without totality admits a compare that is not an order.
cp "$here/probes/partial.ef" partial.ef
awk '/total:begin/{skip=1} !skip{print} /total:end/{skip=0}' partial.ef > partial-without-total.ef
laws partial-without-total.ef
s_go=$(status_list partial-without-total.ef go); s_js=$(status_list partial-without-total.ef js)
if [[ "$s_go" == "tested,tested,tested" && "$s_js" == "$s_go" ]] && "$ef" build partial-without-total.ef > /dev/null 2>&1; then
  pass M1-control "without the total law the 0/1 compare is tested on all three laws and its build is admitted (the hole)"
else
  fail M1-control "expected the three-law contract to admit the 0/1 compare; got go=$s_go js=$s_js"
fi
laws partial.ef; code=$?
s_go=$(status_list partial.ef go); s_js=$(status_list partial.ef js)
if [[ $code -eq 1 && "$s_go" == "tested,tested,tested,refuted" && "$s_js" == "$s_go" && "$(agree partial.ef)" == true ]]; then
  pass M1 "with the total law: go=$s_go js=$s_js agree=true, counterexample $(jq -r '.laws[3].counterexample' dist/partial.laws.go.json)"
else
  fail M1 "go=$s_go js=$s_js exit=$code agree=$(agree partial.ef)"
fi
for target in go js; do
  if "$ef" build --target "$target" partial.ef > /dev/null 2> partial.build.err; then
    fail M1-build "$target: build admitted"
  elif grep -aq 'EF170.*Order.total@User' partial.build.err; then
    pass M1-build "$target: $(head -c 160 partial.build.err)"
  else
    fail M1-build "$target: $(head -c 200 partial.build.err)"
  fi
done

# M2: a parameter spelled like the bound declaration is not the declaration.
compose shadow.ef shadow.body
refused M2-mint shadow.ef EF181 "compareUsers here is the parameter compareUsers of sortTrioByShadow"
refused M2-signature shadow.ef EF181 "in the signature of sortTrioByShadow resolves to its parameter compareUsers"
refused M2-forward shadow.ef EF181 "in the signature of sortForward resolves to its parameter compareUsers"
compose shadow-ok.ef shadow-ok.body
laws shadow-ok.ef
if "$ef" build --target js shadow-ok.ef > /dev/null 2>&1 && grep -aq 'sortVia: (arg_t: Trio, arg_by: (arg0: User, arg1: User) => bigint) => SortedBy<Trio, "compareUsers">' dist/shadow-ok.d.mts; then
  pass M2-control "a method parameter with another spelling does not block canonical evidence obtained from sortTrio"
else
  fail M2-control "$(grep -a 'sortVia' dist/shadow-ok.d.mts 2>/dev/null)"
fi

# M3: evidence over a generic carrier has no snapshot plan.
compose holder.ef holder.body
refused M3 holder.ef EF188 "firstAge carries evidence across the host boundary, and its parameter h: Holder<Trio> has no snapshot plan"

# M4a: a function that requires evidence is never a function value.
compose fnvalue.ef fnvalue.body
refused M4-apply fnvalue.ef EF189 "search requires SortedBy<Trio, compareUsers> for xs, so it cannot be used as a function value"
if [[ $(diagnostics fnvalue.ef go | grep -ac EF189) -eq 2 ]]; then
  pass M4-let "both routes refused: apply(search, ...) and let f = search"
else
  fail M4-let "expected two EF189: $(diagnostics fnvalue.ef go)"
fi

# M4b: scope bodies are walked.
compose scope.ef scope.body
refused M4-scope scope.ef EF184 "search requires SortedBy<Trio, compareUsers> for xs, but the argument is the carrier Trio"

# M4c: a pattern binder is a fresh binder, whatever its spelling.
compose binder.ef binder.body
if [[ $(diagnostics binder.ef go | grep -ac 'EF184 search requires') -eq 2 && $(diagnostics binder.ef js | grep -ac 'EF184 search requires') -eq 2 ]]; then
  pass M4-binder "refused on go and js for the binder spelled xs and for the binder under a renamed parameter"
else
  fail M4-binder "expected two EF184 per target: $(diagnostics binder.ef go | head -c 300)"
fi

# M4d: run of a recipe whose success value is evidence yields evidence.
compose run.ef run.body
laws run.ef
out_go=$("$ef" run run.ef 2>&1); out_js=$("$ef" run --target js run.ef 2>&1)
if [[ "$out_go" == true && "$out_js" == true ]]; then
  pass M4-run "let xs = run sortTrioLater(t); search(xs, bob) is accepted and prints true on go and js"
else
  fail M4-run "go=$(head -c 200 <<< "$out_go") js=$(head -c 200 <<< "$out_js")"
fi

# M4e: an effect export brands its success value, never the recipe.
if "$ef" build --target js run.ef > /dev/null 2>&1 && grep -aq 'sortTrioLater: (arg_t: Trio) => Effect.Effect<SortedBy<Trio, "compareUsers">, never, never>' dist/run.d.mts && grep -aq 'Effect.map(__ef_function_sortTrioLater' dist/run.mjs; then
  pass M4-effect-export "Effect.Effect<SortedBy<Trio, \"compareUsers\">, never, never>, and the adapter freezes the success value"
else
  fail M4-effect-export "$(grep -a 'sortTrioLater' dist/run.d.mts 2>/dev/null | head -c 300)"
fi

# M5: no current passing receipt refuses a build that projects evidence.
compose receipt.ef empty.body
for target in go js; do
  rm -f dist/receipt.d.mts dist/receipt.mjs dist/receipt
  if "$ef" build --target "$target" receipt.ef > /dev/null 2> receipt.err; then
    fail M5 "$target: admitted with no receipt: $(head -c 160 receipt.err)"
  elif grep -aq '^EF174 evidence rests on laws with no current passing receipt' receipt.err && [[ ! -e dist/receipt.d.mts ]]; then
    pass M5 "$target: $(head -c 170 receipt.err)"
  else
    fail M5 "$target: $(head -c 200 receipt.err)"
  fi
done

# M6a: the receipt is found from any working directory.
cp "$here/order-broken.ef" broken.ef
laws "$work/broken.ef"
if (cd other && "$ef" build "$work/broken.ef" > /dev/null 2> ../cwd.err); then
  fail M6-cwd "a build from another directory was admitted: $(head -c 160 cwd.err)"
elif grep -aq '^EF170' cwd.err; then
  pass M6-cwd "a build from another directory reads the refuted receipt: $(head -c 120 cwd.err)"
else
  fail M6-cwd "$(head -c 200 cwd.err)"
fi

# M6b: an exploration seed never overwrites or replaces the gating receipt.
cp "$here/probes/near.ef" near.ef
laws near.ef
gating=$(status_list near.ef go)
EFFRA_LAW_SEED=14 "$ef" test --target both near.ef > near-explore.out 2>&1
explored=$(jq -r '[.laws[] | .status] | join(",")' dist/near.laws.go.seed-14.json 2>/dev/null)
if "$ef" build near.ef > /dev/null 2> near.err; then
  fail M6-seed "build admitted after an exploration run (gating $gating, exploration $explored)"
elif [[ "$gating" == *refuted* && -n "$explored" && "$explored" != *refuted* && "$(status_list near.ef go)" == "$gating" ]] && grep -aq '^EF170' near.err; then
  pass M6-seed "gating receipt keeps $gating; exploration seed 14 wrote its own receipt ($explored); build refused"
else
  fail M6-seed "gating=$gating explored=$explored now=$(status_list near.ef go): $(head -c 160 near.err)"
fi

# M6c: a cross-target disagreement is recorded as refuted in both receipts.
cp "$here/probes/deep.ef" deep.ef
laws deep.ef; code=$?
s_go=$(status_list deep.ef go); s_js=$(status_list deep.ef js)
if [[ $code -eq 1 && "$(agree deep.ef)" == false && "$s_go" == refuted && "$s_js" == refuted ]]; then
  pass M6-disagree "EF172 recorded: go=$s_go js=$s_js, go failure: $(jq -r '.laws[0].failure' dist/deep.laws.go.json | head -c 140)"
else
  fail M6-disagree "exit=$code agree=$(agree deep.ef) go=$s_go js=$s_js"
fi
for target in go js; do
  if "$ef" build --target "$target" deep.ef > /dev/null 2> deep.err; then
    fail M6-disagree-build "$target: admitted"
  else
    pass M6-disagree-build "$target: $(head -c 120 deep.err)"
  fi
done

# M7: providers of one logical law share its identity and seeds.
cp "$here/probes/runtime.ef" runtime.ef
laws runtime.ef; code=$?
g=$(jq -c '[.laws[] | [.law, .provider, .boundTarget, .status, .seed, .digest]]' dist/runtime.laws.go.json 2>/dev/null)
j=$(jq -c '[.laws[] | [.law, .provider, .boundTarget, .status, .seed, .digest]]' dist/runtime.laws.js.json 2>/dev/null)
same=$(jq -r 'select(.lawComparison) | .lawComparison.providers[0].sameScenarios' runtime.ef.out 2>/dev/null)
if [[ $code -eq 0 && "$(agree runtime.ef)" == true && "$same" == true && "$g" == *GoRuntime* && "$g" != *EffectRuntime* && "$j" == *EffectRuntime* && "$j" != *GoRuntime* ]]; then
  pass M7-runtime "go $g; js $j; sameScenarios=true"
else
  fail M7-runtime "exit=$code agree=$(agree runtime.ef) same=$same go=$g js=$j"
fi
cp "$here/probes/runtime-control.ef" runtime-control.ef
laws runtime-control.ef; code=$?
if [[ $code -eq 1 && "$(status_list runtime-control.ef go)" == refuted && "$(status_list runtime-control.ef js)" == refuted ]]; then
  pass M7-observer "the observation channel is live: running the recipe refutes on both providers ($(jq -r '.laws[0].failure' dist/runtime-control.laws.go.json))"
else
  fail M7-observer "exit=$code go=$(status_list runtime-control.ef go) js=$(status_list runtime-control.ef js)"
fi
cp "$here/probes/providers.ef" providers.ef
laws providers.ef
row=$(jq -c 'select(.lawComparison) | .lawComparison.providers[0] | [.law, .sameScenarios, [.providers[] | .provider + ":" + .target + ":" + (.seed | tostring) + ":" + .digest]]' providers.ef.out 2>/dev/null)
if [[ "$row" == *'true'* && "$row" == *accountJson:* && "$row" == *accountJsonAgain:* ]]; then
  pass M7-providers "$row"
else
  fail M7-providers "${row:-no provider comparison}"
fi

# m1: the root seed is parsed once, and anything but a canonical uint32 is refused.
cp "$here/order.ef" seeds.ef
for seed in 010 -1 abc 4294967296; do
  if EFFRA_LAW_SEED=$seed "$ef" test --target both seeds.ef > seed.out 2> seed.err; then
    fail m1 "EFFRA_LAW_SEED=$seed admitted"
  elif grep -aq 'EF176' seed.err; then
    pass m1 "EFFRA_LAW_SEED=$seed refused before any harness runs"
  else
    fail m1 "EFFRA_LAW_SEED=$seed: $(head -c 200 seed.err)"
  fi
done

# m2: satisfaction bindings are checked against the contract entry types.
compose entry.ef entry.body
refused m2 entry.ef EF177 "entry label has type fn(User)->string, but sortedTrio has type fn(Trio)->bool"

# m3: a law is not a value, and a law body cannot mint.
compose lawcall.ef lawcall.body
refused m3-call lawcall.ef EF178 "is the law Order.reflexive@User, and a law is not a value"
refused m3-mint lawcall.ef EF181 "a law body states an obligation and is never a construction site"

# Q2: a missing case budget is an error, not an unresolved law.
sed 's/^User satisfies Order<User> cases 200 {/User satisfies Order<User> {/' "$here/sorted.ef" > budget.ef
refused Q2 budget.ef EF175 "User satisfies Order with laws to run and no case budget"

if [[ $failed -ne 0 ]]; then
  echo "laws probes: FAILED"
  exit 1
fi
echo "laws probes: ok"
