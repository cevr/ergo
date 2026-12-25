CC ?= gcc
CFLAGS ?= -std=c11 -Wall -Wextra -Werror -O2 -fno-omit-frame-pointer
ASAN_FLAGS = -fsanitize=address,undefined -g -DERGO_RC_CHECK
# Freestanding: no libc headers' wrappers, no stack-protector canary (it reads
# libc's thread pointer), no libc or crt at link time.
FREE_FLAGS = -std=gnu11 -ffreestanding -fno-stack-protector -fno-pie -fno-common -DERGO_FREESTANDING
FREE_LDFLAGS = -nostdlib -static -no-pie

# The hosted runtime: actors keep libc's setjmp/longjmp, abort and TLS (NB-5).
SRCS = ergo_sys.c ergo_sys_darwin.c ergo_thread.c ergo_os_alloc.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c ergo_arena.c ergo_actor.c ergo_die.c ergo_io.c ergo_profile.c ergo_atomic.c
# The freestanding runtime: no libc at all; ergo_mem.c gives the memory
# routines the compiler may call.
FREE_SRCS = ergo_sys.c ergo_sys_darwin.c ergo_thread.c ergo_os_alloc.c ergo_alloc.c ergo_mem.c ergo_rc.c ergo_rc_alloc.c ergo_arena.c ergo_io.c ergo_frames.c ergo_profile.c ergo_atomic.c
# std's primitives (ergo_std.c), linked into both runtimes; their laws are
# ergo_std_test.c, run hosted under ASan and UBSan and freestanding, linked
# with MAP_SRCS and REF_SRCS: a std defect ends through ergo_task.c's
# ergo_exit_defect.
STD_SRCS = ergo_std.c
# Type descriptors, maps and slices of any element type (NB2-RT), over std's
# growth rule; their laws are ergo_map_test.c (make test-map).
MAP_SRCS = ergo_desc.c ergo_map.c
# sync.Ref's and std/queue's cells and the closure call they need (NB2-EXTERN), over the
# descriptors; its laws are ergo_ref_test.c (make test-ref). ergo_task.c's
# exit stack raises a defect through ergo_unwind.c's boundaries and cells.
REF_SRCS = ergo_ref.c ergo_queue.c ergo_unwind.c ergo_task.c ergo_sys_fs.c ergo_fs.c
OBJS = $(SRCS:.c=.o)

# The scheduler (NB-5A): hosted, with pthreads. Each test run has a
# kernel-enforced memory bound: a cgroup scope where systemd-run exists.
SCHED_SRCS = ergo_thread.c ergo_os_alloc.c fiber.c sched.c io_linux_uring.c io_darwin_kqueue.c io_fake.c
SCHED_HDRS = sched.h fiber.h ergo_rt.h ergo_os.h
# Frame scopes and tasks over the scheduler (NB-5A r3).
SCOPE_SRCS = $(SCHED_SRCS) scope.c
SCOPE_HDRS = $(SCHED_HDRS) scope.h
# Actors over the scheduler (NB-5A r4).
ACTOR_SRCS = $(SCHED_SRCS) ergo_sys.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c actor.c sup.c
ACTOR_HDRS = $(SCHED_HDRS) actor.h
# The closure form (actor_clo.c) and its laws: over the whole hosted
# runtime (TASK_SRCS), for the descriptors and the closure cells.
CLO_FILES = actor_clo.c actor_clo_test.c
# The freestanding scheduler (NB-5A r7): the same sources over ergo_os.h's
# freestanding half (ergo_thread.c, in FREE_SRCS), linked with no libc.
# The tests are libc programs; free_test_libc.c is the subset they call,
# test-only, and free_start.c their entry. ASan and TSan need libc, so the
# sanitizer targets stay hosted.
FREE_SCHED_SRCS = $(FREE_SRCS) fiber.c sched.c io_linux_uring.c io_fake.c
FREE_TEST = $(CC) $(CFLAGS) $(FREE_FLAGS) -U_FORTIFY_SOURCE $(FREE_LDFLAGS) free_start.c free_test_libc.c
BOUND ?= sh $(CURDIR)/../../scripts/bound/bound.sh run 2G --

.PHONY: all test test-free test-hosted test-freestanding test-unwind-freestanding test-heap-free test-heap-tsan test-heap-check test-free-arm64 test-free-darwin bench-alloc test-sched-free test-io-free test-scope-free test-actor-free test-asan test-stack test-sched test-sched-asan test-sched-tsan test-io test-io-asan test-io-tsan test-scope test-scope-asan test-scope-tsan test-actor test-actor-asan test-actor-tsan test-task-tsan test-task-alarms-tsan test-task-alarms-join-tsan test-task-workers-tsan test-host-clock-tsan test-deadline-pop test-script-free test-exec-pipe-free test-exec-detach-free test-exec-waitfor-free test-exec-ptyproc-free clean

all: libergort.a

%.o: %.c ergo_rt.h
	$(CC) $(CFLAGS) -c $< -o $@

libergort.a: $(OBJS)
	$(AR) rcs $@ $(OBJS)

test: test-hosted test-freestanding test-unwind-freestanding test-stack test-map-asan test-map-freestanding test-shared-store test-ref-asan test-ref-freestanding test-sched test-sched-free test-io-free test-scope-free test-actor-free test-heap-free test-heap-tsan test-heap-check test-sched-asan test-sched-tsan test-io test-io-asan test-io-tsan test-scope test-scope-asan test-scope-tsan test-actor test-actor-asan test-actor-tsan test-task-tsan test-task-alarms-tsan test-task-alarms-join-tsan test-task-workers-tsan test-host-clock-tsan test-deadline-pop test-exec-running test-script-free test-exec-pipe-free test-exec-detach-free test-exec-waitfor-free test-exec-ptyproc-free

