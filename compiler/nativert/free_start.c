/* The process entry of a freestanding test, in the form of objfmt's
   DevStartX64 (nativelower.LinkProgram's start): ergo_rt_init(argc, argv,
   envp) sets the thread pointer to the thread-0 block, then main(argc,
   argv, envp); its result is the exit status. */
#include "ergo_os.h"

#if defined(__x86_64__)
__asm__(
    ".text\n"
    ".globl _start\n"
    "_start:\n"
    "\txor %ebp, %ebp\n"
    "\tmov (%rsp), %r12\n"
    "\tlea 8(%rsp), %r13\n"
    "\tlea 8(%r13,%r12,8), %r14\n"
    "\tand $-16, %rsp\n"
    "\tmov %r12, %rdi\n"
    "\tmov %r13, %rsi\n"
    "\tmov %r14, %rdx\n"
    "\tcall ergo_rt_init\n"
    "\tmov %r12, %rdi\n"
    "\tmov %r13, %rsi\n"
    "\tmov %r14, %rdx\n"
    "\tcall main\n"
    "\tmov %eax, %edi\n"
    "\tmov $231, %eax\n"
    "\tsyscall\n"
    "\thlt\n");
#elif defined(__aarch64__)
__asm__(
    ".text\n"
    ".globl _start\n"
    "_start:\n"
    "\tmov x29, #0\n"
    "\tmov x30, #0\n"
    "\tldr x19, [sp]\n"
    "\tadd x20, sp, #8\n"
    "\tadd x21, x20, x19, lsl #3\n"
    "\tadd x21, x21, #8\n"
    "\tmov x0, x19\n"
    "\tmov x1, x20\n"
    "\tmov x2, x21\n"
    "\tbl ergo_rt_init\n"
    "\tmov x0, x19\n"
    "\tmov x1, x20\n"
    "\tmov x2, x21\n"
    "\tbl main\n"
    "\tmov x8, #94\n"
    "\tsvc #0\n"
    "\tbrk #0\n");
#endif
