cd compiler && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2 && cd .. || exit 9
bin/ergo-nb2 build -o /tmp/five scratch-adv/five/main.ergo || bin/ergo-nb2 build -o /tmp/five scratch-adv/five
timeout 20 /tmp/five; echo "five exit $?"
bin/ergo run scratch-adv/five/main.ergo 2>&1 | tail -3
which gdb || sudo -n apt-get install -y -q gdb > /dev/null 2>&1
which gdb && timeout 60 gdb -q -batch -x scratch-adv/trace.gdb /tmp/five 2>&1 | tail -60
nm /tmp/five | grep -c ergo_timeline
