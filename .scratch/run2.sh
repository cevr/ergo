set -x
R=$PWD
cp compiler/nb2/fromcheck/control.ergo .scratch/control.head
git show HEAD:compiler/nb2/fromcheck/control.ergo > compiler/nb2/fromcheck/control.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/nb2-base ./cmd/ergo-nb2) || exit 9
cd compiler && ERGO_STD="$R/std" ../bin/ergo-self test --fresh -j 2 ./nb2/fromcheck 2>&1 | grep -a "ControlFuncValueArgLends\|^ok \|^FAIL\|REFUSED" | head -20; cd "$R"
cp .scratch/control.head compiler/nb2/fromcheck/control.ergo
(cd compiler && ../bin/ergo fmt ./nb2/fromcheck && ../bin/ergo lint ./nb2/fromcheck; echo LINT $?)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/nb2-head ./cmd/ergo-nb2) || exit 9
cd compiler && ERGO_STD="$R/std" ../bin/ergo-self test --fresh -j 2 ./nb2/fromcheck 2>&1 | tail -n 30; cd "$R"
cd .scratch/bp
ERGO_STD="$R/std" "$R/bin/ergo" check ./... ; echo CHECK $?
ERGO_STD="$R/std" "$R/bin/nb2-base" build -o /tmp/bp-base ./cmd/bp; echo B $?; /tmp/bp-base; echo
ERGO_STD="$R/std" "$R/bin/nb2-head" build -o /tmp/bp-head ./cmd/bp; echo H $?; /tmp/bp-head; echo
ERGO_STD="$R/std" "$R/bin/ergo" run ./cmd/bp; echo GO $?
cd "$R"; rm -f .scratch/control.head
