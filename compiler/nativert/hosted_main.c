/* The hosted Linux form's C entry (compiler/nativeabi/thread.ergo, the
   hosted Linux form): libc's start calls main. Its first statement
   publishes ergo_linux_sched_offset, the offset of the scheduler's
   initial-exec thread-local ergo_sched_tls from the thread pointer (one
   offset on every thread, fixed when the image is loaded), before
   ergo_rt_init can start a thread that reaches lowered code; then it sets
   the runtime up and runs the program's own entry, ergo_main
   (HostedEntrySymbol), on the same arguments. Only the hosted form links
   it; the freestanding form's start is objfmt's _start. */
#include "ergo_os.h"
#include "sched.h"

#if !defined(__linux__) || defined(ERGO_FREESTANDING)
#error "hosted_main.c is the hosted Linux form's entry"
#endif

/* Read by hosted prologues (HostedLinuxSchedSlotSymbol). */
uint64_t ergo_linux_sched_offset;

/* The thread pointer's value: %fs:0 on amd64 (the TLS ABI's self
   pointer), TPIDR_EL0 on arm64. */
static uintptr_t hosted_tp(void) {
    uintptr_t tp;
#if defined(__x86_64__)
    __asm__("mov %%fs:0, %0" : "=r"(tp));
#elif defined(__aarch64__)
    __asm__("mrs %0, tpidr_el0" : "=r"(tp));
#else
#error "hosted_main.c: the hosted Linux form is amd64 and arm64"
#endif
    return tp;
}

int ergo_main(int argc, char **argv, char **envp);

int main(int argc, char **argv, char **envp) {
    ergo_linux_sched_offset = (uint64_t)((uintptr_t)&ergo_sched_tls - hosted_tp());
    ergo_rt_init(argc, argv, envp);
    return ergo_main(argc, argv, envp);
}
