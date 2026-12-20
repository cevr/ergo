#!/bin/sh
# conform-agrees.sh: from a lane root with bin/ergo and bin/ergo-self built, runs
# ergo conform on examples/deploys (machine Lifecycle) over a good and a bad
# recorded trace, with and without --json, on both binaries. Exit 0 only when
# for all four cases the exit codes agree and the last output lines agree.
# (ERGO-SELF-CONFORM-DECODES-A-RECORDED-TRACE-AS-STAGE0, 2026-12-18)
root=$(pwd)
[ -x "$root/bin/ergo" ] && [ -x "$root/bin/ergo-self" ] || { echo "conform-agrees: build bin/ergo and bin/ergo-self first"; exit 2; }
t=$(mktemp -d /tmp/opencode/conform-agrees.XXXXXX)
printf '%s\n' '{"signal": "Approve"}' '{"signal": "Release"}' > "$t/conform-ok.jsonl"
printf '%s\n' '{"signal": "Approve"}' '{"signal": "Release"}' '{"signal": "Approve"}' '{"signal": "Cancel"}' > "$t/conform-bad.jsonl"
cd "$root/examples/deploys" || exit 2
fail=0
for tr in conform-ok conform-bad; do
  for js in "" "--json"; do
    "$root/bin/ergo" conform ./deploys --machine Lifecycle --trace "$t/$tr.jsonl" $js > "$t/a.out" 2>&1; ea=$?
    "$root/bin/ergo-self" conform ./deploys --machine Lifecycle --trace "$t/$tr.jsonl" $js > "$t/b.out" 2>&1; eb=$?
    fa=$(head -n 1 "$t/a.out"); fb=$(head -n 1 "$t/b.out")
    la=$(tail -n 1 "$t/a.out"); lb=$(tail -n 1 "$t/b.out")
    echo "=== $tr $js"
    echo "  ergo      exit $ea: $fa | $la"
    echo "  ergo-self exit $eb: $fb | $lb"
    if [ "$ea" != "$eb" ] || [ "$la" != "$lb" ] || [ "$fa" != "$fb" ]; then echo "  DISAGREE"; fail=1; else echo "  agree"; fi
  done
done
echo "conform-agrees: $([ $fail = 0 ] && echo all four agree || echo a case disagrees)"
exit $fail
