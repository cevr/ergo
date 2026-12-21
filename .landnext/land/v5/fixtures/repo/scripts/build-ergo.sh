#!/bin/sh
# stub scripts/build-ergo.sh of the scratch tree: builds nothing real, leaves its mark "script <arguments>" in $STUB_BUILDS, writes stub binaries.
echo "script $*" >> "${STUB_BUILDS:-/dev/null}"
[ -e NOBUILD ] && { echo "stub build-ergo.sh: NOBUILD" >&2; exit 1; }
mkdir -p bin; for b in ergo $([ "$1" = --only-stage0 ] || echo ergo-self); do printf '#!/bin/sh\necho stub %s\n' $b > bin/$b; chmod +x bin/$b; done
