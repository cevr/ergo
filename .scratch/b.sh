R=$PWD
[ -x bin/nb2-head ] || (cd compiler && ../bin/ergo build -o ../bin/nb2-head ./cmd/ergo-nb2)
cd "$R/.scratch/bp"
for v in base head; do [ -x "$R/bin/nb2-$v" ] || { echo "no nb2-$v"; continue; }; ERGO_STD="$R/std" "$R/bin/nb2-$v" build -o /tmp/mp-$v ./cmd/mutp 2>&1 | tail -n 5 | cut -c1-500; echo "$v:"; timeout 20 /tmp/mp-$v; done
echo go:; "$R/bin/ergo" run ./cmd/mutp 2>&1 | tail -n 5 | cut -c1-500
cd "$R/compiler"
for p in ergo-nb2 ergo; do s=$(date +%s); ERGO_STD="$R/std" timeout 1500 "$R/bin/nb2-head" build -o /tmp/self-$p ./cmd/$p > /tmp/sb-$p 2>&1; echo "NB2BUILD $p $? $(( $(date +%s) - s ))s"; tail -n 5 /tmp/sb-$p | cut -c1-500; done
cd "$R"; sh .scratch/kbh.sh
