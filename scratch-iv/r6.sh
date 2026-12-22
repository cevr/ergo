sed -i 's/for p in p1typeparam/for p in act p1typeparam/' scratch-iv/run.sh; sh scratch-iv/run.sh 2>&1 | grep -v "strconv is not loaded"
rm -r scratch-iv/p* scratch-iv/act
go run ./scripts/mutants -fresh -workers 2 -run '^(instance-value-.*|r12-instance-value-untyped|expr-explicit-row-arg-unresolved)$' ./compiler/check/expr > /tmp/m.out 2>&1; echo "mutants exit $?"; tail -n 40 /tmp/m.out | cut -c1-400
