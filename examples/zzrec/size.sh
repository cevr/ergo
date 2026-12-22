# run nested: $1 = depth; ttys of 90x20, 100x30, 0x0
case $1 in
1) stty cols 90 rows 20; IN=$(tty); export IN; script -qec "sh $D/size.sh 2" /dev/null ;;
2) stty cols 100 rows 30; BIG=$(tty); export BIG; script -qec "sh $D/size.sh 3" /dev/null ;;
3) stty cols 0 rows 0; ZERO=$(tty); TAB=$(printf '\t')
  for o in 100x30 90x20 0x0 -; do for i in 100x30 90x20 0x0 -; do
    case $o in 100x30) O=$BIG;; 90x20) O=$IN;; 0x0) O=$ZERO;; -) O=/dev/null;; esac
    case $i in 100x30) I=$BIG;; 90x20) I=$IN;; 0x0) I=$ZERO;; -) I=/dev/null;; esac
    echo "z$TAB$o$TAB$i$TAB$("$REC" size 2>&1 >"$O" <"$I")" >> "$OUT"
  done; done ;;
esac
