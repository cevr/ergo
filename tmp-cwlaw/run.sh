(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 5
echo "== GO"; bin/ergo check ./tmp-cwlaw/forms
echo "== SELF"; bin/ergo-self check ./tmp-cwlaw/forms
echo "== DONE"; bin/ergo-self check --want conformance/check/accept/check/fixtures/laws-top; echo WANTEXIT $?
