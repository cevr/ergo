#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <signal.h>
#include <time.h>
#include <sys/ptrace.h>
#include <sys/syscall.h>
#include <sys/user.h>
#include <sys/wait.h>
#include <unistd.h>
/* trace LOG PROG: logs write(1|2) and read(0) calls of every thread. */
int main(int c, char **v) {
    FILE *f = fopen(v[1], "w");
    pid_t p = fork();
    if (p == 0) { ptrace(PTRACE_TRACEME, 0, 0, 0); raise(SIGSTOP); execv(v[2], v + 2); _exit(127); }
    int st, code = 0; (void)c;
    waitpid(p, &st, 0);
    ptrace(PTRACE_SETOPTIONS, p, 0, PTRACE_O_TRACECLONE | PTRACE_O_TRACEFORK | PTRACE_O_TRACEVFORK | PTRACE_O_TRACESYSGOOD | PTRACE_O_EXITKILL);
    ptrace(PTRACE_SYSCALL, p, 0, 0);
    struct timespec t0; clock_gettime(CLOCK_MONOTONIC, &t0);
    for (;;) {
        pid_t w = waitpid(-1, &st, __WALL);
        if (w < 0) break;
        if (WIFEXITED(st) || WIFSIGNALED(st)) { if (w == p) code = WIFEXITED(st) ? WEXITSTATUS(st) : 128 + WTERMSIG(st); continue; }
        int sig = WSTOPSIG(st), pass = 0;
        if (sig == (SIGTRAP | 0x80)) {
            struct user_regs_struct r; ptrace(PTRACE_GETREGS, w, 0, &r);
            struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t);
            long s = t.tv_sec - t0.tv_sec - (t.tv_nsec < t0.tv_nsec);
            int enter = (long)r.rax == -38;
            if (enter && r.orig_rax == SYS_write && (r.rdi == 1 || r.rdi == 2)) fprintf(f, "%lds write(%lld, %lld bytes)\n", s, r.rdi, r.rdx);
            if (enter && r.orig_rax == SYS_read && r.rdi == 0) fprintf(f, "%lds read(0)\n", s);
            if (enter && (r.orig_rax == SYS_nanosleep || r.orig_rax == SYS_io_uring_enter)) fprintf(f, "%lds %s\n", s, r.orig_rax == SYS_nanosleep ? "nanosleep" : "io_uring_enter");
        } else if (sig != SIGTRAP && sig != SIGSTOP) pass = sig;
        ptrace(PTRACE_SYSCALL, w, 0, pass);
    }
    fclose(f);
    return code;
}
