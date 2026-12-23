# slice.sh <tree> <k> <n>: one SWEEP7 slice; runs in the lane's VM from the tree's top. .sweep7/pkgs holds its packages.
t=$1; k=$2; n=$3; R=$PWD
echo "TIP $(git rev-parse --short=10 HEAD^) SLICE $t $k of $n"
echo "BOX nproc $(nproc) memkb $(awk '/MemTotal/{print $2}' /proc/meminfo) start $(date -u +%FT%TZ)"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo); b=$?; echo "BUILD exit $b $(date -u +%FT%TZ)"
[ $b = 0 ] || exit 3
[ "$t" = std ] && export ERGO_STD=$R/std
export XDG_RUNTIME_DIR=${XDG_RUNTIME_DIR:-/run/user/$(id -u)}
SC="systemd-run --user --scope -q -p MemoryMax=15G -p MemorySwapMax=0"
if $SC -p OOMPolicy=continue true 2>/tmp/sc.err; then SC="$SC -p OOMPolicy=continue --"; echo "BOUND scope 15G"; elif $SC true 2>/tmp/sc.err; then SC="$SC --"; echo "BOUND scope 15G (no OOMPolicy)"; else SC=""; echo "BOUND none: $(head -c 200 /tmp/sc.err)"; fi
cd $R/$t
echo "PKGS-IN-TREE $(find . -name '*.ergo' -not -path '*/testdata/*' -printf '%h\n' | sort -u | wc -l)"
echo "PKGS-IN-SLICE $(wc -l < $R/.sweep7/pkgs)"
while read p; do
  m=$p; while [ "$m" != "." ] && [ ! -f "$R/$t/$m/ergo.mod" ]; do m=$(dirname "$m"); done
  [ -f "$R/$t/$m/ergo.mod" ] || { echo "PKG $t/$p exit NOMOD ok 0 fail 0 panic 0 refused 0 skip 0 secs 0"; continue; }
  rel=./$(realpath --relative-to="$R/$t/$m" "$R/$t/$p")
  t0=$(date +%s); : > /tmp/peak
  ( cd "$R/$t/$m" && $SC sh -c 'timeout 600 "$@"; rc=$?; cat /sys/fs/cgroup$(cut -d: -f3- /proc/self/cgroup | tail -n 1)/memory.peak > /tmp/peak 2>/dev/null; exit $rc' x $R/bin/ergo-self test --fresh -j 1 "$rel" ) > /tmp/one.log 2>&1 < /dev/null
  rc=$?; t1=$(date +%s)
  f=$(grep -a -c -E '^FAIL ' /tmp/one.log); pn=$(grep -a -c -E 'panic|index out of range' /tmp/one.log); rf=$(grep -a -c -E 'refused:|^REFUSED' /tmp/one.log); sk=$(grep -a -c -E '^skip ' /tmp/one.log); ok=$(grep -a -c -E '^ok ' /tmp/one.log)
  echo "PKG $t/$p exit $rc ok $ok fail $f panic $pn refused $rf skip $sk secs $((t1 - t0)) peakmb $(( $(cat /tmp/peak 2>/dev/null || echo 0) / 1048576 ))"
  grep -a -v -E '^ok |^PASS|^$' /tmp/one.log | cut -c1-420 | head -n 300 | sed "s#^#L $t/$p :: #"
  [ $rc = 0 ] || [ -s /tmp/one.log ] || echo "L $t/$p :: (no output, exit $rc)"
done < $R/.sweep7/pkgs
echo "SLICE-END $t $k $(date -u +%FT%TZ)"
