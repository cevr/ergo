set -u
cd compiler
cp eval/compile_expr.ergo /tmp/ce.orig; cp eval/verdict.ergo /tmp/ve.orig
run() { ../bin/ergo test --fresh -k AGoValueIsTheHostsOrANamedGap ./eval > /tmp/mo 2>&1; e=$?; echo "$1 exit $e: $(grep -a -E '^(ok|FAIL|PASS)' /tmp/mo | head -2 | tr '\n' ' ' | cut -c1-300)"; }
cp ../mut1.ergo.txt eval/compile_expr.ergo; run "mutant eval-go-value-falls-through-to-a-field-read IN"; cp /tmp/ce.orig eval/compile_expr.ergo
cp ../mut2.ergo.txt eval/verdict.ergo; run "mutant eval-go-value-gap-is-not-an-own-gap IN"; cp /tmp/ve.orig eval/verdict.ergo
run "both mutants OUT"
git checkout -- ergo.cases eval/ergo.cases 2>/dev/null; true
