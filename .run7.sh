set -u
cd "$(git rev-parse --show-toplevel)"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
(cd std && ../bin/ergo-self verify mutants --fresh -k ':(sft-shortfloat-odd-ignored|sft-uscale-sticky-dropped|formatfloat32-b-exponent|formatfloat32-shortest-minexp|appendint-drops-shared-prefix) ' ./strconv 2>&1 | grep -a -E '^(summary|unjudged|  )' | cut -c1-300)
(cd compiler && ../bin/ergo-self verify mutants --fresh -k ':(fromcheck-fiber-defect-drops-die-desc|fromcheck-fiber-defect-skips-closer-exit) ' ./nb2/fromcheck 2>&1 | grep -a -E '^(summary|unjudged|  )' | cut -c1-300)
git status --short | grep -v '^??'
