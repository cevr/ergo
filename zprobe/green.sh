timeout 600 make -C compiler/nativert test-ref 2>&1 | tail -30
timeout 900 make -C compiler/nativert test-task-tsan 2>&1 | tail -30
(cd compiler && timeout 900 ../bin/ergo test --fresh --run FreestandingCTests ./nativert 2>&1 | tail -12; timeout 900 ../bin/ergo test --fresh --run EveryParkingCallIsNamed ./nativert 2>&1 | tail -12)
true
cp compiler/nativert/ergo_ref.c /tmp/new_ref.c; cp zprobe/old_ref.c compiler/nativert/ergo_ref.c
timeout 180 make -C compiler/nativert test-task-tsan 2>&1 | tail -3; echo "the base's ergo_ref.c, above"
rm -f compiler/nativert/*_bin; cp /tmp/new_ref.c compiler/nativert/ergo_ref.c
true
