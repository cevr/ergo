(cd compiler && ../bin/ergo fmt ./eval/law_runner.ergo)
sh .whr-done.sh; echo "DONE exit=$?"
(cd compiler && for r in eval-law-where-marks-no-parameter eval-witness-where-refinement-dropped; do ../bin/ergo verify mutants --fresh -k "^$r\$" ./eval 2>&1 | tail -1; done; ../bin/ergo verify mutants --fresh -k "^facts-law-param-where-none\$" ./check/facts 2>&1 | tail -1)
cp compiler/eval/law_runner.ergo /tmp/whr-orig
node .whr-mutate.js compiler/eval/law_runner.ergo CQkJCWhhc1doZXJlW3BJZHhdID0gdHJ1ZQo= CQkJCWhhc1doZXJlW3BJZHhdID0gZmFsc2UK
(cd compiler && timeout 3000 ../bin/ergo test --fresh -k 'WhereParameterDrawsOnlyValuesThatSatisfyIt$' ./eval 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-260 | head -2); echo "MANUAL eval-law-where-marks-no-parameter done"
cp /tmp/whr-orig compiler/eval/law_runner.ergo
cp compiler/eval/witness.ergo /tmp/whr-orig
node .whr-mutate.js compiler/eval/witness.ergo d3QuV2hlcmVSZWZJZHggPSB3dC5XaGVyZVJlZklkeC5BcHBlbmQoaWYgaXNBZG1pdCB7IHVpbnQzMigweGZmZmZmZmZmKSB9IGVsc2UgeyB3aXRuZXNzV2hlcmVSZWYocHJvZywgdHlwZWQuSywgJnNDb3B5LCBmLCBwLCBmbGQsIHdFeHByLCBncm91cE5hbWVzW2dpXSwgZm5JZHgsIHBJZHgsIHJlZlRhYiwgcmVmaW5lZE5hbWVzKSB9KQ== d3QuV2hlcmVSZWZJZHggPSB3dC5XaGVyZVJlZklkeC5BcHBlbmQodWludDMyKDB4ZmZmZmZmZmYpKQ==
(cd compiler && timeout 3000 ../bin/ergo test --fresh -k 'WhereParameterDrawsOnlyValuesThatSatisfyIt$' ./eval 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-260 | head -2); echo "MANUAL eval-witness-where-refinement-dropped done"
cp /tmp/whr-orig compiler/eval/witness.ergo
cp compiler/check/facts/refine.ergo /tmp/whr-orig
node .whr-mutate.js compiler/check/facts/refine.ergo CWxldCAociwgXykgPSBkZWNpZGUocywgd2hlcmVPZntrOiBrLCBmOiBmLCB3aGVyZTogd2gsIHN1YmplY3Q6IG5hbWUsIHdoYXQ6IG5hbWUsIGRvbmU6IGRvbmV9LCB0KQoJcgo= CWxldCAociwgXykgPSBkZWNpZGUocywgd2hlcmVPZntrOiBrLCBmOiBmLCB3aGVyZTogd2gsIHN1YmplY3Q6IG5hbWUsIHdoYXQ6IG5hbWUsIGRvbmU6IGRvbmV9LCB0KQoJbGV0IF8gPSByCglvcHRpb24uTm9uZQo=
(cd compiler && timeout 3000 ../bin/ergo test --fresh -k 'WhereParameterDrawsOnlyValuesThatSatisfyIt$' ./eval 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-260 | head -2); echo "MANUAL facts-law-param-where-none done"
cp /tmp/whr-orig compiler/check/facts/refine.ergo
git checkout -- compiler/ergo.cases
git status --short
