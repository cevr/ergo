cd compiler && ../bin/ergo fmt ./gen ./cmd/ergo | grep -v already
f() { ../bin/ergo check $1 2>&1 | grep -oE '"code":"[^"]*","file":"[^"]*","message":"([^"\\]|\\.)*"|"line":[0-9]+' | head -40; }
f ./gen; echo ==; f ./cmd/ergo
