set -x
root=$PWD
(cd compiler && ../bin/ergo build -o /tmp/nb2probe ./nb2/cmd/nb2) || exit 1
m=$(mktemp -d /tmp/modXXXX)
printf 'module probe\n' > "$m/ergo.mod"
for n in lent_head lent_tail lent_field lent_pass; do mkdir -p "$m/$n"; cp conformance/agree/$n.ergo "$m/$n/$n.ergo"; done
for n in lent_head lent_tail lent_field lent_pass; do /tmp/nb2probe unique-sites -std "$root/std" "$m" ./$n; done
(cd compiler && /tmp/nb2probe unique-sites -std "$root/std" . ./...) 2>&1 | tail -3
(cd std && /tmp/nb2probe unique-sites -std "$root/std" . ./...) 2>&1 | tail -3
