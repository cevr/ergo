set +e
D=/data/tmp/tmp.0gzRhm3O4n
cd ~/ergo/compiler
date -u +%T
ERGO_STD=$HOME/ergo/std ERGO_CACHE=/tmp/nn-c XDG_CACHE_HOME=/tmp/nn-c/x HOME=/tmp/nn-c/h ERGO_IRC=/tmp/nn-c/irc ERGO_BUILD=full $D/s2 build -o /tmp/nb2-s2 ./nb2/cmd/nb2 > /tmp/nn.log 2>&1; echo "BUILD $? $(tail -3 /tmp/nn.log | tr '\n' ' ' | cut -c1-300)"
date -u +%T
rm -rf /tmp/nnc; /tmp/nb2-s2 corpus -o /tmp/nnc -std $HOME/ergo/std -pkg mini=$HOME/ergo/.unit-mini/a/prog.ergo > /tmp/nnc.log 2>&1; echo "CORPUS $?"; tail -5 /tmp/nnc.log | cut -c1-300
ls /tmp/nnc | head; cat /tmp/nnc/mini.nb2; [ -x /tmp/nnc/mini.native.rc ] && { /tmp/nnc/mini.native.rc; echo "rc-run exit $?"; }
