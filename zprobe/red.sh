sh zprobe/tla.sh 2>&1 | cut -c1-200 | grep -A1 "^RefWait"
timeout 300 make -C compiler/nativert test-ref 2>&1 | tail -12
timeout 600 make -C compiler/nativert test-task-tsan 2>&1 | tail -12; echo "tsan exit $?"
(cd compiler && timeout 900 ../bin/ergo test --fresh --run FreestandingCTests ./nativert 2>&1 | tail -12)
cat > /dev/null; true