# The freestanding-only runtime tests: every target above that links with no
# libc (plus ergo_slots_test), named as one run.
test-free: test-freestanding test-unwind-freestanding test-map-freestanding test-ref-freestanding test-sched-free test-io-free test-scope-free test-actor-free test-heap-free ergo_slots_test test-script-free test-exec-pipe-free test-exec-detach-free test-exec-waitfor-free test-exec-ptyproc-free

test-hosted: $(SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(SRCS) ergo_rt_test.c -o ergo_rt_test_bin
	./ergo_rt_test_bin --layout
	rm -f ergo_rt_test_bin ergo_profile_test.mux ergo_profile_test.ins ergo_profile_test.miss ergo_profile_test.regions

test-freestanding: $(FREE_SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) free_start.c ergo_rt_test.c -o ergo_rt_test_free_bin
	./ergo_rt_test_free_bin --layout
	rm -f ergo_rt_test_free_bin ergo_profile_test.mux ergo_profile_test.ins ergo_profile_test.miss ergo_profile_test.regions

test-asan: $(SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(SRCS) ergo_rt_test.c -o ergo_rt_test_asan_bin
	./ergo_rt_test_asan_bin --layout
	rm -f ergo_rt_test_asan_bin ergo_profile_test.mux ergo_profile_test.ins ergo_profile_test.miss ergo_profile_test.regions

test-sched: $(SCHED_SRCS) sched_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) -pthread $(SCHED_SRCS) sched_test.c -o sched_test_bin
	$(BOUND) ./sched_test_bin
	rm -f sched_test_bin

test-sched-asan: $(SCHED_SRCS) sched_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(SCHED_SRCS) sched_test.c -o sched_test_asan_bin
	$(BOUND) ./sched_test_asan_bin
	rm -f sched_test_asan_bin

test-io: $(SCHED_SRCS) io_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) -pthread $(SCHED_SRCS) io_test.c -o io_test_bin
	$(BOUND) ./io_test_bin
	rm -f io_test_bin

test-io-asan: $(SCHED_SRCS) io_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(SCHED_SRCS) io_test.c -o io_test_asan_bin
	$(BOUND) ./io_test_asan_bin
	rm -f io_test_asan_bin

test-io-tsan: $(SCHED_SRCS) io_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(SCHED_SRCS) io_test.c -o io_test_tsan_bin
	$(BOUND) ./io_test_tsan_bin
	rm -f io_test_tsan_bin

test-sched-tsan: $(SCHED_SRCS) sched_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(SCHED_SRCS) sched_test.c -o sched_test_tsan_bin
	$(BOUND) ./sched_test_tsan_bin
	rm -f sched_test_tsan_bin

.PHONY: test-std test-std-asan test-std-freestanding test-std-compile test-map test-map-asan test-map-freestanding test-shared-store test-shared-store-c test-ref test-ref-asan test-ref-freestanding

test-ref: test-ref-asan test-ref-freestanding

test-ref-asan: $(SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_ref_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_ref_test.c -o ergo_ref_test_asan_bin
	$(BOUND) ./ergo_ref_test_asan_bin
	rm -f ergo_ref_test_asan_bin

test-ref-freestanding: $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_ref_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) free_start.c ergo_ref_test.c -o ergo_ref_test_free_bin
	./ergo_ref_test_free_bin
	rm -f ergo_ref_test_free_bin

test-unwind-freestanding: $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_unwind_test.c ergo_unwind.h ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) free_start.c ergo_unwind_test.c -o ergo_unwind_test_free_bin
	$(BOUND) ./ergo_unwind_test_free_bin; s=$$?; rm -f ergo_unwind_test_free_bin; exit $$s

test-map: test-map-asan test-map-freestanding

