o=$(mktemp -d /tmp/opencode/fx.XXXXXX)
GOMAXPROCS=6 sh compiler/nb2/nb2fixpoint.sh "$o/fp" > "$o/log" 2>&1; echo "FIXPOINT exit $?"; tail -n 5 "$o/log" | cut -c1-300
ls -l "$o/fp" 2>/dev/null | head
for s in s2 s3; do [ -f "$o/fp/$s" ] && echo "$s bytes $(wc -c < "$o/fp/$s") nb2syms $(nm "$o/fp/$s" 2>/dev/null | grep -c ' nb2\.') funcsyms $(nm "$o/fp/$s" 2>/dev/null | grep -c -i ' t ')"; done
