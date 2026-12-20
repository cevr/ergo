export ERGO_IRC=$(mktemp -d /tmp/opencode/irc.XXXXXX 2>/dev/null || mktemp -d)
GOMAXPROCS=6 go test -count=1 -timeout 0 -run '^TestCompilerFootprintsAgree$' ./internal/selfhostcheck 2>&1 | tail -n 40 | cut -c1-400
