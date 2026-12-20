set -u
cd "$(git rev-parse --show-toplevel)"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
bin/ergo-self verify hygiene --root . > /tmp/h.out 2>&1; echo HYG=$?; tail -n 3 /tmp/h.out | cut -c1-300
go run ./scripts/residue > /tmp/r.out 2>&1; echo RESIDUE=$?; tail -n 2 /tmp/r.out
git show bd4d400252:compiler/cmd/ergo/mutants_cmd.ergo > compiler/cmd/ergo/mutants_cmd.ergo
git show bd4d400252:compiler/mutants/report.ergo > compiler/mutants/report.ergo
(cd compiler && ../bin/ergo test --fresh -k '(ConformFindsTheFirstRejectedStep|GetwdIsAbsolute)' ./cmd/ergo 2>&1 | grep -a -E '^(FAIL|ok|PASS)' | cut -c1-200); echo BASE_DONE
git checkout HEAD -- compiler/cmd/ergo/mutants_cmd.ergo compiler/mutants/report.ergo compiler/ergo.cases
git status --short
