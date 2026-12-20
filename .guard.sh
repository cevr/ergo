d=$(mktemp -d /tmp/irc.XXXXXX)
s=$(date +%s)
ERGO_IRC=$d ERGO_TEST_CLI=bin/ergo go test -count=1 -timeout 0 -run '^TestEvalHotPathsCopyNoTreeAndNoVM$' ./internal/selfhostcheck 2>&1 | cut -c1-400 | tail -n 60
echo "GUARD-SECONDS $(( $(date +%s) - s ))"