test-map-asan: $(SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_map_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_map_test.c -o ergo_map_test_asan_bin
	$(BOUND) ./ergo_map_test_asan_bin
	rm -f ergo_map_test_asan_bin

# test-shared-store-c reads the mark in C (the ledger's rows name it: it
# needs no bin/ergo). The index write is emitted code, so its line follows
# the ok line of the emitter's own test, which runs on linux/amd64 only.
test-shared-store-c: $(SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_shared_store_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_shared_store_test.c -o ergo_shared_store_test_bin
	$(BOUND) ./ergo_shared_store_test_bin; s=$$?; rm -f ergo_shared_store_test_bin; exit $$s

SHARED_STORE_TEST = AStoreByIndexIntoASharedSliceSharesTheValue
test-shared-store: test-shared-store-c
ifeq ($(shell uname -s -m),Linux x86_64)
	cd .. && CI=1 ../bin/ergo test --fresh -k $(SHARED_STORE_TEST) ./nb2/emit > nativert/ergo_shared_store_test.out; s=$$?; \
	cat nativert/ergo_shared_store_test.out; \
	[ $$s -eq 0 ] && grep -q -x 'ok $(SHARED_STORE_TEST)' nativert/ergo_shared_store_test.out; s=$$?; \
	rm -f nativert/ergo_shared_store_test.out; exit $$s
	@echo 'stored by index into a shared slice: shared'
endif

test-map-freestanding: $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_map_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) free_start.c ergo_map_test.c -o ergo_map_test_free_bin
	./ergo_map_test_free_bin
	rm -f ergo_map_test_free_bin

test-std: test-std-asan test-std-freestanding

# Compiles std's primitives and their laws alone, on a target the system
# layer (ergo_sys.c) does not support yet, such as macOS.
test-std-compile: $(STD_SRCS) ergo_std_test.c ergo_rt.h
	$(CC) $(CFLAGS) -c $(STD_SRCS) -o ergo_std_compile.o
	$(CC) $(CFLAGS) -c ergo_std_test.c -o ergo_std_test_compile.o
	rm -f ergo_std_compile.o ergo_std_test_compile.o

test-std-asan: $(SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_std_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_std_test.c -o ergo_std_test_asan_bin
	$(BOUND) ./ergo_std_test_asan_bin
	rm -f ergo_std_test_asan_bin

test-std-freestanding: $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_std_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) free_start.c ergo_std_test.c -o ergo_std_test_free_bin
	./ergo_std_test_free_bin
	rm -f ergo_std_test_free_bin

# The scope's objects and the single-task runtime's (ergo_task.c) link into
# one program (the freestanding runtime with FreeScheduler): a relocatable
# link of the two fails when they define one symbol twice.
test-scope: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS) ergo_task.c
	$(CC) $(CFLAGS) -pthread $(SCOPE_SRCS) scope_test.c -o scope_test_bin
	$(BOUND) ./scope_test_bin
	rm -f scope_test_bin
	$(CC) $(CFLAGS) -c scope.c -o scope_link_test.o
	$(CC) $(CFLAGS) -c ergo_task.c -o task_link_test.o
	$(CC) -r -nostdlib scope_link_test.o task_link_test.o -o scope_task_link_test.o; s=$$?; rm -f scope_link_test.o task_link_test.o scope_task_link_test.o; exit $$s

test-scope-asan: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(SCOPE_SRCS) scope_test.c -o scope_test_asan_bin
	$(BOUND) ./scope_test_asan_bin
	rm -f scope_test_asan_bin

test-scope-tsan: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(SCOPE_SRCS) scope_test.c -o scope_test_tsan_bin
	$(BOUND) ./scope_test_tsan_bin
	rm -f scope_test_tsan_bin

# The scope script player, for the receipt (docs/receipts/native-scopes.md).
scope_test_bin: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) -pthread $(SCOPE_SRCS) scope_test.c -o scope_test_bin

test-actor: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS) $(CLO_FILES)
	$(CC) $(CFLAGS) -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_test_bin
	$(BOUND) ./actor_test_bin
	rm -f actor_test_bin
	$(CC) $(CFLAGS) -std=gnu11 -pthread $(TASK_SRCS) actor_clo_test.c -o actor_clo_test_bin
	$(BOUND) ./actor_clo_test_bin
	rm -f actor_clo_test_bin
ifeq ($(shell uname -s),Linux)
	rm -f actor_test_shared.out
	$(CC) $(CFLAGS) -std=gnu11 -fPIE -pthread -shared -Wl,-Bsymbolic $(ACTOR_SRCS) -o libactor_test.so
	$(CC) $(CFLAGS) -std=gnu11 -fPIE -pthread actor_test.c actor_surface_test.c ./libactor_test.so -o actor_test_shared_bin
	$(BOUND) ./actor_test_shared_bin > actor_test_shared.out
	grep -q -x 'actor_test: all checks passed' actor_test_shared.out
	rm -f actor_test_shared_bin libactor_test.so actor_test_shared.out
	@echo the_pool_is_found_without_local_exec=1
endif

test-actor-asan: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS) $(CLO_FILES)
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_test_asan_bin
	$(BOUND) ./actor_test_asan_bin
	rm -f actor_test_asan_bin
	$(CC) $(CFLAGS) -std=gnu11 $(ASAN_FLAGS) -pthread $(TASK_SRCS) actor_clo_test.c -o actor_clo_test_asan_bin
	$(BOUND) ./actor_clo_test_asan_bin
	rm -f actor_clo_test_asan_bin

test-actor-tsan: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS) $(CLO_FILES)
	$(CC) $(CFLAGS) -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_test_tsan_bin
	$(BOUND) ./actor_test_tsan_bin
	rm -f actor_test_tsan_bin
	$(CC) $(CFLAGS) -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(TASK_SRCS) actor_clo_test.c -o actor_clo_test_tsan_bin
	TSAN_OPTIONS="halt_on_error=1 $$TSAN_OPTIONS" $(BOUND) ./actor_clo_test_tsan_bin
	rm -f actor_clo_test_tsan_bin

# Tasks on their own fibers over the hosted runtime (HostedLinux's units
# without hosted_main.c): ergo_task_fiber_test.c's laws on four workers
# (joins, stops and the drain at once), under TSan.
TASK_SRCS = ergo_sys.c ergo_sys_darwin.c ergo_thread.c ergo_os_alloc.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c ergo_arena.c ergo_io.c ergo_frames.c ergo_std.c ergo_desc.c ergo_map.c ergo_ref.c ergo_atomic.c ergo_queue.c ergo_timeline.c ergo_mapped.c ergo_tokens.c ergo_unwind.c ergo_task.c ergo_stack.c ergo_profile.c ergo_sys_fs.c ergo_fs.c ergo_os.c ergo_exec.c ergo_script.c ergo_exec_pipe.c ergo_exec_detach.c ergo_exec_waitfor.c ergo_exec_ptyproc.c ergo_net.c fiber.c sched.c io_linux_uring.c io_fake.c ergo_task_fiber.c ergo_slots.c actor.c sup.c actor_clo.c
test-task-tsan: $(TASK_SRCS) ergo_task_fiber_test.c $(ACTOR_HDRS) ergo_unwind.h
	$(CC) $(CFLAGS) -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(TASK_SRCS) ergo_task_fiber_test.c -o task_test_tsan_bin
	TSAN_OPTIONS="halt_on_error=1 $$TSAN_OPTIONS" $(BOUND) ./task_test_tsan_bin -w
	rm -f task_test_tsan_bin

