R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
(cd std && ../bin/ergo fmt ./datafile); echo "FMT $?"
(cd std && ../bin/ergo test --fresh ./datafile 2>&1 | tail -n 5); echo "STDTEST done"
for f in jsonc json5; do (cd conformance/check/accept/selfhostcheck/mapped_datafile/$f && $R/bin/ergo check ./... >/dev/null 2>&1); echo "GOCHECK $f $?"; (cd conformance/check/accept/selfhostcheck/mapped_datafile/$f && ERGO_STD=$R/std $R/bin/ergo-self check ./... 2>&1 | tail -n 2); echo "SELFCHECK $f $?"; done
(cd std && ../bin/ergo-self verify mutants --check-apply ./datafile 2>&1 | tail -n 3); echo "CHECKAPPLY done"
bin/ergo-self verify mutants --help 2>&1 | head -n 30
