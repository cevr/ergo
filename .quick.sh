(cd compiler && ../bin/ergo fmt --check ./eval && ../bin/ergo lint ./eval) 2>&1 | tail -n 20; echo QUICK $?
sh .guard.sh
