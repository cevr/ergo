rm -f examples/clientgen/probe.sh
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)
env | grep -i 'ergo\|^go\|^PATH\|TMP\|HOME'; which -a go; df -h / /tmp "$HOME" | cut -c1-100
M=examples/clientgen/cmd/clientgen/main.ergo; cp $M /tmp/M
sed -i 's/apicli.Parse(args) catch/apicli.Parse(args[1:]) catch/' $M
(cd examples/clientgen && ../../bin/ergo-self test --fresh ./... 2>&1 | cut -c1-1500 | head -30); cp /tmp/M $M
echo "## unmutated"; (cd examples/clientgen && ../../bin/ergo-self test --fresh ./... 2>&1 | cut -c1-900 | head -20)
echo "## root lint"; bin/ergo lint modules/clientgen/... examples/clientgen/... 2>&1 | grep -v 'no diagnostics' | cut -c1-600 | tail -15
echo "## done"; go run ./scripts/examples clientgen 2>&1 | head -40 | cut -c1-600
