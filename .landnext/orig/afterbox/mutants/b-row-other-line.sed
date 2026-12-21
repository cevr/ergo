# mutant (b): a row filed under another line's number: row J takes the exit of line J+1 (wrapping)
# file: after.sh
s#printf '%s\\t%s\\t%s\\n' "\$(cat "\$P/rc/line-\$j")"#printf '%s\\t%s\\t%s\\n' "$(cat "$P/rc/line-$((j % k + 1))" 2> /dev/null)"#
