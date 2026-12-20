#!/bin/sh
# The entries of conformance/check that ergo.work's task gate-checker-corpus
# hands to "ergo-self check --want", one per line: a module case (a folder
# holding an ergo.mod) is one entry, its root, and its package folders are
# none; every other folder holding a .ergo file is a fixture folder, its
# own entry. It leaves out conformance/check/reject (the task names it
# first) and the entries of check-want-not-yet.txt, and fails when a .ergo
# file belongs to no entry or to two, printing the count line on stderr.
set -eu
export LC_ALL=C
t=$(mktemp -d /tmp/check-want-entries.XXXXXX)
find conformance/check -name '*.ergo' | sort > "$t/files"
find conformance/check -name ergo.mod | sed 's|/ergo.mod$||' | sort > "$t/mods"
awk 'NR == FNR { mod[$0] = 1; next } { d = $0; sub("/[^/]*$", "", d); e = d; for (u = d; u != "conformance/check"; sub("/[^/]*$", "", u)) if (u in mod) e = u; print e }' "$t/mods" "$t/files" | sort -u > "$t/entries"
while read -r e; do if grep -qx "$e" "$t/mods"; then find "$e" -name '*.ergo'; else find "$e" -maxdepth 1 -name '*.ergo'; fi; done < "$t/entries" | sort > "$t/owned"
unowned=$(sort -u "$t/owned" | comm -23 "$t/files" - | wc -l)
twice=$(uniq -d "$t/owned" | wc -l)
m=$(comm -12 "$t/entries" "$t/mods" | wc -l)
echo "entries $(wc -l < "$t/entries") ($m module cases, $(($(wc -l < "$t/entries") - m)) fixture folders), files $(wc -l < "$t/files"), unowned $unowned, twice $twice" >&2
awk -F '\t' 'NR == FNR { skip[$1] = 1; next } $0 != "conformance/check/reject" && !skip[$0]' scripts/land/check-want-not-yet.txt "$t/entries"
rm -r "$t"
[ "$unowned" -eq 0 ] && [ "$twice" -eq 0 ]
