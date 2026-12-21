R=$(pwd)
B=2eb84720e1
FILES="compiler/nativert/ergo_task_fiber.c compiler/nativert/prebuilt_linux_amd64.ergo compiler/nativert/prebuilt_linux_amd64_hosted.ergo compiler/nativert/prebuilt_linux_arm64.ergo compiler/nativert/prebuilt_linux_arm64_hosted.ergo compiler/nativert/prebuilt_darwin_arm64_live.ergo"
O=$(mktemp -d /tmp/stt7.XXXXXX)
for f in $FILES; do git show $B:$f > $f; done
(cd compiler && ../bin/ergo build -o "$O/nb2-base" ./cmd/ergo-nb2) || echo "base nb2 build failed"
git checkout HEAD -- $FILES
(cd compiler && ../bin/ergo build -o "$O/nb2-head" ./cmd/ergo-nb2) || echo "head nb2 build failed"
git status --short
for p in zzsqlA zzsqlB; do mkdir std/$p && cp .stt-progs/$p.ergo std/$p/main.ergo; done
for side in base head; do
  for p in zzsqlA zzsqlB; do
    (cd std && "$O/nb2-$side" build -o "$O/$p-$side" ./$p) > "$O/b.log" 2>&1 || { echo "$side $p BUILD FAIL: $(tail -n 2 $O/b.log | tr '\n' ' ' | cut -c1-250)"; continue; }
    timeout 60 "$O/$p-$side" > "$O/r.log" 2>&1 < /dev/null; e=$?
    echo "$side $p exit $e: $(tail -n 1 $O/r.log | cut -c1-200)"
  done
done
for p in zzsqlA zzsqlB; do rm -r std/$p; done
rm -r .stt-progs
git status --short
