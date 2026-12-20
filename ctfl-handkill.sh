set -u
cd compiler
../bin/ergo test --fresh -k RowParametersInTypePositionsStayUninferred ./check/expr > /tmp/hk0 2>&1; echo "UNMUTATED exit $?"; tail -2 /tmp/hk0
cp check/infer/unify.ergo /tmp/unify.orig
cp ergo.cases /tmp/cases.orig
perl -0pi -e 's/\tif ky != store.KRow && ky != store.KNamed && ky != store.KInstance \{\n\t\treturn false\n\t\}\n/\tif false {\n\t\treturn false\n\t}\n/' check/infer/unify.ergo
echo "left: $(grep -c 'if ky != store.KRow' check/infer/unify.ergo)"
../bin/ergo test --fresh -k RowParametersInTypePositionsStayUninferred ./check/expr > /tmp/hk1 2>&1; echo "MUTATED exit $?"; tail -3 /tmp/hk1 | cut -c1-300
cp /tmp/unify.orig check/infer/unify.ergo
cp /tmp/cases.orig ergo.cases
