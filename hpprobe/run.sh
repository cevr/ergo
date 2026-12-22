cd "$(dirname "$0")" || exit 3
R=$(cd .. && pwd)
o=$(mktemp -d /tmp/hp.XXXXXX)
for d in */; do n=${d%/}
g=$($R/bin/ergo build -fallback=on -o $o/g_$n ./$n > $o/ge 2>&1 && timeout 10 $o/g_$n 2>&1 || grep 'message\|"line"\|column' $o/ge)
s=$(CI=1 ERGO_STD=$R/std $R/bin/ergo-self build -o $o/s_$n ./$n > $o/se 2>&1 && timeout 10 $o/s_$n 2>&1 || cat $o/se)
t=$(CI=1 ERGO_STD=$R/std $R/bin/ergo-self run ./$n 2>&1)
echo "== $n"; echo "GO:   $(echo "$g" | head -4 | tr '\n' '~' | cut -c1-300)"; echo "SELF: $(echo "$s" | grep -v 'embed.File' | head -4| tr '\n' '~' | cut -c1-330)"; [ "$s" = "$t" ] && echo "RUN = SELF" || echo "RUN:  $(echo "$t" | grep -v embed.File | head -4| tr '\n' '~' | cut -c1-300)"
done
