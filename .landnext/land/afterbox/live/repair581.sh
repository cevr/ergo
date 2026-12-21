#!/bin/sh
# repair581.sh (2026-12-18, the root's note 16:16Z): table 581 ran before item.sh put a line's tee'd file into its own log; append each
# rows-*.log to the log of the line that wrote it (named in the line's text), once. No line reruns.
A=/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10-hel/land/async; N=581
j=0; while IFS= read -r row; do j=$((j+1)); rf=$(printf '%s' "$row" | cut -f3- | grep -o 'rows-[A-Za-z0-9_.-]*\.log' | head -n 1); [ -n "$rf" ] || continue
  grep -q -F -e "--- $rf (" "$A/$N-logs/$j.log" 2> /dev/null && continue
  { printf '\n--- %s (the file this line wrote with tee; it comes back beside this log too) ---\n' "$rf"; cat "$A/$N-logs/$rf" 2> /dev/null || echo "(no such file: the line wrote nothing before its end)"; } >> "$A/$N-logs/$j.log"; echo "line $j: $rf appended"; done < "$A/$N.tsv"
