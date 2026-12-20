mkdir -p /tmp/gen; i=0
while [ $i -lt 64 ]; do
  dot=$((i%2)); shape=$(((i/2)%4)); oo=$(((i/8)%2)); co=$(((i/16)%2)); law=$(((i/32)%2))
  mark=""; [ $co = 1 ] && mark="own "; outer=""; [ $oo = 1 ] && outer="own "
  pre="keep(b, "; [ $dot = 1 ] && pre="b.keep("
  arg=f; [ $shape = 1 ] && arg="(f)"; [ $shape = 2 ] && arg=g
  call="$pre$arg)"
  stmts="$call"; [ $shape = 2 ] && stmts="let g = f
	$call"; [ $shape = 3 ] && stmts="let h = func() bool { $call }
	h()"
  head="func use("; tail=" bool"; [ $law = 1 ] && { head="law Use("; tail=""; }
  mkdir -p /tmp/gen/p$i
  printf 'type Box { n int }\n\nfunc keep(b Box, g %sfunc()) bool { true }\n\n%sb Box, f %sfunc())%s {\n\t%s\n}\n' "$mark" "$head" "$outer" "$tail" "$stmts" > /tmp/gen/p$i/main.ergo
  s=$(bin/ergo check /tmp/gen/p$i 2>&1 | grep -oE '"code":"S[0-9]+"|"offset":[0-9]+' | tr '\n' ' ')
  b=$(bin/ergo-self check /tmp/gen/p$i 2>&1 | grep -E 'error S' | cut -c1-110 | tr '\n' '|')
  echo "$i dot=$dot shape=$shape oo=$oo co=$co law=$law | s0: $s | self: $b"
  i=$((i+1))
done
cd compiler && ../bin/ergo fmt check/diag/escaping.ergo && ../bin/ergo test --fresh -j 2 -run NonEscaping ./check/diag 2>&1 | grep -v runs: | tail -n 8
