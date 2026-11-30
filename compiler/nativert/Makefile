CC ?= gcc
CFLAGS ?= -std=c11 -Wall -Wextra -Werror -O2
ASAN_FLAGS = -fsanitize=address,undefined -g
# Freestanding: no libc headers' wrappers, no stack-protector canary (it reads
# libc's thread pointer), no libc or crt at link time.
FREE_FLAGS = -ffreestanding -fno-stack-protector -fno-pie -fno-common -DERGO_FREESTANDING
FREE_LDFLAGS = -nostdlib -static -no-pie

# The hosted runtime: actors keep libc's setjmp/longjmp, abort and TLS (NB-5).
SRCS = ergo_sys.c ergo_alloc.c ergo_rc.c ergo_arena.c ergo_actor.c ergo_die.c ergo_io.c ergo_profile.c
# The freestanding runtime: no libc at all; ergo_mem.c gives the memory
# routines the compiler may call.
FREE_SRCS = ergo_sys.c ergo_alloc.c ergo_mem.c ergo_rc.c ergo_arena.c ergo_io.c ergo_frames.c ergo_profile.c
# std's primitives (ergo_std.c), linked into both runtimes; their laws are
# ergo_std_test.c, run hosted under ASan and UBSan and freestanding.
STD_SRCS = ergo_std.c
OBJS = $(SRCS:.c=.o)

# The scheduler (NB-5A): hosted, with pthreads. Each test run has a
# kernel-enforced memory bound: a cgroup scope where systemd-run exists.
SCHED_SRCS = fiber.c sched.c io_linux_uring.c io_darwin_kqueue.c io_fake.c
SCHED_HDRS = sched.h fiber.h ergo_rt.h
# Frame scopes and tasks over the scheduler (NB-5A r3).
SCOPE_SRCS = $(SCHED_SRCS) scope.c
SCOPE_HDRS = $(SCHED_HDRS) scope.h
# Actors over the scheduler (NB-5A r4).
ACTOR_SRCS = $(SCHED_SRCS) actor.c sup.c
ACTOR_HDRS = $(SCHED_HDRS) actor.h
BOUND ?= $(shell command -v systemd-run >/dev/null 2>&1 && echo systemd-run --user --scope -q -p MemoryMax=2G -p MemorySwapMax=0 --)

.PHONY: all test test-hosted test-freestanding test-asan test-sched test-sched-asan test-sched-tsan test-io test-io-asan test-io-tsan test-scope test-scope-asan test-scope-tsan test-actor test-actor-asan test-actor-tsan clean

all: libergort.a

%.o: %.c ergo_rt.h
	$(CC) $(CFLAGS) -c $< -o $@

libergort.a: $(OBJS)
	$(AR) rcs $@ $(OBJS)

test: test-hosted test-freestanding test-sched test-sched-asan test-sched-tsan test-io test-io-asan test-io-tsan test-scope test-scope-asan test-scope-tsan test-actor test-actor-asan test-actor-tsan

