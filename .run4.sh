set -u
cd "$(git rev-parse --show-toplevel)"
date; sh .done.cmd > /tmp/done.out 2>&1; echo DONE_EXIT=$?; tail -n 8 /tmp/done.out
date; i=0; while IFS= read -r line; do i=$((i+1)); sh -c "$line" > /tmp/acc$i.out 2>&1; echo ACCEPT$i=$?; tail -n 4 /tmp/acc$i.out | cut -c1-240; date; done < .accept.lines
(cd compiler && ../bin/ergo-self verify mutants --fresh -k ':mutants-killer-failed-defect-is-refusal ' ./cmd/ergo 2>&1 | grep -a -E '^(summary|unjudged|  )' | head; echo ROW=$?)
date; bin/ergo-self verify hygiene --root . 2>&1 | tail -n 2; echo HYG=$?
git status --short | head