# std/task's StopAfter alarms on two workers (ergo_task_alarms_test.c):
# the run's list of armed alarms linked, fired and unlinked from both at
# once, under TSan.
test-task-alarms-tsan: $(TASK_SRCS) ergo_task_alarms_test.c $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(TASK_SRCS) ergo_task_alarms_test.c -o task_alarms_tsan_bin
	TSAN_OPTIONS="halt_on_error=1 $$TSAN_OPTIONS" $(BOUND) ./task_alarms_tsan_bin
	rm -f task_alarms_tsan_bin

# The same binary's join shape (-j): alarms name tasks their owners join
# while the alarms fire on the other worker, so a fire reads a task's
# fiber word while a join clears it (ergo_task_fiber.c, task_joins_mu),
# under TSan.
test-task-alarms-join-tsan: $(TASK_SRCS) ergo_task_alarms_test.c $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(TASK_SRCS) ergo_task_alarms_test.c -o task_alarms_join_tsan_bin
	TSAN_OPTIONS="halt_on_error=1 $$TSAN_OPTIONS" $(BOUND) ./task_alarms_join_tsan_bin -j
	rm -f task_alarms_join_tsan_bin

# A Set, a Transform and a run whose fibers all wait, on four workers
# (ergo_task_workers_test.c): what crosses to another worker is marked
# shared, and the run records are locked.
WORKERS_LOCKS = task_workers_lock_a task_workers_lock_b task_workers_lock_a.gate task_workers_lock_b.gate
test-task-workers-tsan: $(TASK_SRCS) ergo_task_workers_test.c $(ACTOR_HDRS)
	rm -f $(WORKERS_LOCKS)
	$(CC) $(CFLAGS) -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(TASK_SRCS) ergo_task_workers_test.c -o task_workers_tsan_bin
	TSAN_OPTIONS="halt_on_error=1 $$TSAN_OPTIONS" $(BOUND) ./task_workers_tsan_bin
	TSAN_OPTIONS="halt_on_error=1 $$TSAN_OPTIONS" $(BOUND) ./task_workers_tsan_bin -a
	rm -f task_workers_tsan_bin $(WORKERS_LOCKS)

# time.Host's monotonic clock first read by eight workers at once
# (ergo_host_clock_test.c): one origin, set once with no race, under TSan
# (four processes, each one first read raced), then without the sanitizer:
# no reading below zero, none falling on one worker.
test-host-clock-tsan: $(TASK_SRCS) ergo_host_clock_test.c $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(TASK_SRCS) ergo_host_clock_test.c -o host_clock_tsan_bin
	for i in 1 2 3 4; do TSAN_OPTIONS="halt_on_error=1 $$TSAN_OPTIONS" $(BOUND) ./host_clock_tsan_bin || exit 1; done
	$(CC) $(CFLAGS) -std=gnu11 -pthread $(TASK_SRCS) ergo_host_clock_test.c -o host_clock_bin
	for i in 1 2 3 4; do $(BOUND) ./host_clock_bin || exit 1; done
	rm -f host_clock_tsan_bin host_clock_bin

# std/timeout's PopBefore on two workers (ergo_deadline_pop_test.c): a
# parked taker woken by a Push, an End, its deadline's fire or a stop, in
# Go's order, and the races of testdata/tla/DeadlinePop.tla, under TSan.
test-deadline-pop: $(TASK_SRCS) ergo_deadline_pop_test.c $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(TASK_SRCS) ergo_deadline_pop_test.c -o deadline_pop_tsan_bin
	TSAN_OPTIONS="halt_on_error=1 $$TSAN_OPTIONS" $(BOUND) ./deadline_pop_tsan_bin
	rm -f deadline_pop_tsan_bin

# The actor script player, for the receipt (docs/receipts/native-actors.md).
actor_test_bin: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_test_bin

# Main's stack (NB2-MAIN-STACK): the reserve's size and the margin below
# its limit, under no address-space limit and under 64 MiB.
test-stack: $(SRCS) ergo_stack.c ergo_stack_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(SRCS) ergo_stack.c ergo_stack_test.c -o ergo_stack_test_bin
	./ergo_stack_test_bin
	prlimit --as=67108864 ./ergo_stack_test_bin
	rm -f ergo_stack_test_bin

