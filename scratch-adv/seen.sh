bin/ergo-nb2 build -o /tmp/seen scratch-adv/seen/main.ergo || { (cd compiler && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2) && bin/ergo-nb2 build -o /tmp/seen scratch-adv/seen/main.ergo; }
/tmp/seen; echo "seen exit $?"
