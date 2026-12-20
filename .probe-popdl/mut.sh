set -u
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
cd compiler
../bin/ergo-self verify mutants --check-apply ./nb2/interp 2>&1 | tail -n 3
for r in interp-deadline-pop-fire-before-closed interp-deadline-pop-fire-before-value interp-deadline-pop-unarmed-does-not-wait interp-deadline-pop-parks-with-no-sleep interp-advance-runs-no-woken-fiber-before-it-returns; do
  echo "== $r"; ../bin/ergo-self verify mutants --fresh -k "$r" ./nb2/interp 2>&1 | tail -n 3
done
git status --short -- ergo.cases
