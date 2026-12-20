export ERGO_IRC=$(mktemp -d /tmp/irc.XXXXXX)
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
cd compiler && ../bin/ergo-self verify mutants --fresh --json -k '^eval-dynamic-method-call-copies-the-program$' ./eval 2>&1 | grep -i -E "skip|reason|eval-dynamic" | head -n 6 | cut -c1-500
../bin/ergo-self verify mutants --help 2>&1 | sed -n 5,60p | grep -i -E "fresh|skip|go" | head
