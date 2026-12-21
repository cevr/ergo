#!/bin/sh
# run-skip.sh LINE O: may batch-acceptC.sh skip the accept LINE, a "scripts/mutants -fresh" line, because the shared
# step already judged its rows fresh? Exit 0 and print the reason only when ALL hold: the line's package P is in O/rows.ok
# (the shared step judged P's new rows green), the line selects rows by a plain "-run '^(a|b|c)$'" (or '^a$') of names,
# and EVERY name it selects is a row the shared step judged (a line "P name" in O/rows.okrows: new against the base).
# Exit 1 (print why) otherwise: a line naming one old row, a line with no -run (it judges every row of P), or a -run that
# is not a plain list of names is run. (batch-accept.sh before it skipped on the package alone: its line 13.)
s=$1; O=$2
case "$s" in *"scripts/mutants -fresh"*) ;; *) echo "not a scripts/mutants -fresh line"; exit 1;; esac
p=""; while read -r q; do [ -n "$q" ] || continue; case "$s" in *" $q"|*" $q "*) p=$q;; esac; done < "$O/rows.ok"
[ -n "$p" ] || { echo "its package's new rows were not judged green in the shared step"; exit 1; }
re=$(printf '%s\n' "$s" | sed -n "s/.*[[:space:]]-run[[:space:]][[:space:]]*\([^[:space:]]*\).*/\1/p" | tr -d "'\"\\\\")
[ -n "$re" ] || { echo "no -run: the line judges every row of $p"; exit 1; }
body=$(printf '%s\n' "$re" | sed -n 's/^^(\(.*\))\$$/\1/p; t; s/^^\([^()|]*\)\$$/\1/p')
[ -n "$body" ] || { echo "its -run $re is not a plain list of names"; exit 1; }
case "$body" in *[!A-Za-z0-9_.\|-]*) echo "its -run $re is not a plain list of names"; exit 1;; esac
old=""; for n in $(printf '%s\n' "$body" | tr '|' ' '); do grep -q -F -x -e "$p $n" "$O/rows.okrows" 2>/dev/null || old="$old $n"; done
[ -z "$old" ] || { echo "it names rows the shared step did not judge (old against the base):$old"; exit 1; }
echo "every row it names ($body) is new against the base and was judged fresh in the shared step"; exit 0
