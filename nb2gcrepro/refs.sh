R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
cd $R/modules/atlas && ERGO_STD=$R/std timeout 1200 $R/bin/ergo-self test --fresh -j 1 ./api > /tmp/atlas 2>&1; echo "atlas exit $?"; grep -a -i "refused" /tmp/atlas | cut -c1-260 | head -n 6
cd $R/compiler && ERGO_STD=$R/std timeout 1200 $R/bin/ergo-self test --fresh -j 1 ./nb2/backend > /tmp/be 2>&1; echo "backend exit $?"; grep -a -i "refused" /tmp/be | cut -c1-260 | head -n 8; grep -a -E "^(FAIL|DISAGREE) " /tmp/be | sed -E 's/^(FAIL|DISAGREE) [^:]*: //' | cut -c1-80 | sort | uniq -c | sort -rn | head -n 5
