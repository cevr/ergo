#!/usr/bin/env bash
# Laws prototype (#125), review probes (reviews 1 to 5). Each probe is a
# program that an earlier prototype accepted or answered wrongly, or a
# control beside one; each must now be refused, or answer correctly, on Go
# and on JavaScript. A probe prints PASS or FAIL with the observation. The
# script exits non-zero if any probe fails, so running it with an earlier
# binary records what each fix changed.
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
outcome() { jq -r '[.laws[] | .status + (if .counterexample then " at " + .counterexample else "" end)] | join("; ")' "dist/${1%.ef}.laws.$2.json" 2>/dev/null; }

# discharged <probe> <file> <outcome>: ef test --target both gives this
# outcome (status, and counterexample when refuted) on Go and on JavaScript,
# and the targets agree.
discharged() {
  local o_go o_js
  laws "$2"
  o_go=$(outcome "$2" go); o_js=$(outcome "$2" js)
  if [[ "$o_go" == "$3" && "$o_js" == "$3" && "$(agree "$2")" == true ]]; then
    pass "$1" "go and js: $3"
  else
    fail "$1" "want '$3'; go='${o_go:-none}' js='${o_js:-none}' agree=$(agree "$2"); $(head -c 200 "$2.err")"
  fi
}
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

# N3 (review 2): every node reachable from an evidence-carrying parameter
# needs a snapshot plan, not only the root: a record or enum wrapper around
# Holder<Trio> is refused too.
compose nested.ef nested.body
refused N3-record nested.ef EF188 "envelopeFind carries evidence across the host boundary, and its parameter e reaches e.held: Holder<Trio>, which has no snapshot plan"
refused N3-enum nested.ef EF188 "parcelFirstAge carries evidence across the host boundary, and its parameter p reaches p.held: Holder<Trio>, which has no snapshot plan"

# m2 (review 2): evidence in an inward nested position is refused, never
# silently untracked: a field, a container, a callback's parameter or
# result, and an asynchronous result.
for form in field:field container:value callback:value callback-result:value async:value; do
  name=${form%%:*}
  compose "nested-$name.ef" "nested-$name.body"
  refused "m2-nested-$name" "nested-$name.ef" EF102 "unknown or unsupported ${form##*:} type"
done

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

# o1 (review 2): a scope's result is its body's evidence, no more.
compose scope-result.ef scope-result.body
laws scope-result.ef
out_go=$("$ef" run scope-result.ef 2>&1); out_js=$("$ef" run --target js scope-result.ef 2>&1)
if [[ "$out_go" == true && "$out_js" == true ]]; then
  pass o1-scope-result "let s = scope { sortTrio(t) }; search(s, bob) is accepted and prints true on go and js"
else
  fail o1-scope-result "go=$(head -c 200 <<< "$out_go") js=$(head -c 200 <<< "$out_js")"
fi
compose scope-plain.ef scope-plain.body
refused o1-scope-plain scope-plain.ef EF184 "search requires SortedBy<Trio, compareUsers> for xs, but the argument is the carrier Trio"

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

# N4 (review 2): the evidence check follows the call's argument-to-parameter
# mapping when named arguments are reordered and a default is omitted.
compose named.ef named.body
refused N4 named.ef EF184 "wrapped requires SortedBy<Trio, compareUsers> for xs, but the argument is the carrier Trio"
compose named-ok.ef named-ok.body
laws named-ok.ef
out_go=$("$ef" run named-ok.ef 2>&1); out_js=$("$ef" run --target js named-ok.ef 2>&1)
if [[ "$out_go" == true && "$out_js" == true ]]; then
  pass N4-control "wrapped(other: t, xs: sortTrio(t)) is accepted and prints true on go and js"
else
  fail N4-control "go=$(head -c 200 <<< "$out_go") js=$(head -c 200 <<< "$out_js")"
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

