d=$(mktemp -d /tmp/u8p.XXXXXX)
cd compiler && ../bin/ergo build -o "$d/ergo-nb2" ./cmd/ergo-nb2 || exit 3
cd ../std && "$d/ergo-nb2" test -k "(^|[.])DefectInMaskNeverCutsCleanupAndUnlocksRef\$" ./sync 2>&1 | grep -v '^ *"' | cut -c1-600 | tail -25
