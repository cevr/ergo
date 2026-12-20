set -u
cd "$(git rev-parse --show-toplevel)"
git checkout -- compiler/ergo.cases 2>/dev/null
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
cd compiler
../bin/ergo-self verify mutants --check-apply ./cmd/ergo 2>&1 | tail -n 2; echo CA1=$?
../bin/ergo-self verify mutants --check-apply ./mutants 2>&1 | tail -n 2
../bin/ergo-self verify mutants --fresh -k ':(cmd-ergo-mutants-refused-nonzero-kills|selfhost-mutants-report-timeout-unjudged) ' ./cmd/ergo 2>&1 | grep -a -E '^(summary|unjudged|  )' | head
../bin/ergo-self verify mutants --fresh -k ':selfhost-mutants-report-timeout-unjudged ' ./mutants 2>&1 | grep -a -E '^(summary|unjudged|  )' | head
../bin/ergo test --fresh -j 2 ./cmd/ergo > /tmp/t.out 2>&1; echo T=$?
grep -a -E '^(FAIL|--- FAIL)' /tmp/t.out | cut -c1-300 | head -20
cd ..
git diff --stat