# A program that spawns no fiber, linked from an archive of FREE_SRCS as
# objfmt links one, links none of ergo_os_alloc.c's runtime blocks and
# leaves no symbol undefined.
test-sched-free: $(FREE_SCHED_SRCS) sched_test.c $(SCHED_HDRS) free_start.c free_test_libc.c
	$(FREE_TEST) $(FREE_SCHED_SRCS) sched_test.c -o sched_test_free_bin
	$(BOUND) ./sched_test_free_bin
	rm -f sched_test_free_bin
	mkdir -p sched_free_link.d
	for s in $(FREE_SRCS); do $(CC) $(CFLAGS) $(FREE_FLAGS) -c $$s -o sched_free_link.d/$$s.o || exit 1; done
	$(AR) rcs sched_free_link.d/rt.a sched_free_link.d/*.o
	printf 'int main(void) { return 0; }\n' | $(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) free_start.c -x c - -x none sched_free_link.d/rt.a -o sched_free_link.d/bin
	./sched_free_link.d/bin
	! nm sched_free_link.d/bin | grep -E ' ergo_os_(alloc|calloc|realloc|free|alloc64|live_blocks)$$'
	test -z "$$(nm -u sched_free_link.d/bin)"
	rm -f sched_free_link.d/*
	rmdir sched_free_link.d

test-io-free: $(FREE_SCHED_SRCS) io_test.c $(SCHED_HDRS) free_start.c free_test_libc.c
	$(FREE_TEST) $(FREE_SCHED_SRCS) io_test.c -o io_test_free_bin
	$(BOUND) ./io_test_free_bin
	rm -f io_test_free_bin

test-scope-free: $(FREE_SCHED_SRCS) scope.c scope_test.c $(SCOPE_HDRS) free_start.c free_test_libc.c
	$(FREE_TEST) $(FREE_SCHED_SRCS) scope.c scope_test.c -o scope_test_free_bin
	$(BOUND) ./scope_test_free_bin
	rm -f scope_test_free_bin

# The heap across workers (heap_test.c): live blocks after a run are those
# before it. Linux only: the hosted allocator's system layer is ergo_sys.c.
test-heap-free: $(FREE_SCHED_SRCS) scope.c heap_test.c $(SCOPE_HDRS) free_start.c free_test_libc.c
	$(FREE_TEST) $(FREE_SCHED_SRCS) scope.c heap_test.c -o heap_test_free_bin
	$(BOUND) ./heap_test_free_bin
	rm -f heap_test_free_bin

test-heap-tsan: $(SCOPE_SRCS) ergo_sys.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c heap_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(SCOPE_SRCS) ergo_sys.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c heap_test.c -o heap_test_tsan_bin
	$(BOUND) ./heap_test_tsan_bin
	rm -f heap_test_tsan_bin

# The checked build (ERGO_RC_CHECK, in ASAN_FLAGS): the seeds run clean, and
# a cell not shared that two workers' tasks count (--flags 0) traps on the
# first run, naming the cell.
test-heap-check: $(SCOPE_SRCS) ergo_sys.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c heap_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(SCOPE_SRCS) ergo_sys.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c heap_test.c -o heap_test_check_bin
	$(BOUND) ./heap_test_check_bin
	! $(BOUND) ./heap_test_check_bin --flags 0 1 2> heap_test_check.err
	grep -q "^ergo_rc: cell 0x[0-9a-f]* type 0000000000000007 [a-z]* on another fiber" heap_test_check.err
	rm -f heap_test_check_bin heap_test_check.err

test-actor-free: $(FREE_SCHED_SRCS) actor.c sup.c actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS) free_start.c free_test_libc.c
	$(FREE_TEST) $(FREE_SCHED_SRCS) actor.c sup.c actor_test.c actor_surface_test.c -o actor_test_free_bin
	$(BOUND) ./actor_test_free_bin
	rm -f actor_test_free_bin

# The allocator's instructions a round (alloc_bench.c), freestanding:
# (I(2N) - I(N)) / N of perf's user-mode instruction count. Not in `test`:
# it needs perf and reports, it does not check.
PERF ?= perf
BENCH_N ?= 1000000
bench-alloc: $(FREE_SRCS) alloc_bench.c free_start.c
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) free_start.c alloc_bench.c -o alloc_bench_bin
	for m in pair batch remote parallel; do for s in 16 48 192 1024; do \
		a=$$($(PERF) stat -x, -e instructions:u ./alloc_bench_bin $$m $$s $(BENCH_N) 2>&1 >/dev/null | grep instructions | cut -d, -f1); \
		b=$$($(PERF) stat -x, -e instructions:u ./alloc_bench_bin $$m $$s $$(($(BENCH_N) * 2)) 2>&1 >/dev/null | grep instructions | cut -d, -f1); \
		echo "$$m $$s: $$(( (b - a) / $(BENCH_N) )) instructions a round"; \
	done; done
	rm -f alloc_bench_bin

# The freestanding twins for arm64 Linux, cross-compiled and run under
# qemu-user (NB-5A r7): the same sources over ergo_os.h's TPIDR_EL0 block,
# ergo_sys.c's svc calls and fiber.c's arm64 switch. An `-k` of
# ARM64_TESTS are those qemu-user can serve: it has no io_uring (io_test
# needs a reactor), and scope_test's four-worker run hangs under it at the
# base's hosted build too (913b81ae3), so neither is in it. The atomics are inline
# (-mno-outline-atomics): the outlined ones are libgcc's.
ARM64_CC ?= aarch64-linux-gnu-gcc
QEMU_ARM64 ?= qemu-aarch64-static
ARM64_FLAGS = $(FREE_FLAGS) -mno-outline-atomics
ARM64_TEST = $(ARM64_CC) $(CFLAGS) $(ARM64_FLAGS) -U_FORTIFY_SOURCE $(FREE_LDFLAGS) free_start.c free_test_libc.c $(FREE_SCHED_SRCS)
ARM64_TESTS ?= sched actor

test-free-arm64: $(FREE_SCHED_SRCS) scope.c actor.c sup.c $(ACTOR_HDRS) free_start.c free_test_libc.c
	$(ARM64_CC) $(CFLAGS) $(ARM64_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) free_start.c ergo_rt_test.c -o rt_test_a64_bin
	$(BOUND) $(QEMU_ARM64) ./rt_test_a64_bin --layout
	$(ARM64_CC) $(CFLAGS) $(ARM64_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) free_start.c ergo_std_test.c -o std_test_a64_bin
	$(BOUND) $(QEMU_ARM64) ./std_test_a64_bin
	rm -f std_test_a64_bin ergo_profile_test.mux ergo_profile_test.ins ergo_profile_test.miss ergo_profile_test.regions
	for t in $(ARM64_TESTS); do \
		case $$t in scope) x="scope.c scope_test.c";; actor) x="actor.c sup.c actor_test.c actor_surface_test.c";; *) x="$${t}_test.c";; esac; \
		$(ARM64_TEST) $$x -o $${t}_test_a64_bin && $(BOUND) $(QEMU_ARM64) ./$${t}_test_a64_bin || exit 1; \
		rm -f $${t}_test_a64_bin; \
	done
	rm -f rt_test_a64_bin

# The freestanding twin for Darwin, run natively: the same sources over
# ergo_os.h's thread-local block, ergo_sys_darwin.c's libSystem calls
# and fiber.c's Mach-O switch. Darwin has no stable system-call ABI and
# no nostdlib crt to start from, so the Linux-only free flags
# (-nostdlib, -static, -fno-pie, free_start.c and free_test_libc.c's
# fake libc) drop out: the tests link libSystem normally while
# ERGO_FREESTANDING selects the runtime's Darwin arm (pthread_create
# threads, the mutex-and-condition futex pair, a thread-local thread
# block). ergo_mem.c drops out with them: libSystem's memory routines
# serve. io runs over io_darwin_kqueue.c, whose ergo_reactor_native
# sched.c names there.
# -mmacosx-version-min=14.4 is the deployment floor for
# ergo_sys_darwin.c's os_sync_wait_on_address (macOS 14.4+).
DARWIN_FREE_FLAGS = -std=gnu11 -ffreestanding -fno-stack-protector -fno-common -DERGO_FREESTANDING -mmacosx-version-min=14.4
DARWIN_FREE_SRCS = $(filter-out ergo_mem.c,$(FREE_SRCS))
DARWIN_SCHED_SRCS = $(DARWIN_FREE_SRCS) fiber.c sched.c io_darwin_kqueue.c io_fake.c
DARWIN_TEST = $(CC) $(CFLAGS) $(DARWIN_FREE_FLAGS) -pthread

test-free-darwin: $(DARWIN_SCHED_SRCS) scope.c sched_test.c io_test.c scope_test.c heap_test.c ergo_sys_darwin_test.c ergo_sys_darwin.c $(SCHED_HDRS) $(SCOPE_HDRS) test-darwin-os test-darwin-fs test-darwin-exec test-darwin-net
	$(DARWIN_TEST) -DERGO_FUTEX_TEST_HOOK ergo_sys_darwin_test.c ergo_sys_darwin.c -o ergo_sys_darwin_test_bin
	./ergo_sys_darwin_test_bin
	rm -f ergo_sys_darwin_test_bin
	$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) sched_test.c -o sched_test_darwin_bin
	./sched_test_darwin_bin
	rm -f sched_test_darwin_bin
	$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) io_test.c -o io_test_darwin_bin
	./io_test_darwin_bin
	rm -f io_test_darwin_bin
	$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) scope.c scope_test.c -o scope_test_darwin_bin
	./scope_test_darwin_bin
	rm -f scope_test_darwin_bin
	$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) scope.c heap_test.c -o heap_test_darwin_bin
	./heap_test_darwin_bin
	rm -f heap_test_darwin_bin

# The host units' Darwin arms over libSystem (each in the darwin/arm64
# prebuilt table in its Linux file's place), one target each so a mutant
# row's killer runs only its own: ergo_os_darwin.c, ergo_fs.c over
# ergo_sys_fs_darwin.c, ergo_exec_darwin.c and ergo_net_darwin.c. Every
# link holds sched.c and its reactor, as a darwin product link does (the
# table always holds them): Mach-O's ld refuses an undefined weak
# reference, which ELF resolves to 0, so ergo_queue.c, ergo_std.c,
# ergo_task.c and ergo_os_darwin.c's weak scheduler calls must find
# sched.c's (-Wl,-U,_sym would hide a missing symbol until a call). For the
# same reason ergo_task.c's link holds ergo_task_fiber.c, whose fiber mains
# it names, and ergo_tokens.c, whose alarm settling that file names.
.PHONY: test-darwin-os test-darwin-fs test-darwin-exec test-darwin-net

test-darwin-os: $(DARWIN_SCHED_SRCS) ergo_queue.c ergo_desc.c ergo_unwind.c ergo_task.c ergo_task_fiber.c ergo_tokens.c ergo_stack.c ergo_ref.c ergo_map.c ergo_std.c ergo_os_darwin.c ergo_os_darwin_test.c $(SCHED_HDRS)
	$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) ergo_queue.c ergo_desc.c ergo_unwind.c ergo_task.c ergo_task_fiber.c ergo_tokens.c ergo_stack.c ergo_ref.c ergo_map.c ergo_std.c ergo_os_darwin.c ergo_os_darwin_test.c -o ergo_os_darwin_test_bin
	./ergo_os_darwin_test_bin
	rm -f ergo_os_darwin_test_bin

test-darwin-fs: $(DARWIN_SCHED_SRCS) ergo_sys_fs_darwin.c ergo_fs.c ergo_fs_darwin_test.c $(SCHED_HDRS)
	$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) ergo_sys_fs_darwin.c ergo_fs.c ergo_fs_darwin_test.c -o ergo_fs_darwin_test_bin
	./ergo_fs_darwin_test_bin
	rm -f ergo_fs_darwin_test_bin

# ergo_exec_pipe_darwin.c, ergo_exec_detach_darwin.c and
# ergo_exec_ptyproc_darwin.c call ergo_exec_darwin.c's fork-locked pipe,
# fork and close, so each links it (ergo_exec_waitfor_darwin.c needs none).
# ergo_exec_darwin_bound_child.c is the program the memory-bound laws run.
test-darwin-exec: $(DARWIN_SCHED_SRCS) ergo_exec_darwin.c ergo_exec_darwin_test.c ergo_exec_darwin_bound_child.c ergo_exec_pipe_darwin.c ergo_exec_pipe_darwin_test.c ergo_exec_detach_darwin.c ergo_exec_detach_darwin_test.c ergo_exec_waitfor_darwin.c ergo_exec_waitfor_darwin_test.c ergo_exec_ptyproc_darwin.c ergo_exec_ptyproc_darwin_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) ergo_exec_darwin_bound_child.c -o ergo_exec_darwin_bound_child_bin
	$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) ergo_exec_darwin.c ergo_exec_darwin_test.c -o ergo_exec_darwin_test_bin
	./ergo_exec_darwin_test_bin
	rm -f ergo_exec_darwin_test_bin ergo_exec_darwin_bound_child_bin
	for t in pipe detach waitfor ptyproc; do \
		$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) ergo_exec_darwin.c ergo_exec_$${t}_darwin.c ergo_exec_$${t}_darwin_test.c -o ergo_exec_$${t}_darwin_test_bin && ./ergo_exec_$${t}_darwin_test_bin || exit 1; \
		rm -f ergo_exec_$${t}_darwin_test_bin; \
	done

test-darwin-net: $(DARWIN_SCHED_SRCS) ergo_net_darwin.c ergo_net_darwin_test.c $(SCHED_HDRS)
	$(DARWIN_TEST) $(DARWIN_SCHED_SRCS) ergo_net_darwin.c ergo_net_darwin_test.c -o ergo_net_darwin_test_bin
	./ergo_net_darwin_test_bin
	rm -f ergo_net_darwin_test_bin

# The host primitives (HOST-EXTERNS-NATIVE): std os's, io's, fs's and net's host
# bodies' C half, over direct system calls; host_test.c gives the
# arguments and environment it reads through ergo_rt_init. std signal's
# watch in ergo_os.c offers to a queue (ergo_queue.c), drops it
# (ergo_desc.c) and ends on a defect (ergo_task.c); those need ergo_ref.c,
# ergo_map.c and ergo_std.c. No scheduler: the watch's forwarder is a
# thread of its own.
HOST_SRCS = ergo_sys.c ergo_thread.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c ergo_io.c ergo_sys_fs.c ergo_fs.c ergo_os.c ergo_exec.c ergo_net.c ergo_queue.c ergo_desc.c ergo_unwind.c ergo_task.c ergo_ref.c ergo_map.c ergo_std.c

.PHONY: test-host

test-host: $(HOST_SRCS) host_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(HOST_SRCS) host_test.c -o host_test_asan_bin
	$(BOUND) ./host_test_asan_bin --laws
	rm -f host_test_asan_bin
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(sort $(HOST_SRCS) $(SCHED_SRCS)) host_sched_test.c -o host_sched_test_bin
	$(BOUND) ./host_sched_test_bin
	rm -f host_sched_test_bin

# ergo_fs.c's open flags (O_DIRECTORY, O_NOFOLLOW) on the build's own
# target, and cross-compiled for linux/arm64, whose bits differ from
# x86-64's, under qemu-user.
.PHONY: test-fs-flags test-fs-flags-arm64

test-fs-flags: $(HOST_SRCS) ergo_fs_flags_test.c ergo_rt.h
	$(CC) $(CFLAGS) -pthread $(HOST_SRCS) ergo_fs_flags_test.c -o ergo_fs_flags_test_bin
	$(BOUND) ./ergo_fs_flags_test_bin
	rm -f ergo_fs_flags_test_bin

test-fs-flags-arm64: $(HOST_SRCS) ergo_fs_flags_test.c ergo_rt.h
	$(ARM64_CC) $(CFLAGS) -pthread -static -mno-outline-atomics $(HOST_SRCS) ergo_fs_flags_test.c -o ergo_fs_flags_test_a64_bin
	$(BOUND) $(QEMU_ARM64) ./ergo_fs_flags_test_a64_bin
	rm -f ergo_fs_flags_test_a64_bin

.PHONY: test-exec-running

# The Running primitives' driver (runtime/v1/exec
# TestNativeExecRunningAgreesWithGo compares its answers with Go's): here
# under ASan and UBSan on a start read to its end and waited, an
# interactive cat written, closed, read with a chunk put back and stopped,
# and a replay; every handle dropped at the end.
.PHONY: ergo_slots_test

# The columnar typed-slot handle's and step trace's freestanding laws
# (ergo_slots_test.c): linked with no libc over the freestanding runtime.
ergo_slots_test: $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_slots.c ergo_slots_test.c free_start.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_slots.c free_start.c ergo_slots_test.c -o ergo_slots_test_bin
	$(BOUND) ./ergo_slots_test_bin
	rm -f ergo_slots_test_bin

# std testing's Script operations and std exec's Pipe, DetachedRun,
# WaitFor and PTY child primitives (ergo_script.c, ergo_exec_pipe.c,
# ergo_exec_detach.c, ergo_exec_waitfor.c, ergo_exec_ptyproc.c), each
# linked with no libc against the runtime sources its driver needs.
test-script-free: $(FREE_SCHED_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_script.c ergo_script_test.c free_start.c ergo_rt.h $(SCHED_HDRS)
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SCHED_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_script.c free_start.c ergo_script_test.c -o script_test_free_bin
	$(BOUND) ./script_test_free_bin
	rm -f script_test_free_bin

test-exec-pipe-free: $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_exec.c ergo_exec_pipe.c ergo_exec_pipe_test.c free_start.c ergo_rt.h ergo_os.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_exec.c ergo_exec_pipe.c free_start.c ergo_exec_pipe_test.c -o exec_pipe_test_free_bin
	$(BOUND) ./exec_pipe_test_free_bin
	rm -f exec_pipe_test_free_bin

test-exec-detach-free: $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_os.c ergo_exec_detach.c ergo_exec_detach_test.c free_start.c ergo_rt.h ergo_os.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) $(MAP_SRCS) $(REF_SRCS) ergo_os.c ergo_exec_detach.c free_start.c ergo_exec_detach_test.c -o exec_detach_test_free_bin
	$(BOUND) ./exec_detach_test_free_bin
	rm -f exec_detach_test_free_bin

test-exec-waitfor-free: $(FREE_SRCS) ergo_exec_waitfor.c ergo_exec_waitfor_test.c free_start.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) ergo_exec_waitfor.c free_start.c ergo_exec_waitfor_test.c -o exec_waitfor_test_free_bin
	$(BOUND) ./exec_waitfor_test_free_bin
	rm -f exec_waitfor_test_free_bin

test-exec-ptyproc-free: $(FREE_SRCS) ergo_exec_ptyproc.c ergo_exec_ptyproc_test.c ergo_rt.h ergo_os.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) ergo_exec_ptyproc.c ergo_exec_ptyproc_test.c -o exec_ptyproc_test_free_bin
	$(BOUND) ./exec_ptyproc_test_free_bin
	rm -f exec_ptyproc_test_free_bin

# The Running primitives: a script under ASan, then testdata/exec-running's,
# whose events must be the ones recorded from Go's twins (play.sh).
test-exec-running: $(HOST_SRCS) ergo_exec_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(HOST_SRCS) ergo_exec_test.c -o ergo_exec_test_bin
	printf 'start  30 30 313a33303a303a313a33303a303a323a7368303a303a31333a2f7573722f62696e3a2f62696e313a32323a2d6333303a6563686f206f75743b206563686f20657272203e26323b2065786974203331383a504154483d2f7573722f62696e3a2f62696e\npid\ndrain\nwait\nstart  31 30 313a33303a303a313a33303a303a333a636174303a303a31333a2f7573722f62696e3a2f62696e313a3031383a504154483d2f7573722f62696e3a2f62696e\nwrite 696e0a\nclosein\nreader\nnext\nunread 78 31\ndrain\nstop\nreplay 37 31 61 30 62 31\ndrain\nstop\n' | $(BOUND) ./ergo_exec_test_bin
	sh testdata/exec-running/play.sh $(BOUND) $(CURDIR)/ergo_exec_test_bin > exec_running_got.txt
	diff -u testdata/exec-running/want exec_running_got.txt
	rm -f ergo_exec_test_bin exec_running_got.txt

# The agreement's driver (internal/selfhostcheck TestNativeHostPrimitivesAgreeWithGo).
host_test_bin: $(HOST_SRCS) host_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(HOST_SRCS) host_test.c -o host_test_bin

clean:
	rm -f host_test_bin host_test_asan_bin host_sched_test_bin ergo_exec_test_bin exec_running_got.txt
	rm -f $(OBJS) libergort.a ergo_rt_test_bin ergo_stack_test_bin ergo_rt_test_free_bin ergo_rt_test_asan_bin sched_test_bin sched_test_asan_bin sched_test_tsan_bin io_test_bin io_test_asan_bin io_test_tsan_bin scope_test_bin scope_test_asan_bin scope_test_tsan_bin actor_test_bin actor_test_asan_bin actor_test_tsan_bin actor_clo_test_bin actor_clo_test_asan_bin actor_clo_test_tsan_bin

# The actors' and the scopes' events on seeded scripts, held to the events
# the Go route gave on them (testdata/actor-events, testdata/scope-events:
# play.sh). test-actor and test-scope play them.
.PHONY: actor-events scope-events test-actor-conform
test-actor: actor-events
test-scope: scope-events

actor-events: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_events_bin
	$(BOUND) sh testdata/actor-events/play.sh ./actor_events_bin; s=$$?; rm -f actor_events_bin; exit $$s

scope-events: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) -pthread $(SCOPE_SRCS) scope_test.c -o scope_events_bin
	$(BOUND) sh testdata/scope-events/play.sh ./scope_events_bin; s=$$?; rm -f scope_events_bin; exit $$s

# The native supervisor's traces against models/supervise (conform.sh), by
# the ergo at CONFORM_ERGO. bin/ergo-self's conform refuses these machines
# (their signals have fields) until it lists such signals as bin/ergo does.
CONFORM_ERGO ?= ../../bin/ergo
test-actor-conform: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_conform_bin
	$(BOUND) sh testdata/actor-events/conform.sh ./actor_conform_bin $(CONFORM_ERGO); s=$$?; rm -f actor_conform_bin; exit $$s
