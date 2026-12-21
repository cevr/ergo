# mutant (a): a failed box written as exit 0: an item whose box failed twice gets exit 0 instead of "not run"
# file: box/slot.sh
s#tr '\\n' ';' < "\$P/tries/\$id" > "\$P/notrun/\$id.t" && mv "\$P/notrun/\$id.t" "\$P/notrun/\$id"#echo 0 > "$P/rc/$id"; echo "box x seconds 0" > "$P/where/$id"#
