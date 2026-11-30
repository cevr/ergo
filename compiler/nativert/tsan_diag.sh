#!/bin/sh
# Temporary (NB-5A r6): runs $1 (TSan, handle_segv=0, so macOS's crash
# reporter writes the report) until it crashes, at most 5 tries each
# bounded by an alarm, and prints the crashed thread's frames from the
# crash report and the program's last line, each prefixed so
# mac-nativert.sh shows them.
bin=$1
dir=$HOME/Library/Logs/DiagnosticReports
for try in 1 2 3 4 5; do
  t0=$(date +%s)
  TSAN_OPTIONS=handle_segv=0:handle_sigbus=0 script -q diag.out perl -e 'alarm 240; exec @ARGV' ./$bin > /dev/null 2>&1
  st=$?
  if grep -q "SEGV\|DEADLYSIGNAL\|Segmentation\|Bus error\|ThreadSanitizer" diag.out || [ $st -gt 128 ]; then
    echo "Error try $try status $st"
    tr -d '\r' < diag.out | grep -v '^\s*$' | tail -3 | cut -c1-200 | sed 's/^/Error last: /'
    sleep 8
    rep=$(ls -t $dir/${bin}*.ips 2>/dev/null | head -1)
    if [ -n "$rep" ] && [ $(stat -f %m "$rep") -ge $t0 ]; then
      perl -MJSON::PP -e '
        local $/; my $t = <STDIN>; my @p = split /\n/, $t, 2;
        my $j = JSON::PP->new->decode($p[1]);
        print "exc: ", ($j->{exception}{type} // ""), " ", ($j->{exception}{signal} // ""), " ", ($j->{exception}{subtype} // ""), "\n";
        my @img = @{$j->{usedImages}};
        for my $th (@{$j->{threads}}) {
          next unless $th->{triggered};
          my $n = 0;
          for my $f (@{$th->{frames}}) {
            my $im = $img[$f->{imageIndex}]{name} // "?";
            printf "%d %s %s+%d\n", $n++, $im, ($f->{symbol} // sprintf("0x%x", $f->{imageOffset})), ($f->{symbolLocation} // 0);
          }
        }' < "$rep" | head -24 | cut -c1-200 | sed 's/^/Error /'
      rm -f "$rep"
    else
      echo "Error no crash report"
    fi
    exit 0
  fi
  echo "Error try $try: status $st, no crash"
done
