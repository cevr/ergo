B=$(mktemp -d /tmp/base6.XXXXXX)
git archive 73ea366049 | tar -x -C "$B" || exit 7
cd "$B" && go test -count=1 -timeout 0 -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck > /tmp/b6.log 2>&1; e=$?
grep -n 'grew\|extra in\|no longer\|^ok\|^FAIL' /tmp/b6.log | head -12 | cut -c1-260; echo "BASE6 $e"