test-hosted: $(SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(SRCS) ergo_rt_test.c -o ergo_rt_test_bin
	./ergo_rt_test_bin --layout
	rm -f ergo_rt_test_bin ergo_profile_test.*

test-freestanding: $(FREE_SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) ergo_rt_test.c -o ergo_rt_test_free_bin
	./ergo_rt_test_free_bin --layout
	rm -f ergo_rt_test_free_bin ergo_profile_test.*

test-asan: $(SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(SRCS) ergo_rt_test.c -o ergo_rt_test_asan_bin
	./ergo_rt_test_asan_bin --layout
	rm -f ergo_rt_test_asan_bin ergo_profile_test.*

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

.PHONY: test-std test-std-asan test-std-freestanding test-std-compile

test-std: test-std-asan test-std-freestanding

# Compiles std's primitives and their laws alone, on a target the system
# layer (ergo_sys.c) does not support yet, such as macOS.
test-std-compile: $(STD_SRCS) ergo_std_test.c ergo_rt.h
	$(CC) $(CFLAGS) -c $(STD_SRCS) -o ergo_std_compile.o
	$(CC) $(CFLAGS) -c ergo_std_test.c -o ergo_std_test_compile.o
	rm -f ergo_std_compile.o ergo_std_test_compile.o

test-std-asan: $(SRCS) $(STD_SRCS) ergo_std_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(SRCS) $(STD_SRCS) ergo_std_test.c -o ergo_std_test_asan_bin
	$(BOUND) ./ergo_std_test_asan_bin
	rm -f ergo_std_test_asan_bin

test-std-freestanding: $(FREE_SRCS) $(STD_SRCS) ergo_std_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) $(STD_SRCS) ergo_std_test.c -o ergo_std_test_free_bin
	./ergo_std_test_free_bin
	rm -f ergo_std_test_free_bin

test-scope: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) -pthread $(SCOPE_SRCS) scope_test.c -o scope_test_bin
	$(BOUND) ./scope_test_bin
	rm -f scope_test_bin

test-scope-asan: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(SCOPE_SRCS) scope_test.c -o scope_test_asan_bin
	$(BOUND) ./scope_test_asan_bin
	rm -f scope_test_asan_bin

test-scope-tsan: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(SCOPE_SRCS) scope_test.c -o scope_test_tsan_bin
	$(BOUND) ./scope_test_tsan_bin
	rm -f scope_test_tsan_bin

# The scope script player for scripts/scopeagree and the receipt.
scope_test_bin: $(SCOPE_SRCS) scope_test.c $(SCOPE_HDRS)
	$(CC) $(CFLAGS) -pthread $(SCOPE_SRCS) scope_test.c -o scope_test_bin

test-actor: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_test_bin
	$(BOUND) ./actor_test_bin
	rm -f actor_test_bin

test-actor-asan: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS)
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_test_asan_bin
	$(BOUND) ./actor_test_asan_bin
	rm -f actor_test_asan_bin

test-actor-tsan: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -fsanitize=thread -DERGO_WANT_TSAN -g -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_test_tsan_bin
	$(BOUND) ./actor_test_tsan_bin
	rm -f actor_test_tsan_bin

# The agreement's player (scripts/actoragree).
actor_test_bin: $(ACTOR_SRCS) actor_test.c actor_surface_test.c actor_test.h $(ACTOR_HDRS)
	$(CC) $(CFLAGS) -pthread $(ACTOR_SRCS) actor_test.c actor_surface_test.c -o actor_test_bin

# The host primitives (HOST-EXTERNS-NATIVE): std os's, io's and fs's host
# bodies' C half, over direct system calls; host_test.c gives the
# runtime's argv/envp readers and the raw call until ergo_rt_init lands.
HOST_SRCS = ergo_sys.c ergo_alloc.c ergo_rc.c ergo_io.c ergo_sys_fs.c ergo_fs.c ergo_os.c

.PHONY: test-host

test-host: $(HOST_SRCS) host_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(HOST_SRCS) host_test.c -o host_test_asan_bin
	$(BOUND) ./host_test_asan_bin --laws
	rm -f host_test_asan_bin

# The agreement's driver (internal/selfhostcheck TestNativeHostPrimitivesAgreeWithGo).
host_test_bin: $(HOST_SRCS) host_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(HOST_SRCS) host_test.c -o host_test_bin

clean:
	rm -f host_test_bin host_test_asan_bin
	rm -f $(OBJS) libergort.a ergo_rt_test_bin ergo_rt_test_free_bin ergo_rt_test_asan_bin sched_test_bin sched_test_asan_bin sched_test_tsan_bin io_test_bin io_test_asan_bin io_test_tsan_bin scope_test_bin scope_test_asan_bin scope_test_tsan_bin actor_test_bin actor_test_asan_bin actor_test_tsan_bin
