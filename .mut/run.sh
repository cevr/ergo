set -u
cd compiler
k() { # name file pkg killer
  cp ../.mut/$1 ../$2
  echo "== $1 mutant in"; ../bin/ergo test --fresh -k "$4" $3 2>&1 | grep -a -E "^(FAIL|ok|PASS|error)" | head -4
  git checkout -q -- ../$2
  echo "== $1 mutant out"; ../bin/ergo test --fresh -k "$4" $3 2>&1 | grep -a -E "^(FAIL|ok|PASS|error)" | head -4
}
k eval-externrows-row-is-not-read compiler/eval/compile.ergo ./eval ExternRunsItsRowsBody
k eval-externrows-row-package-is-the-externs compiler/eval/externrows.ergo ./eval ExternRunsARowsBodyInAnotherPackage
k eval-externrows-any-arity-resolves compiler/eval/externrows.ergo ./eval ExternWithNoServingRowIsTheRefusal
k eval-externrows-row-wins-over-native compiler/eval/compile_expr.ergo ./eval ExternWithANativeAndARowRunsTheNative
k cmd-ergo-test-extern-bodies-keep-every-row compiler/cmd/ergo/test_cmd.ergo ./cmd/ergo TestCmdExternBodiesKeepOnlyErgoRows
git checkout -q -- ergo.cases
git status --short
