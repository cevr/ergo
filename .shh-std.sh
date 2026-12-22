ls -d std/net std/nettest std/http std/rpc
cd std && ../bin/ergo check ./net ./nettest ./http ./rpc > /tmp/ck 2>&1; echo "CHECK std packages exit $?"; grep -a 'check failed' /tmp/ck; grep -a -o '"checked":[a-z]*' /tmp/ck | sort | uniq -c
cd ..; git checkout -q -- std/ergo.cases compiler/ergo.cases; exit 0
