set -u
R=$PWD
cd compiler
run_cmd() {
  tmp=$(mktemp -d); export ERGO_CACHE="$tmp/cache"
  (cd $R/compiler && ../bin/ergo build -o "$tmp/self" ./cmd/ergo) >/dev/null 2>&1 || echo build-failed
  (cd $R/std && ERGO_STD=$R/std "$tmp/self" test --fresh -j 1 ./toml >"$tmp/out" 2>&1)
  if grep -q 'no native for extern toml.fromJSON' "$tmp/out"; then echo "command:test-extern-rows FAILS: $(grep -c 'no native for extern toml.fromJSON' $tmp/out) refusal line(s) of toml.fromJSON"; else echo "command:test-extern-rows passes"; fi; grep -a -c "no native for extern" "$tmp/out"; tail -n 5 "$tmp/out" | cut -c1-250; ls -la "$tmp/self"
}
cp ../.mut/cmd-ergo-test-rows-not-passed cmd/ergo/test_cmd.ergo
echo "== rows-not-passed mutant in"; run_cmd
git checkout -q -- cmd/ergo/test_cmd.ergo
git checkout -q -- ergo.cases
git status --short
