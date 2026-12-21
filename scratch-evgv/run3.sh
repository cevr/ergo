R=$PWD
sh scratch-evgv/acc1.sh > /tmp/acc1.log 2>&1; echo "ACCEPT 1 exit $?: $(tail -n 2 /tmp/acc1.log | tr '\n' ' ' | cut -c1-300)"
sh scratch-evgv/acc2.sh > /tmp/acc2.log 2>&1; echo "ACCEPT 2 exit $?: $(tail -n 2 /tmp/acc2.log | tr '\n' ' ' | cut -c1-300)"
sh scratch-evgv/acc3.sh > /tmp/acc3.log 2>&1; echo "ACCEPT 3 exit $?: $(tail -n 2 /tmp/acc3.log | tr '\n' ' ' | cut -c1-300)"
sh scratch-evgv/acc4.sh > /tmp/acc4.log 2>&1; echo "ACCEPT 4 exit $?: $(tail -n 2 /tmp/acc4.log | tr '\n' ' ' | cut -c1-300)"
sh scratch-evgv/acc5.sh > /tmp/acc5.log 2>&1; echo "ACCEPT 5 exit $?: $(tail -n 2 /tmp/acc5.log | tr '\n' ' ' | cut -c1-300)"
(cd compiler && ../bin/ergo-self verify mutants --fresh -k '^eval-slices-transform-types-its-result-by-its-input$' ./eval > /tmp/mut.log 2>&1; echo "MUTANT exit $?"; tail -n 5 /tmp/mut.log)
sh scratch-evgv/partdone.cmd > /tmp/pd.log 2>&1; echo "PARTDONE exit $?"; tail -n 6 /tmp/pd.log
sh scratch-evgv/fulldone.cmd > /tmp/fd.log 2>&1 || true; echo FULLDONE; tail -n 8 /tmp/fd.log
