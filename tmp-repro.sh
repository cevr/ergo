cd compiler && ../bin/ergo fmt nb2/interp/interp.ergo; ../bin/ergo test --law MapEqualityIsOrderFreeAndValueSensitive ./nb2/interp 2>&1 | tail -15
