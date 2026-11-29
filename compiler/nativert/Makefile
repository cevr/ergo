CC ?= gcc
CFLAGS ?= -std=c11 -Wall -Wextra -Werror -O2
ASAN_FLAGS = -fsanitize=address,undefined -g
# Freestanding: no libc headers' wrappers, no stack-protector canary (it reads
# libc's thread pointer), no libc or crt at link time.
FREE_FLAGS = -ffreestanding -fno-stack-protector -fno-pie -fno-common -DERGO_FREESTANDING
FREE_LDFLAGS = -nostdlib -static -no-pie

# The hosted runtime: actors keep libc's setjmp/longjmp, abort and TLS (NB-5).
SRCS = ergo_sys.c ergo_alloc.c ergo_rc.c ergo_arena.c ergo_actor.c ergo_die.c ergo_io.c
# The freestanding runtime: no libc at all; ergo_mem.c gives the memory
# routines the compiler may call.
FREE_SRCS = ergo_sys.c ergo_alloc.c ergo_mem.c ergo_rc.c ergo_arena.c ergo_io.c ergo_frames.c
# std's primitives (ergo_std.c), linked into both runtimes; their laws are
# ergo_std_test.c, run hosted under ASan and UBSan and freestanding.
STD_SRCS = ergo_std.c
OBJS = $(SRCS:.c=.o)

# The scheduler (NB-5A): hosted, with pthreads. Each test run has a
# kernel-enforced memory bound: a cgroup scope where systemd-run exists.
SCHED_SRCS = fiber.c sched.c
SCHED_HDRS = sched.h fiber.h ergo_rt.h
BOUND ?= $(shell command -v systemd-run >/dev/null 2>&1 && echo systemd-run --user --scope -q -p MemoryMax=2G -p MemorySwapMax=0 --)

.PHONY: all test test-hosted test-freestanding test-asan test-std test-std-asan test-std-freestanding test-std-compile test-sched test-sched-asan test-sched-tsan clean

all: libergort.a

%.o: %.c ergo_rt.h
	$(CC) $(CFLAGS) -c $< -o $@

libergort.a: $(OBJS)
	$(AR) rcs $@ $(OBJS)

test: test-hosted test-freestanding test-std test-sched test-sched-asan test-sched-tsan

test-hosted: $(SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(SRCS) ergo_rt_test.c -o ergo_rt_test_bin
	./ergo_rt_test_bin --layout
	rm -f ergo_rt_test_bin

test-freestanding: $(FREE_SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(FREE_FLAGS) $(FREE_LDFLAGS) $(FREE_SRCS) ergo_rt_test.c -o ergo_rt_test_free_bin
	./ergo_rt_test_free_bin --layout
	rm -f ergo_rt_test_free_bin

test-asan: $(SRCS) ergo_rt_test.c ergo_rt.h
	$(CC) $(CFLAGS) $(ASAN_FLAGS) $(SRCS) ergo_rt_test.c -o ergo_rt_test_asan_bin
	./ergo_rt_test_asan_bin --layout
	rm -f ergo_rt_test_asan_bin

test-sched: $(SCHED_SRCS) sched_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) -pthread $(SCHED_SRCS) sched_test.c -o sched_test_bin
	$(BOUND) ./sched_test_bin
	rm -f sched_test_bin

test-sched-asan: $(SCHED_SRCS) sched_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) $(ASAN_FLAGS) -pthread $(SCHED_SRCS) sched_test.c -o sched_test_asan_bin
	$(BOUND) ./sched_test_asan_bin
	rm -f sched_test_asan_bin

test-sched-tsan: $(SCHED_SRCS) sched_test.c $(SCHED_HDRS)
	$(CC) $(CFLAGS) -fsanitize=thread -g -pthread $(SCHED_SRCS) sched_test.c -o sched_test_tsan_bin
	$(BOUND) ./sched_test_tsan_bin
	rm -f sched_test_tsan_bin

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

clean:
	rm -f $(OBJS) libergort.a ergo_rt_test_bin ergo_rt_test_free_bin ergo_rt_test_asan_bin sched_test_bin sched_test_asan_bin sched_test_tsan_bin
