#!/bin/sh
# Temporary (NB-5A r6): runs $1 under lldb until it crashes (at most 5
# tries, each bounded by an alarm), and prints the crashed thread's frames
# and the program's last line, each prefixed so mac-nativert.sh shows them.
bin=$1
for try in 1 2 3 4 5; do
  TSAN_OPTIONS=handle_segv=0:handle_abort=0 perl -e 'alarm 240; exec @ARGV' lldb --batch -o run -k "bt 24" -k "kill" -- ./$bin > diag.out 2>&1
  if grep -q "stop reason" diag.out; then
    echo "Error try $try crashed"
    grep "stop reason" diag.out | head -1 | cut -c1-200 | sed 's/^/Error /'
    grep -v "frame #\|stop reason\|^(lldb)\|^Process\|^Current exec\|^Executable\|^\* thread\|^    frame" diag.out | grep -v '^\s*$' | tail -1 | cut -c1-200 | sed 's/^/Error last: /'
    grep "frame #" diag.out | sed 's/^[ *]*frame #\([0-9]*\): 0x[0-9a-f]* /\1 /' | cut -c1-200 | head -17 | sed 's/^/Error /'
    exit 0
  fi
  echo "Error try $try: no crash"
  tail -2 diag.out | cut -c1-200
done
