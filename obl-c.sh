set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root . > /tmp/hyg.log 2>&1; echo HYGIENE-EXIT $?; tail -n 2 /tmp/hyg.log
sh obl-done.cmd; echo DONE-EXIT $?
