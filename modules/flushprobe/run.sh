# from the root: user time of each loop, three runs
export ERGO_STD="$(pwd)/std"; R=$(pwd); W=$(mktemp -d /tmp/fc.XXXXXX); export LD_LIBRARY_PATH="$W"
cc -O2 -shared -fPIC -o "$W/libfp.so" modules/flushprobe/fp.c
cc -O2 -shared -fPIC -o "$W/libfp.so" modules/flushprobe/fp.c
for k in call text; do
  mkdir "$W/$k"; cp modules/flushprobe/ergo.mod "$W/libfp.so" "$W/$k/"; cp "modules/flushprobe/$k.txt" "$W/$k/main.ergo"
  (cd "$W/$k" && "$R/bin/ergo-self" build -o "$W/$k.bin" .) 2>&1 | tail -n 12
  for i in 1 2 3 4 5; do bash -c 'TIMEFORMAT="$1 user %3U s"; time "$2"' x "$k" "$W/$k.bin"; done
done
command -v objdump && objdump -d "$W/call.bin" | grep -B12 -A6 "fp_next\|PLT\|plt" | head -n 40
rm -r "$W"
