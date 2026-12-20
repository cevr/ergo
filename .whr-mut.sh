(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root . 2>&1 | tail -3; echo "HYG exit=$?"
(cd compiler && timeout 3000 ../bin/ergo-self verify mutants --fresh -k '^eval-law-where-marks-no-parameter$' ./eval 2>&1 | tail -4 | cut -c1-300; echo "MUTANT eval-law-where-marks-no-parameter exit=$?")
(cd compiler && timeout 3000 ../bin/ergo-self verify mutants --fresh -k '^eval-witness-where-refinement-dropped$' ./eval 2>&1 | tail -4 | cut -c1-300; echo "MUTANT eval-witness-where-refinement-dropped exit=$?")
(cd compiler && timeout 3000 ../bin/ergo-self verify mutants --fresh -k '^facts-law-param-where-none$' ./check/facts 2>&1 | tail -4 | cut -c1-300; echo "MUTANT facts-law-param-where-none exit=$?")
