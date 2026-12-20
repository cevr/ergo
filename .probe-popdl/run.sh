# probes: interp (ergo-nb2 test), stage 0 (bin/ergo run), compiled (ergo-nb2 build, run under timeout 20: the bound only names a hang)
set -u
d=$(mktemp -d /tmp/probe.XXXXXX)
(cd compiler && ../bin/ergo build -o "$d/ergo-nb2" ./cmd/ergo-nb2) >/dev/null || exit 3
cd .probe-popdl
if [ -z "${NOINTERP:-}" ]; then echo "== interp: $(timeout 600 "$d/ergo-nb2" test ./pr 2>&1 | grep -a -E "^(ok|FAIL|panic)" | cut -c1-200 | tr '\n' ' ')"; fi
for p in ${PROBES:-p1 p2 p3 p4 p5}; do
  echo "== $p stage0: $(timeout 60 ../bin/ergo run ./cmd/$p 2>&1 | tail -n 2 | tr '\n' ' ')"
  if timeout 300 "$d/ergo-nb2" build -o "$d/$p" ./cmd/$p > "$d/$p.b" 2>&1; then
    timeout 20 "$d/$p" > "$d/$p.o" 2>&1; e=$?
    echo "== $p native: $(tail -n 2 "$d/$p.o" | cut -c1-200 | tr '\n' ' ') (exit $e)"
  else
    echo "== $p native build: $(tail -n 3 "$d/$p.b" | cut -c1-300 | tr '\n' ' ')"
  fi
done
