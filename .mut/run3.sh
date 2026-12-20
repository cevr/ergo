set -u
R=$PWD
tmp=$(mktemp -d); export ERGO_CACHE="$tmp/cache"
(cd $R/compiler && ../bin/ergo build -o "$tmp/self" ./cmd/ergo) >/dev/null 2>&1 || echo build-failed
cd $R/std && ERGO_STD=$R/std "$tmp/self" test --fresh -j 1 ./toml > "$tmp/out" 2>&1; grep -a -v "^ok law [A-Za-z]* ([0-9]* cases)$" "$tmp/out" | cut -c1-250 | head -20
cd $R/std && ERGO_STD=$R/std "$tmp/self" test --fresh -j 1 ./rpc > "$tmp/out2" 2>&1; grep -a -c "(evaluated)" "$tmp/out2"; grep -a -i "native\|rpc\.request\|TagOf" "$tmp/out2" | cut -c1-250 | head
