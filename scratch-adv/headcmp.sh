CI=1; cd compiler/nativert
S=$(sed -n 's/^TASK_SRCS = //p' Makefile)
cc -std=gnu11 -O1 -g -fsanitize=address,undefined -fno-omit-frame-pointer -pthread $S ergo_timeline_test.c -o /tmp/tl_asan 2>&1 | tail -5 | cut -c1-500
/tmp/tl_asan 2>&1 | tail -20 | cut -c1-300; echo "asan end"
cd ../..
unset CI
sh scratch-adv/compare.sh
grep '^manualasleepcount=' compiler/nb2/testdata/agree-programs.txt > /tmp/rec.txt
NB2AGREE_NB2=/tmp/cmp/agree/nb2 NB2AGREE_LIST=/tmp/rec.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record /tmp/rec > /tmp/rec.log 2>&1; echo "record exit $?"; tail -8 /tmp/rec.log | cut -c1-300
git status --short