# N2 (review 2): a satisfaction bound to one target authorizes evidence on
# that target only. A type's laws are not target-bound: User has one
# representation on both targets (EF190).
sed 's/^User satisfies Order<User> cases 200 {/User satisfies Order<User> cases 200 target go {/' "$here/sorted.ef" > typebound.ef
cat "$here/probes/empty.body" >> typebound.ef
refused N2-type typebound.ef EF190 "User satisfies Order target go, but User is a type with one representation on both targets"
# A provider bound to go mints on go only: on js no satisfaction binds
# compareUsers, so the mint is refused at check and nothing is branded.
sed 's/^User satisfies Order<User> cases 200 {/GoOrder satisfies Order<User> cases 200 target go {/' "$here/sorted.ef" > gobound.ef
printf 'effect fn main() -> bool {\n    true\n}\n' >> gobound.ef
"$ef" test --target js gobound.ef > /dev/null 2>&1
rm -f dist/gobound.d.mts
if "$ef" build --target js gobound.ef > gobound.js.out 2> gobound.js.err; then
  fail N2-provider "js build admitted: $(grep -a 'sortTrio:' dist/gobound.d.mts 2>/dev/null | head -c 160)"
elif jq -r '.diagnostics[]? | .code + " " + .message' gobound.js.out 2>/dev/null | grep -aq '^EF181 cannot mint SortedBy<Trio, compareUsers>: compareUsers is bound to Order.compare only on go'; then
  pass N2-provider "js: $(jq -r '.diagnostics[0] | .code + " " + .message' gobound.js.out | head -c 170); no .d.mts"
else
  fail N2-provider "js: $(head -c 240 gobound.js.err)"
fi
"$ef" test --target go gobound.ef > /dev/null 2>&1
if "$ef" build --target go gobound.ef > /dev/null 2> gobound.go.err; then
  pass N2-provider-control "go: the provider's own target mints, and the build after ef test --target go is admitted"
else
  fail N2-provider-control "go: $(head -c 200 gobound.go.err)"
fi
# The stronger form: the provider's compare is refuted on go. The js build
# must not brand evidence over it.
sed 's/^User satisfies Order<User> cases 200 {/GoOrder satisfies Order<User> cases 200 target go {/' "$here/probes/partial.ef" > gopartial.ef
laws gopartial.ef
rm -f dist/gopartial.d.mts
if "$ef" build --target js gopartial.ef > gopartial.js.out 2>&1; then
  fail N2-refuted "js build admitted over a compare refuted on go: $(grep -a 'SortedBy' dist/gopartial.d.mts 2>/dev/null | head -c 160)"
elif grep -aq 'EF181' gopartial.js.out && [[ ! -e dist/gopartial.d.mts ]]; then
  pass N2-refuted "js refused with EF181, go receipt $(status_list gopartial.ef go); no .d.mts"
else
  fail N2-refuted "js: $(head -c 240 gopartial.js.out)"
fi
# p3 (review 3): EF190 decides by the subject's declaration kind, so a
# declared generic type is a type, whose bare name is no valid annotation.
cp "$here/probes/target-generic.ef" target-generic.ef
refused N2-generic-record target-generic.ef EF190 "Box is a type with one representation on both targets"
sed -e 's/^record Box<T: type> { v: T }/enum Box<T: type> {\n    Empty\n    Full { v: T }\n}/' -e 's/^    a\.v == b\.v$/    true/' "$here/probes/target-generic.ef" > target-generic-enum.ef
refused N2-generic-enum target-generic-enum.ef EF190 "Box is a type with one representation on both targets"

