#!/bin/sh
# needs-fixpoint.sh BASE HEAD (run in the git tree): exits 0 and prints why when the change from BASE to HEAD needs the
# native fixpoint (compiler/nb2/nb2fixpoint.sh, the lander's lander_fixpoint): a file under compiler/cmd/ergo-nb2 changed,
# or a file under compiler/nb2 gained an "import" line. Exits 1 (prints nothing) otherwise: an edit of a function body
# under compiler/nb2 alone does not. Exits 2 when git cannot diff the two (the caller runs the step: never skip on doubt).
b=$1; h=$2
[ -n "$b" ] && [ -n "$h" ] || { echo "usage: needs-fixpoint.sh BASE HEAD" >&2; exit 2; }
c=$(git diff --name-only "$b" "$h" -- compiler/cmd/ergo-nb2) || exit 2
if [ -n "$c" ]; then echo "compiler/cmd/ergo-nb2 changed: $(echo $c | cut -c1-200)"; exit 0; fi
d=$(git diff -U0 "$b" "$h" -- compiler/nb2) || exit 2
i=$(printf '%s\n' "$d" | grep -a -E '^\+[[:space:]]*import[[:space:]]' | grep -a -v '^+++' | head -n 3 | cut -c2- | tr '\n' ';')
if [ -n "$i" ]; then echo "an import added under compiler/nb2: $i"; exit 0; fi
exit 1
