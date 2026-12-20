cd compiler || exit 3
d=$(mktemp -d /tmp/lp.XXXXXX)
../bin/ergo build -go-text $d/go -o $d/evaldump ./cmd/evaldump || exit 4
awk '/^func /{f=$0} /Clone(Program|ValArena)[_A-Za-z0-9]*\(/{ if ($0 !~ /^func /) print NR": "substr(f,1,110)" :: "substr($0,1,160)}' $d/go/main.go | grep -v "^.*func ergo__Clone" | head -120
echo ---defs
grep -n "^func .*Clone\(Program\|ValArena\)" $d/go/main.go | head
