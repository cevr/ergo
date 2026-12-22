cd $(git rev-parse --show-toplevel)/compiler; ../bin/ergo fmt nb2/fromcheck/types.ergo nb2/fromcheck/caps.ergo
ERGO_STD=$PWD/../std CI=1 timeout 3400 ../bin/ergo test --fresh ./nb2/fromcheck > /tmp/p.log 2>&1; echo "PKG EXIT $?"; grep -a -E "^FAIL|AWiredRow|^PASS|panic|REFUSED" /tmp/p.log | cut -c1-500 | head -20; tail -n 3 /tmp/p.log | cut -c1-400
(cd .. && go run ./scripts/mutants -fresh -workers 2 -run '^(fromcheck-types-wired-row-arg-refused|fromcheck-cap-wired-row-arg-not-dropped)$' ./compiler/nb2/fromcheck 2>&1 | tail -n 12)
