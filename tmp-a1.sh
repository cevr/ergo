bin/ergo fmt compiler/check/rows/rows.ergo
cd compiler && ../bin/ergo lint ./check/rows && ../bin/ergo fmt --check ./check/rows && ../bin/ergo test --fresh -j 2 ./check/rows 2>&1 | grep -v "runs: --fresh" | grep -E "FAIL|error|Generic|LawLiterals"; echo A1EXIT $?
