cd compiler/nativert || exit 3
TS="ergo_sys.c ergo_sys_darwin.c ergo_thread.c ergo_os_alloc.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c ergo_arena.c ergo_io.c ergo_frames.c ergo_std.c ergo_desc.c ergo_map.c ergo_ref.c ergo_atomic.c ergo_queue.c ergo_timeline.c ergo_mapped.c ergo_tokens.c ergo_unwind.c ergo_task.c ergo_stack.c ergo_profile.c ergo_sys_fs.c ergo_fs.c ergo_os.c ergo_exec.c ergo_script.c ergo_exec_pipe.c ergo_exec_detach.c ergo_exec_waitfor.c ergo_exec_ptyproc.c ergo_net.c fiber.c sched.c io_linux_uring.c io_fake.c ergo_task_fiber.c ergo_slots.c actor.c sup.c"
gcc -std=c11 -Wall -Wextra -Werror -O2 -fno-omit-frame-pointer -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $TS ergo_host_clock_test.c -o /tmp/hc_tsan || exit 4
gcc -std=c11 -Wall -Wextra -Werror -O2 -fno-omit-frame-pointer -std=gnu11 -pthread $TS ergo_host_clock_test.c -o /tmp/hc_plain || exit 5
rep=0; fail=0
for i in $(seq 1 20); do /tmp/hc_tsan > /tmp/hc.log 2>&1; e=$?; if grep -q "WARNING: ThreadSanitizer" /tmp/hc.log; then rep=$((rep+1)); fi; [ $e -ne 0 ] && fail=$((fail+1)); done
grep -m3 "ergo_os.c" /tmp/hc.log
echo "TSAN runs with a report: $rep of 20; nonzero exits: $fail of 20"
pf=0; for i in $(seq 1 20); do /tmp/hc_plain >> /tmp/hcp.log 2>&1 || pf=$((pf+1)); done
sort /tmp/hcp.log | uniq -c
echo "plain runs failing: $pf of 20"
