cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 3
for p in fromcheck laws; do echo "== check-apply $p"; ../bin/ergo-self verify mutants --check-apply ./nb2/$p 2>&1 | tail -n 3; done
echo "== judge fromcheck"; ../bin/ergo-self verify mutants --fresh -k '^fromcheck-lowered-pending-slot-loses-by-layout$' ./nb2/fromcheck 2>&1 | tail -n 8
echo "== judge laws"; ../bin/ergo-self verify mutants --fresh -k '^nb2-laws-member-program-lowers-pending-by-func$' ./nb2/laws 2>&1 | tail -n 8
