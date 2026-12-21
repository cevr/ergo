R=$PWD
cd "$R"; sh "$R/.rtwacc/acc1.sh" > /tmp/acc1 2>&1; e=$?; echo "ACCEPT 1 exit $e: $(tail -n 3 /tmp/acc1 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc2.sh" > /tmp/acc2 2>&1; e=$?; echo "ACCEPT 2 exit $e: $(tail -n 3 /tmp/acc2 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc3.sh" > /tmp/acc3 2>&1; e=$?; echo "ACCEPT 3 exit $e: $(tail -n 3 /tmp/acc3 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc4.sh" > /tmp/acc4 2>&1; e=$?; echo "ACCEPT 4 exit $e: $(tail -n 3 /tmp/acc4 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc5.sh" > /tmp/acc5 2>&1; e=$?; echo "ACCEPT 5 exit $e: $(tail -n 3 /tmp/acc5 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc6.sh" > /tmp/acc6 2>&1; e=$?; echo "ACCEPT 6 exit $e: $(tail -n 3 /tmp/acc6 | tr '\n' ' ' | cut -c1-400)"
cd "$R"; sh "$R/.rtwacc/acc7.sh" > /tmp/acc7 2>&1; e=$?; echo "ACCEPT 7 exit $e: $(tail -n 3 /tmp/acc7 | tr '\n' ' ' | cut -c1-400)"
cd "$R/compiler" && ../bin/ergo-self verify mutants --fresh -k "^interp-hostroot-" ./nb2/interp > /tmp/mut 2>&1; echo "MUT exit $?: $(tail -n 4 /tmp/mut | tr '\n' ' ' | cut -c1-500)"
