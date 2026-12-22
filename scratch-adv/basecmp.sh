cd compiler/nativert
S=$(sed -n 's/^TASK_SRCS = //p' Makefile)
cc -std=gnu11 -O1 -g -fsanitize=address,undefined -fno-omit-frame-pointer -pthread $S ergo_timeline_test.c -o /tmp/tl_asan 2>&1 | tail -5 | cut -c1-500
/tmp/tl_asan 2>&1 | tail -20 | cut -c1-300; echo "asan end"
cd ../..
sh scratch-adv/compare.sh
