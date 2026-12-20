cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && cd ../zprobe/a && ../../bin/ergo-self check . ; echo rc=$?
