cd compiler/nativert || exit 3
TS="ergo_sys.c ergo_sys_darwin.c ergo_thread.c ergo_os_alloc.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c ergo_arena.c ergo_io.c ergo_frames.c ergo_std.c ergo_desc.c ergo_map.c ergo_ref.c ergo_atomic.c ergo_queue.c ergo_timeline.c ergo_mapped.c ergo_tokens.c ergo_unwind.c ergo_task.c ergo_stack.c ergo_profile.c ergo_sys_fs.c ergo_fs.c ergo_os.c ergo_exec.c ergo_script.c ergo_exec_pipe.c ergo_exec_detach.c ergo_exec_waitfor.c ergo_exec_ptyproc.c ergo_net.c fiber.c sched.c io_linux_uring.c io_fake.c ergo_task_fiber.c ergo_slots.c actor.c sup.c"
out=$(mktemp -d)
gcc -std=c11 -Wall -Wextra -Werror -O2 -fno-omit-frame-pointer -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $TS ergo_task_alarms_test.c -o "$out/bin" || exit 2
rep=0; bys=0
for i in $(seq 1 20); do
  TSAN_OPTIONS="halt_on_error=1" "$out/bin" -j > "$out/r$i" 2>&1; e=$?
  if grep -q "WARNING: ThreadSanitizer" "$out/r$i"; then rep=$((rep+1)); [ -f "$out/first" ] || cp "$out/r$i" "$out/first"; fi
  echo "run $i exit $e" >> "$out/exits"
done
for i in $(seq 1 20); do
  TSAN_OPTIONS="report_bugs=0" timeout 120 "$out/bin" -j > "$out/n$i" 2>&1; echo "plain $?" >> "$out/pexits"
  grep -q StopReachesOnlyItsTarget "$out/n$i" && bys=$((bys+1))
done
[ -f "$out/first" ] && grep -E "WARNING|Write of|Read of|Previous|#[0-9] " "$out/first" | sed 's/ (bin+.*//; s#/data/home/ergo/##' | head -24
cat "$out/exits" | sort | uniq -c | sed 's/run [0-9]* //' | sort | uniq -c
echo "TSAN REPORT RUNS: $rep of 20"
sort "$out/pexits" | uniq -c
echo "BYSTANDER-STOP RUNS (reports off): $bys of 20"
rm -rf "$out"
