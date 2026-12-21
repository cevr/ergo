set -x
cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && cd .. || exit 1
cd modules/atlas && ../../bin/ergo-self check ./kernel/... ; echo CHECK=$?
cd ../../examples/atlas && ../../bin/ergo-self check ./cmd/atlas-kernel ; echo CHECK2=$?
git ls-remote https://github.com/luau-lang/luau HEAD | head -1; echo NET=$?
which c++ g++ cc; nproc
