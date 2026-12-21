cd compiler; ../bin/ergo fmt ./eval >/dev/null 2>&1; ../bin/ergo fmt --check ./eval > /tmp/f.txt 2>&1; echo "FMT $?"
