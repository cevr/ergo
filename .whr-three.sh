R=$(pwd)
mkdir -p /tmp/whrhead
mkdir -p /tmp/whrhead/$(dirname compiler/eval/law_runner.ergo) && cp compiler/eval/law_runner.ergo /tmp/whrhead/compiler/eval/law_runner.ergo && cp .whr-base/compiler/eval/law_runner.ergo compiler/eval/law_runner.ergo
mkdir -p /tmp/whrhead/$(dirname compiler/eval/cases.ergo) && cp compiler/eval/cases.ergo /tmp/whrhead/compiler/eval/cases.ergo && cp .whr-base/compiler/eval/cases.ergo compiler/eval/cases.ergo
mkdir -p /tmp/whrhead/$(dirname compiler/eval/witness.ergo) && cp compiler/eval/witness.ergo /tmp/whrhead/compiler/eval/witness.ergo && cp .whr-base/compiler/eval/witness.ergo compiler/eval/witness.ergo
mkdir -p /tmp/whrhead/$(dirname compiler/check/facts/refine.ergo) && cp compiler/check/facts/refine.ergo /tmp/whrhead/compiler/check/facts/refine.ergo && cp .whr-base/compiler/check/facts/refine.ergo compiler/check/facts/refine.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self-base ./cmd/ergo) || echo BASEBUILD-FAILED
cp /tmp/whrhead/compiler/eval/law_runner.ergo compiler/eval/law_runner.ergo
cp /tmp/whrhead/compiler/eval/cases.ergo compiler/eval/cases.ergo
cp /tmp/whrhead/compiler/eval/witness.ergo compiler/eval/witness.ergo
cp /tmp/whrhead/compiler/check/facts/refine.ergo compiler/check/facts/refine.ergo
git status --short | head
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || echo HEADBUILD-FAILED
(cd compiler && echo "== ergo-self-base compiler ./lint LawIgnoresParameterFindsUnusedAndAdmitsReads" && timeout 1200 $R/bin/ergo-self-base test --fresh -k "LawIgnoresParameterFindsUnusedAndAdmitsReads\$" ./lint 2>&1 | grep -a -E "^(ok|FAIL|REFUSED|panic|skip)" | cut -c1-260 | head -3)
(cd compiler && echo "== ergo-self compiler ./lint LawIgnoresParameterFindsUnusedAndAdmitsReads" && timeout 1200 $R/bin/ergo-self test --fresh -k "LawIgnoresParameterFindsUnusedAndAdmitsReads\$" ./lint 2>&1 | grep -a -E "^(ok|FAIL|REFUSED|panic|skip)" | cut -c1-260 | head -3)
(cd modules/work && echo "== ergo-self-base modules/work ./sh NonZeroRunnerStatusFailsHook" && timeout 1200 $R/bin/ergo-self-base test --fresh -k "NonZeroRunnerStatusFailsHook\$" ./sh 2>&1 | grep -a -E "^(ok|FAIL|REFUSED|panic|skip)" | cut -c1-260 | head -3)
(cd modules/work && echo "== ergo-self modules/work ./sh NonZeroRunnerStatusFailsHook" && timeout 1200 $R/bin/ergo-self test --fresh -k "NonZeroRunnerStatusFailsHook\$" ./sh 2>&1 | grep -a -E "^(ok|FAIL|REFUSED|panic|skip)" | cut -c1-260 | head -3)
(cd modules/work && echo "== ergo-self-base modules/work ./system UnsupportedSaysOneLine" && timeout 1200 $R/bin/ergo-self-base test --fresh -k "UnsupportedSaysOneLine\$" ./system 2>&1 | grep -a -E "^(ok|FAIL|REFUSED|panic|skip)" | cut -c1-260 | head -3)
(cd modules/work && echo "== ergo-self modules/work ./system UnsupportedSaysOneLine" && timeout 1200 $R/bin/ergo-self test --fresh -k "UnsupportedSaysOneLine\$" ./system 2>&1 | grep -a -E "^(ok|FAIL|REFUSED|panic|skip)" | cut -c1-260 | head -3)
mkdir -p whrnw/p && printf 'module whrnw\n' > whrnw/ergo.mod && printf 'law NoWhere(a int, b int, s string) {\n\ta < 1000000\n}\n' > whrnw/p/p.ergo
for b in ergo-self-base ergo-self; do (cd whrnw && echo "== $b NoWhere" && $R/bin/$b test --fresh ./p 2>&1 | grep -a -E "^(ok|FAIL)" | head -2); done
rm -r whrnw .whr-base bin/ergo-self-base
