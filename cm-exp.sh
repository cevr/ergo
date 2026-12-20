set -e
cd compiler
../bin/ergo fmt ./contentmap || true
../bin/ergo test --fresh -j 2 -k 'WalkFollowsAClosureArgument|WalkAdmitsTheStdExternsTheEvaluatorRuns|MapperSignatureAndPurityChecks' ./contentmap 2>&1 | tail -40
