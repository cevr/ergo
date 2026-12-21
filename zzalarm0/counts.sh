# usage: sh zzalarm0/counts.sh TAG [done]
tag=$1
out=$(pwd)/zzalarm0/counts-$tag.txt
: > "$out"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
if [ "$2" = done ]; then sh -c "$(cat /dev/null)"; fi
run() { # route dir pkg
  r=$1; d=$2; p=$3
  (cd "$d" && timeout 1500 "$r" test --fresh -j 2 "$p" 2>&1) | grep -aE '^(ok|FAIL|REFUSED|SKIP|skip|PASS|panic)' | cut -c1-220 | sed "s|^|$(basename $r) $d/$p: |" >> "$out"
}
for p in actor cache civil cron exec gostd/src/time http jobs kv llm log machines metric process proof proof/memory ratelimit ratelimit/memory sql stream sync task testing time timeout trace ui uuid workflow; do
  run ../bin/ergo-self std ./$p
  run ../bin/ergo std ./$p
done
run ../bin/ergo-self compiler ./nb2/interp
run ../bin/ergo-self compiler ./nb2/fromcheck
run ../../bin/ergo-self examples/lookup ./...
run ../../bin/ergo examples/lookup ./...
echo "lines $(wc -l < "$out")"
grep -c '^ergo-self.*: ok' "$out"; grep -c '^ergo .*: ok' "$out"
