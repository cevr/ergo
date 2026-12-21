R=$(pwd)
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 9
cd compiler
../bin/ergo test --fresh -j 2 ./syntax > /tmp/st.log 2>&1; echo "SYNTAXTEST $?"; grep -a -E "^(FAIL|PASS)" /tmp/st.log | head -5
../bin/ergo test --fresh -j 2 ./nb2/fromcheck > /tmp/ft.log 2>&1; echo "FROMCHECKTEST $?"; grep -a -E "^(FAIL|PASS)" /tmp/ft.log | head -5
cd $R
export KBH_PKG='syntax' KBH_ROWS='fromcheck-wheretext-spaces-before-rparen'; sh ehlscratch/kbh.sh
