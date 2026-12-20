R=$PWD/..
(cd .. && cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
../bin/ergo check ./... ; echo "GO $?"
ERGO_STD=$R/std ../bin/ergo-self check ./... ; echo "SELF $?"
