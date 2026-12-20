(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 9
cd compiler
../bin/ergo-self test --fresh -k 'LawResultsAreBool|PinIsTypedByItsLaw|MisfitOperandsOfAnotherBasicTypeAreDiagnosed' ./check/expr 2>&1 | grep -E '^(ok|FAIL)' | cut -c1-300
../bin/ergo-self test --fresh -k 'TestCapabilityRowIsEmpty|PinCaseRowIsEmpty' ./check/rows 2>&1 | grep -E '^(ok|FAIL)' | cut -c1-300
cd .. && git checkout -- compiler/ergo.cases 2>/dev/null; true
