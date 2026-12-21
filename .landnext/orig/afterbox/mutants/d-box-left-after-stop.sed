# mutant (d): a box left behind after a stop: a stopped slot no longer removes its box, nor does after.sh's cleanup
# file: after.sh
# file: box/slot.sh
s#^ab_rm() { instabox rm "\$1" --yes > /dev/null 2>&1;#ab_rm() { :;#
s#rmbox; exit 143; }#exit 143; }#
