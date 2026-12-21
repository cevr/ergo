R=$PWD
F="compiler/nativert/ergo_mapped.c compiler/nb2/interp/mapped.ergo compiler/nb2/interp/testdata/mutants.json compiler/nativert/prebuilt_darwin_arm64_live.ergo compiler/nativert/prebuilt_linux_amd64.ergo compiler/nativert/prebuilt_linux_amd64_hosted.ergo compiler/nativert/prebuilt_linux_arm64.ergo compiler/nativert/prebuilt_linux_arm64_hosted.ergo"
for f in $F; do git show d8ce20b0f7:$f > $f; done
git diff --stat d8ce20b0f7 | tail -n 1
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 9
cd std; ERGO_STD="$R/std" CI=1 timeout 3000 "$R/bin/ergo-self" test --fresh -j 2 ./fs > /tmp/fs-base 2>&1 < /dev/null; echo "FS_BASE_EXIT $?"
printf "fs-base ok %s FAIL %s REFUSED %s\n" "$(grep -a -c '^ok ' /tmp/fs-base)" "$(grep -a -c '^FAIL ' /tmp/fs-base)" "$(grep -a -c '^REFUSED ' /tmp/fs-base)"
grep -a '^FAIL ' /tmp/fs-base | cut -c1-200
cd "$R"; git checkout HEAD -- $F; git status --short
