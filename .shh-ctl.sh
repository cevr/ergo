(cd std && ../bin/ergo check ./... > /tmp/ck 2>&1; echo "CHECK std exit $?"; grep -a -E 'check failed$' /tmp/ck; grep -a -o '"code":"[A-Z0-9]*","file":"[^"]*","message":"[^"(]*' /tmp/ck | sort | uniq -c | cut -c1-200)
(cd std && ../bin/ergo check . > /tmp/ck 2>&1; echo "CHECK std root package exit $?")
cd compiler && ../bin/ergo test --fresh -k TestAmbientCaseStaysInItsFolderAndTheFolderIsRemoved ./nb2/laws 2>&1 | grep -a -E '^(ok|FAIL)' | cut -c1-260
cd .. ; git checkout -q -- compiler/ergo.cases std/ergo.cases; exit 0