# q1 (review 3): evidence over compareUsers rests on every satisfaction that
# binds it to Order.compare, whatever the declaration order; a second one
# with a law unresolved refuses the mint.
compose twin-after.ef twin.body
awk -v body="$here/probes/twin.body" '
  /^User satisfies Order<User> cases 200 \{/ {
    while ((getline line < body) > 0) {
      if (line ~ /^effect fn main/) break
      print line
    }
  }
  { print }' "$here/sorted.ef" > twin-before.ef
printf 'effect fn main() -> bool {\n    true\n}\n' >> twin-before.ef
refused q1-after twin-after.ef EF181 "Twin satisfies Order with law total unresolved"
refused q1-before twin-before.ef EF181 "Twin satisfies Order with law total unresolved"

# q2 (review 3): a run under ef test --live admits live capabilities, so its
# receipt is recorded as live and never gates a build; a later ordinary run
# does.
compose live.ef empty.body
printf 'effect fn main() -> bool {\n    true\n}\n' >> live.ef
"$ef" test --live --target js live.ef > live.out 2> live.err
live_mark=$(jq -r '.live // false' dist/live.laws.js.json 2>/dev/null)
live_build=admitted
"$ef" build --target js live.ef > /dev/null 2> live-build.err || live_build=refused
"$ef" test --target js live.ef > /dev/null 2>&1
plain_build=refused
"$ef" build --target js live.ef > /dev/null 2> live-plain.err && plain_build=admitted
if [[ "$live_mark" == true && "$live_build" == refused && "$plain_build" == admitted ]] && grep -aq '^EF174 .*the receipt is from ef test --live' live-build.err; then
  pass q2-live "the --live receipt records live: true and its build is refused ($(head -c 120 live-build.err)); an ordinary run then admits it"
else
  fail q2-live "live=$live_mark build after --live $live_build, after an ordinary run $plain_build; $(head -c 160 live-build.err) $(head -c 160 live-plain.err)"
fi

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
  pass M6-disagree "EF172 recorded: go=$s_go js=$s_js, go failure: $(jq -r '.laws[0].failure' dist/deep.laws.go.json | cut -d';' -f1)"
else
  fail M6-disagree "exit=$code agree=$(agree deep.ef) go=$s_go js=$s_js"
fi
# The case count and the counterexample depend on where the host's stack
# overflows, so the probe prints neither; it asserts the status disagreement
# and the refusal that follows it.
for target in go js; do
  if "$ef" build --target "$target" deep.ef > /dev/null 2> deep.err; then
    fail M6-disagree-build "$target: admitted"
  else
    pass M6-disagree-build "$target: $(sed 's/ at .*/ at <host-dependent counterexample>/' deep.err | head -c 120)"
  fi
done

# N1 (review 2): a refutation stays in force until an agreeing run on both
# targets for the same inputs, or a changed source digest. A single-target run never
# downgrades it.
"$ef" test --target go deep.ef > deep-go.out 2> deep-go.err
s_go=$(status_list deep.ef go)
admitted=""
for target in go js; do
  if "$ef" build --target "$target" deep.ef > /dev/null 2> "deep-$target.build.err"; then
    admitted="$admitted $target"
  fi
done
if [[ "$s_go" == refuted && -z "$admitted" ]] && grep -aq '^EF172' deep-go.build.err; then
  pass N1 "after ef test --target go the go receipt still says $s_go and both builds are refused: $(head -c 150 deep-go.build.err)"
else
  fail N1 "after ef test --target go: go receipt=$s_go, admitted:${admitted:- none}; $(head -c 160 deep-go.build.err)"
fi
# p1 (review 3): a ledger that exists but cannot be read as one is refused
# (EF191), never read as empty: neither a single-target run nor a build may
# discard the refutations it may hold.
cp dist/deep.laws.refutations.json deep.ledger.saved
printf '{' > dist/deep.laws.refutations.json
"$ef" test --target go deep.ef > deep-corrupt.out 2> deep-corrupt.err; code=$?
admitted=""
for target in go js; do
  if "$ef" build --target "$target" deep.ef > /dev/null 2> "deep-corrupt-$target.build.err"; then
    admitted="$admitted $target"
  fi
done
if [[ $code -ne 0 && "$(cat dist/deep.laws.refutations.json)" == "{" && "$(status_list deep.ef go)" == refuted && -z "$admitted" ]] && grep -aq '^EF191 the refutation ledger dist/deep.laws.refutations.json is unreadable' deep-corrupt.err && grep -aq '^EF191' deep-corrupt-go.build.err && grep -aq '^EF191' deep-corrupt-js.build.err; then
  pass p1-ledger-malformed "a ledger of '{': ef test --target go refused and wrote nothing, both builds refused: $(head -c 150 deep-corrupt.err)"
else
  fail p1-ledger-malformed "test exit=$code ledger=$(head -c 40 dist/deep.laws.refutations.json) go receipt=$(status_list deep.ef go) admitted:${admitted:- none}; $(head -c 160 deep-corrupt.err)"
fi
printf '{"schemaVersion": 1}\n' > dist/deep.laws.refutations.json
if "$ef" build --target go deep.ef > /dev/null 2> deep-schema.err; then
  fail p1-ledger-schema "a ledger with no inputs or refutations was read as empty: the go build was admitted"
elif grep -aq '^EF191 .*no source digest' deep-schema.err; then
  pass p1-ledger-schema "a ledger that is JSON but not a ledger is refused: $(head -c 140 deep-schema.err)"
else
  fail p1-ledger-schema "$(head -c 200 deep-schema.err)"
fi
cp deep.ledger.saved dist/deep.laws.refutations.json
# The same for a receipt: a program whose laws gate no evidence, with its
# receipt unreadable (then its ledger too), is refused rather than built
# with the EF173 note an absent receipt gives.
cp "$here/codec.ef" codec.ef
laws codec.ef
printf '{' > dist/codec.laws.go.json
rm -f dist/codec.laws.refutations.json
if "$ef" build --target go codec.ef > /dev/null 2> codec-corrupt.err; then
  fail p1-receipt-malformed "admitted with an unreadable receipt: $(head -c 160 codec-corrupt.err)"
elif grep -aq '^EF191 the law receipt dist/codec.laws.go.json is unreadable' codec-corrupt.err; then
  pass p1-receipt-malformed "refused: $(head -c 150 codec-corrupt.err)"
else
  fail p1-receipt-malformed "$(head -c 200 codec-corrupt.err)"
fi
printf '{' > dist/codec.laws.refutations.json
if "$ef" build --target go codec.ef > /dev/null 2> codec-corrupt2.err; then
  fail p1-both-malformed "admitted with an unreadable receipt and ledger: $(head -c 160 codec-corrupt2.err)"
elif grep -aq '^EF191' codec-corrupt2.err; then
  pass p1-both-malformed "refused: $(head -c 150 codec-corrupt2.err)"
else
  fail p1-both-malformed "$(head -c 200 codec-corrupt2.err)"
fi
echo "// a changed source digest" >> deep.ef
"$ef" test --target go deep.ef > /dev/null 2>&1
if [[ "$(status_list deep.ef go)" == tested ]] && "$ef" build --target go deep.ef > /dev/null 2> deep-r2.err; then
  pass N1-revision "a changed source digest is new inputs: its own go run is tested and its go build is admitted"
else
  fail N1-revision "go receipt=$(status_list deep.ef go): $(head -c 160 deep-r2.err)"
fi
# p1 (review 3): the ledger is local history. Deleting dist/, or a fresh
# checkout, discards it, so a single-target run alone admits a build; the
# gate's ef test --target both from a clean tree re-derives the deterministic
# disagreement and refuses both builds again.
rm -rf dist/deep.*
"$ef" test --target go deep.ef > /dev/null 2>&1
fresh_go=refused
"$ef" build --target go deep.ef > /dev/null 2>&1 && fresh_go=admitted
laws deep.ef
admitted=""
for target in go js; do
  "$ef" build --target "$target" deep.ef > /dev/null 2> "deep-fresh-$target.err" && admitted="$admitted $target"
done
if [[ "$fresh_go" == admitted && -z "$admitted" && "$(status_list deep.ef go)" == refuted && "$(status_list deep.ef js)" == refuted ]] && grep -aq '^EF172' deep-fresh-go.err; then
  pass p1-fresh-checkout "with dist/ deleted, ef test --target go alone admits the go build (local history is gone); ef test --target both re-derives the disagreement and refuses both builds"
else
  fail p1-fresh-checkout "single-target build $fresh_go; after --target both admitted:${admitted:- none} go=$(status_list deep.ef go) js=$(status_list deep.ef js)"
fi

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
refused m2 entry.ef EF177 "entry label has type fn(User) -> string, but sortedTrio has type fn(Trio) -> bool"

# m3: a law is not a value, and a law body cannot mint. Since review 4 a
# law has no spelling outside its contract (o3): the elaborated spelling an
# earlier prototype exposed names nothing, and a law body that names another
# law of its contract is refused.
compose lawcall.ef lawcall.body
refused m3-call lawcall.ef EF178 "mints is the law Minty.mints, and a law is not a value"
refused m3-spelling lawcall.ef EF102 "unknown function or service method"
compose lawmint.ef lawmint.body
refused m3-mint lawmint.ef EF181 "a law body states an obligation and is never a construction site"

# P1 (review 3): law bodies are elaborated binding-aware. A contract entry
# resolves through the law's enclosing entry scope to the declaration the
# satisfaction binds, never by spelling, so nothing in the body can capture
# it or be rewritten. Each bound function below except the named-argument
# one is not reflexive, so a refutation at 0 shows that the law ran the
# bound declaration; the named-argument one is lawful, so tested shows that
# the label kept its parameter.
for kind in callable parameter local binder record-label nested type-parameter named-argument entry-let law-call; do
  cp "$here/probes/capture-$kind.ef" "capture-$kind.ef"
done
discharged P1-callable capture-callable.ef "refuted at a = 0"
grep -av 'let sameI = alwaysTrue' capture-callable.ef > capture-callable-control.ef
discharged P1-callable-control capture-callable-control.ef "refuted at a = 0"
evidence_admitted=""
for target in go js; do
  rm -f dist/capture-callable.d.mts
  if "$ef" build --target "$target" capture-callable.ef > /dev/null 2> "capture-callable.$target.err"; then
    evidence_admitted="$evidence_admitted $target"
  fi
done
if [[ -z "$evidence_admitted" && ! -e dist/capture-callable.d.mts ]] && grep -aq '^EF170 refuted laws refuse the build: Eq.reflexive@i64 at a = 0' capture-callable.js.err; then
  pass P1-callable-evidence "the build that mints Same<i64, sameI> is refused on go and js (EF170), and no .d.mts brands it"
else
  fail P1-callable-evidence "admitted on:${evidence_admitted:- none}; $(grep -a 'mk' dist/capture-callable.d.mts 2>/dev/null | head -c 160) $(head -c 160 capture-callable.js.err)"
fi
discharged P1-parameter capture-parameter.ef "refuted at sameI = 0"
discharged P1-local capture-local.ef "refuted at a = 0"
discharged P1-binder capture-binder.ef "refuted at a = 0, b = Box.Value { sameI: 0 }"
discharged P1-record-label capture-record-label.ef "refuted at a = 0"
discharged P1-nested capture-nested.ef "refuted at a = 0, b = Box.Value { sameI: 0 }"
discharged P1-type-parameter capture-type-parameter.ef "refuted at a = 0"
discharged P1-named-argument capture-named-argument.ef "tested"
# The entry is a binder of the law's enclosing scope: a let spelled like it
# redeclares a visible binder, which Effra refuses everywhere (EF101), and a
# law body is no exception to "a law is not a value" (EF178).
refused P1-entry-let capture-entry-let.ef EF101 "same is the contract entry Eq.same, a binder of every law of its contract"
refused P1-law-call capture-law-call.ef EF178 "reflexive is the law Eq.reflexive, and a law is not a value"

# Review 4: a law is checked once against its contract's typed entries, then
# specialized per satisfaction. An entry is a callable value of its declared
# type (positional, exact arity, EF106); the contract's type parameters are
# abstract; the result is the built-in bool.
for name in entry-labels entry-arity entry-positional result-bool type-constructor evidence-parameter law-names; do
  cp "$here/probes/$name.ef" "$name.ef"
done
# Major 1: the provider's labels and defaults are invisible to the law.
refused R4-M1-labels entry-labels.ef EF106 "callable values take positional arguments; remove label x"
refused R4-M1-arity entry-arity.ef EF106 "incorrect callback argument count"
discharged R4-M1-control entry-positional.ef "refuted at a = 0; refuted at a = 0, b = 0; tested; tested"
# Major 2: a contract parameter spelled bool does not capture the result.
refused R4-M2-bool result-bool.ef EF106 "body returns i64; expected bool"
sed -e 's/contract C<bool>/contract C<T>/' -e 's/fn(bool, bool)/fn(T, T)/' -e 's/(a: bool)/(a: T)/' result-bool.ef > result-T.ef
refused R4-M2-control result-T.ef EF106 "body returns i64; expected bool"
# m1: a type parameter has no constructor, whatever is declared under its spelling.
refused R4-m1 type-constructor.ef EF002 "T is a contract type parameter in this law"
# m2: an evidence-typed law parameter is refused at check time; no harness
# is generated, so neither target forges evidence or panics.
refused R4-m2 evidence-parameter.ef EF171 "quantifies s: Same<i64, nope>, which has no generator"
panicked=""
for target in go js; do
  "$ef" test --target "$target" evidence-parameter.ef > "evidence-parameter.$target.out" 2>&1; code=$?
  if [[ $code -eq 2 ]] || grep -aq 'panic\|nil pointer' "evidence-parameter.$target.out" || [[ -e "dist/evidence-parameter.laws.$target.json" ]]; then
    panicked="$panicked $target(exit=$code)"
  fi
done
if [[ -z "$panicked" ]]; then
  pass R4-m2-test "ef test refuses on go and js before any harness runs: no receipt, no panic"
else
  fail R4-m2-test "harness ran or panicked on:$panicked; $(head -c 200 evidence-parameter.js.out)"
fi
# o3: generated law names are collision-free by construction.
discharged R4-o3 law-names.ef "tested; tested; tested"
out_go=$("$ef" run law-names.ef 2>&1); out_js=$("$ef" run --target js law-names.ef 2>&1)
if [[ "$out_go" == true && "$out_js" == true ]]; then
  pass R4-o3-run "user functions spelled law__Eq__i64__reflexive and law__A__B__C__l check and run beside the laws on go and js"
else
  fail R4-o3-run "go=$(head -c 200 <<< "$out_go") js=$(head -c 200 <<< "$out_js")"
fi
# o1: a live run on both targets may add refutations but never replaces the
# ledger, so it cannot clear a refutation a non-live run recorded. The
# fixture is the lawful order.ef, which every prototype head checks.
cp "$here/order.ef" live.ef
laws live.ef
ledger=dist/live.laws.refutations.json
jq -c '.refutations += [{"key": "*", "target": "both", "failure": "standing refutation from a non-live run"}]' "$ledger" > live.ledger && cp live.ledger "$ledger"
"$ef" test --live --target both live.ef > live.live.out 2> live.live.err
kept=$(jq -r '[.refutations[] | .failure] | join(",")' "$ledger" 2>/dev/null)
# Then an ordinary single-target run, whose tested receipt is current: only
# the ledger can still refuse the build.
"$ef" test --target go live.ef > live.go.out 2> live.go.err
if [[ "$kept" == *"standing refutation from a non-live run"* ]] && ! "$ef" build --target go live.ef > /dev/null 2> live.build.err && grep -aq '^EF172 a cross-target refutation stands' live.build.err; then
  pass R4-o1-live "after an agreeing ef test --live --target both and an ordinary ef test --target go, the ledger still holds the standing refutation and the go build is refused: $(head -c 110 live.build.err)"
else
  fail R4-o1-live "ledger after the live run: ${kept:-empty}; go build after ef test --target go: $( [[ -s live.build.err ]] && head -c 160 live.build.err || echo admitted)"
fi
# m3: a receipt that is JSON but not a receipt is refused (EF191), even with
# the ledger deleted; m4: so is a ledger with trailing data.
cp "$here/codec.ef" strict.ef
laws strict.ef
for form in 'null' '{}' 'extra'; do
  if [[ "$form" == extra ]]; then
    laws strict.ef
    jq -c '. + {"extra": 1}' dist/strict.laws.go.json > strict.extra && cp strict.extra dist/strict.laws.go.json
  else
    printf '%s\n' "$form" > dist/strict.laws.go.json
  fi
  rm -f dist/strict.laws.refutations.json
  if "$ef" build --target go strict.ef > /dev/null 2> strict.err; then
    fail "R4-m3-receipt-$form" "admitted: $(head -c 160 strict.err)"
  elif grep -aq '^EF191 the law receipt dist/strict.laws.go.json is unreadable' strict.err; then
    pass "R4-m3-receipt-$form" "ledger deleted, receipt $form refused: $(head -c 150 strict.err)"
  else
    fail "R4-m3-receipt-$form" "$(head -c 200 strict.err)"
  fi
done
laws strict.ef
cp dist/strict.laws.refutations.json strict.ledger.saved
for tail in '}' ']'; do
  cp strict.ledger.saved dist/strict.laws.refutations.json
  printf '%s\n' "$tail" >> dist/strict.laws.refutations.json
  if "$ef" build --target go strict.ef > /dev/null 2> strict-tail.err; then
    fail "R4-m4-ledger-$tail" "admitted: $(head -c 160 strict-tail.err)"
  elif grep -aq '^EF191 the refutation ledger dist/strict.laws.refutations.json is unreadable (data after the ledger object)' strict-tail.err; then
    pass "R4-m4-ledger-$tail" "a ledger followed by '$tail' is refused: $(head -c 150 strict-tail.err)"
  else
    fail "R4-m4-ledger-$tail" "$(head -c 200 strict-tail.err)"
  fi
done

# Review 5. only <probe> <file> <code> <fragment>: refused with exactly
# one diagnostic on each target, the expected one (a refusal is reported
# once, in the terms of the check that refuses it).
only() {
  local target out ok=1
  for target in go js; do
    out=$(diagnostics "$2" "$target")
    if [[ $(grep -ac . <<< "$out") -ne 1 ]] || ! grep -aF -- "$3" <<< "$out" | grep -aqF -- "$4"; then
      ok=0
      fail "$1" "$target: want only $3 containing '$4'; got: $(head -c 400 <<< "${out:-checked}" | tr '\n' '|')"
    fi
  done
  [[ $ok -eq 1 ]] && pass "$1" "refused once on go and js: $3 ... $4"
}
codec_outcome='tested; refuted at value = Profile { active: false, name: "", score: -1 }'
# Major 1: the codec witness is the declaration a qualified entry type
# resolves to through the imports, never a spelling. A user record spelled
# Codec is the user's type, a value entry typed like any other (b03), and
# answers exactly as the same record spelled Container does (b03b).
cp "$here/probes/witness-spelling.ef" b03.ef
sed 's/Codec/Container/g' b03.ef > b03b.ef
only R5-M1-b03 b03.ef EF177 "entry box has type Codec<i64>, but sameI has type fn(i64, i64) -> bool"
only R5-M1-b03b b03b.ef EF177 "entry box has type Container<i64>, but sameI has type fn(i64, i64) -> bool"
# The witness imported under another alias is the same witness, and the
# witness type names nothing outside a contract entry.
sed -e 's/^import Json "effra\/json"/import J "effra\/json"/' -e 's/ Json\./ J./g' "$here/codec.ef" > alias.ef
discharged R5-M1-alias alias.ef "$codec_outcome"
{ cat "$here/codec.ef"; printf '\nfn held(c: Json.Codec<Account>) -> bool {\n    true\n}\n'; } > outside.ef
refused R5-M1-outside outside.ef EF126 "effra/json.Codec is the witness type of effra/json.codec: it names only a contract entry's type"
# m1: every entry binding is resolved and typed, whatever the entry's kind,
# even when no law uses it.
cp "$here/probes/value-entry.ef" b06.ef
only R5-m1-b06 b06.ef EF177 "entry unit has type i64, but Name is a const of type string: a parameter default, not a value"
sed 's/unit = Name/unit = DoesNotExist/' b06.ef > b06c.ef
only R5-m1-b06c b06c.ef EF177 "entry unit has type i64, but DoesNotExist names no declaration"
sed -e 's/^const Name: string = "x"/const Name: i64 = 1/' -e 's/^        same(a, a)/        let s = same(unit, unit)\n        same(a, a)/' b06.ef > b06d.ef
only R5-m1-b06d b06d.ef EF177 "entry unit has type i64, but Name is a const of type i64: a parameter default, not a value"
cp "$here/probes/value-entry-function.ef" value-function.ef
discharged R5-m1-control value-function.ef "tested"
sed 's/Holds<fn(i64) -> i64>/Holds<fn(i64) -> bool>/' value-function.ef > value-function-wrong.ef
only R5-m1-control-wrong value-function-wrong.ef EF177 "entry unit has type fn(i64) -> bool, but inc has type fn(i64) -> i64"
# m2: the codec operations' types are built from the derivation, outside the
# substitution, so a contract parameter spelled string captures neither
# wire occurrence. c1 compares the encoded wire with a string literal; c2
# is c1 with the parameter spelled string; c3 decodes a domain value under
# that spelling and c4 under T, refused once, in the check, alike.
to_string() { sed -e 's/RoundTrip<T>/RoundTrip<string>/' -e 's/Json\.Codec<T>/Json.Codec<string>/' -e 's/same: fn(T, T)/same: fn(string, string)/' -e 's/(value: T)/(value: string)/' "$1"; }
sed 's/^        let text = run codec.encode(value)$/        let text = run codec.encode(value)\n        let isEmpty = text == ""/' "$here/codec.ef" > c1.ef
discharged R5-m2-c1 c1.ef "$codec_outcome"
to_string c1.ef > c2.ef
discharged R5-m2-c2 c2.ef "$codec_outcome"
sed 's/^        let text = run codec.encode(value)$/        let text = run codec.encode(value)\n        let back = run codec.decode(value)/' "$here/codec.ef" > c4.ef
to_string c4.ef > c3.ef
only R5-m2-c3 c3.ef EF106 "callback argument has incompatible type"
only R5-m2-c4 c4.ef EF106 "callback argument has incompatible type"
# o1: RoundTrip states preservation under the satisfaction's own equality.
# An always-true relation makes even the lossy halfJson pass: a limit of
# the predicate, stated in the note, not a checker defect.
sed -e 's/^    same = sameProfile$/    same = anyProfile/' -e 's/^fn sameProfile(a: Profile, b: Profile) -> bool {$/fn anyProfile(a: Profile, b: Profile) -> bool {\n    true\n}\n\nfn sameProfile(a: Profile, b: Profile) -> bool {/' "$here/codec.ef" > always.ef
discharged R5-o1-always-true always.ef "tested; tested"

# Q2: a missing case budget is an error, not an unresolved law.
sed 's/^User satisfies Order<User> cases 200 {/User satisfies Order<User> {/' "$here/sorted.ef" > budget.ef
refused Q2 budget.ef EF175 "User satisfies Order with laws to run and no case budget"

if [[ $failed -ne 0 ]]; then
  echo "laws probes: FAILED"
  exit 1
fi
echo "laws probes: ok"
