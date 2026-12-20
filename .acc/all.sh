R=$PWD
D=$(mktemp -d /tmp/acc.XXXXXX)
sh .acc/done.sh > $D/done 2>&1; echo "DONE exit $?"; tail -n 3 $D/done
(cd compiler && ../bin/ergo-self verify mutants --help 2>&1 | head -n 25)
for i in 1 2 3 4 5 6; do sh .acc/a$i.sh > $D/a$i 2>&1; echo "ACCEPT $i exit $?"; tail -n 3 $D/a$i | cut -c1-300; done
cd $R/std; for p in ./llm ./llm/memory ./llm/recorded; do ERGO_STD=$R/std timeout 1200 $R/bin/ergo-self test --fresh -j 1 $p > $D/s 2>&1; echo "PKG $p exit $? ok=$(grep -c '^ok ' $D/s) fail=$(grep -c '^FAIL ' $D/s) refused=$(grep -c '^REFUSED ' $D/s) coerce=$(grep -c 'coerce: SinkFailed' $D/s)"; grep -E '^(FAIL|REFUSED) ' $D/s | cut -c1-220 | head -n 12; done
cd $R; git status --short
