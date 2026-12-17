/* ergo_task_fiber.c: a std/task Task on its own fiber, the bridge between
   ergo_task.c's typed cells (ErgoTypeDesc) and the M:N scheduler
   (sched.c). Its own unit of linking: sched.c knows no type descriptor and
   ergo_task.c no scheduler, so a program that spawns no task links neither
   this file nor the scheduler (objfmt's archive rule; ergo_task.c's
   reference to ergo_task_fiber_main is weak).

   A task runs on a pooled fiber with its own exit stack (the run record's
   first word, which ergo_task.c's exit frames find through the thread
   block's fiber at %fs:24) and the scheduler's stack limit at %fs:16 and
   grant at %fs:8. Its end writes the cell as Go's inline run does, runs
   what its exit stack still holds, and drops the body and its reference
   to the cell. Outside a scheduler it runs inline, where it is spawned;
   a program nb2 emits that spawns runs its Main under the scheduler
   (ergo_main_on_fiber), so its tasks start after their starter goes on. */

#include "ergo_rt.h"
#include "fiber.h"

/* The task and Set member fibers that have not ended, and the fiber
   parked in ergo_task_drain until none has (one worker: plain words). */
static int64_t live_tasks;
static ErgoFiber *drainer;

static void task_fiber_ended(void) {
    live_tasks -= 1;
    if (live_tasks == 0 && drainer != NULL) {
        ErgoFiber *d = drainer;
        drainer = NULL;
        ergo_wake(d);
    }
}

void ergo_task_drain(void) {
    if (ergo_fiber_self() == NULL) {
        return;
    }
    while (live_tasks > 0) {
        drainer = ergo_fiber_self();
        ergo_park();
    }
}

/* A child spawned by a fiber whose stop is pending is born stopped (Go's
   child of a cancelled task); one an exit action spawns is not, as the
   action runs masked (I2), which ergo_fiber_stopping reads. */
static void task_fiber_born(ErgoFiber *f) {
    if (ergo_fiber_stopping()) {
        ergo_fiber_stop(f);
    }
}

typedef struct TaskRun {
    ErgoExits exits;
    void *cell;
    void *body;
    uint64_t tags;
    int64_t poff;
} TaskRun;

void ergo_task_fiber_main(void *arg) {
    TaskRun *r = (TaskRun *)arg;
    ergo_task_run(r->cell, r->body, r->tags, r->poff);
    ergo_exit_unwind();
    ergo_closure_drop(r->body);
    ergo_handle_drop(r->cell);
    ergo_free(r);
    task_fiber_ended();
}

/* The parent fiber's remaining step budget for a child task: 0 when it
   has none. Native budgets live on one fiber, so an unshielded child
   starts with what the parent has left; a scheduler limit of 0 means
   unlimited, so an exhausted parent gives 1 (the tightest limit it can). */
static uint64_t task_fiber_parent_limit(void) {
    ErgoFiber *pf = ergo_fiber_self();
    if (pf == NULL || pf->steps_limit == 0u) {
        return 0u;
    }
    ErgoSchedTLS *tls = ERGO_SCHED_TLS_PTR();
    int64_t left = tls->steps_remaining < 0 ? 0 : tls->steps_remaining;
    uint64_t granted = (uint64_t)pf->granted;
    uint64_t spent = pf->steps_used + (granted >= (uint64_t)left ? granted - (uint64_t)left : 0u);
    if (pf->steps_limit <= spent) {
        return 1u;
    }
    return pf->steps_limit - spent;
}

void *ergo_task_spawn(void *body, const ErgoTypeDesc *t, const ErgoTypeDesc *e, uint64_t tags, int64_t poff) {
    void *k = ergo_task_cell(t, e);
    if (ergo_fiber_self() == NULL) {
        ergo_task_run(k, body, tags, poff);
        return k;
    }
    TaskRun *r = (TaskRun *)ergo_alloc(sizeof(TaskRun));
    r->exits = (ErgoExits){ .stack = NULL, .len = 0u, .cap = 0u, .in_action = 0, .ctx_head = NULL, .boundary = NULL, .unwinding = 0 };
    r->cell = ergo_rc_dup(k);
    r->body = ergo_rc_dup(body);
    r->tags = tags;
    r->poff = poff;
    uint64_t limit = task_fiber_parent_limit();
    ErgoFiber *f = ergo_spawn_limited(ergo_task_fiber_main, r, limit);
    if (f == NULL) {
        static const uint8_t text[] = "fatal error: nb2: cannot map a task's stack\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
    task_fiber_born(f);
    live_tasks += 1;
    *ergo_task_fiber_word(k) = f;
    return k;
}

/* Main's status once its body returned: the run then ends, as Go's does
   when main returns, even if a task still waits. */
static int main_ended;
static int64_t main_status;

/* Every fiber waits and nothing can wake one. When Main has returned, the
   run ends with its status, the tasks still waiting (Go ends with main).
   Else it is the Go route's end: its runtime's report and exit status 2
   after the held output, as ergo_queue.c's wait off a fiber. No exit
   action runs: Go's fatal error runs no deferred call. */
_Noreturn static void all_asleep(void) {
    static const uint8_t text[] = "fatal error: all goroutines are asleep - deadlock!\n";
    ergo_stdout_flush();
    if (main_ended) {
        ergo_sys_exit((int32_t)main_status);
    }
    (void)ergo_write(2, text, (int64_t)(sizeof(text) - 1u));
    ergo_sys_exit(2);
}

/* A task's stack: Go grows a goroutine's stack to the same 1e9-byte
   limit as main's, so a task's pooled slot is reserved to Main's limit
   (ergo_stack.c: 1 GiB). The pool maps slots 16 at a time, so under
   RLIMIT_AS, which counts every reservation, a slot is at most a
   sixty-fourth of it (the first region a quarter, as Main's), and under
   RLIMIT_DATA at most a quarter of it; a power of two, never below
   ERGO_STACK_RESERVE.

   On Linux amd64 the slot grows in place, as a goroutine's stack grows
   (task_stack_commit): the pool reserves its regions untouchable, so
   RLIMIT_DATA (the bound a test runs a program under) counts none of
   them; a fresh task's stack is its slot's top ERGO_STACK_RESERVE, and
   the prologue's slow path (ergo_stack_grow_trap, which nb2 emits in a
   program that spawns) doubles it toward the slot's low end. So a task
   costs the data bound what its stack holds: tasks by the thousand and
   one recursing to its slot both run under it, as Go's do. */
static size_t task_stack_reserve(void) {
    uint64_t as = ergo_sys_rlimit(9); /* RLIMIT_AS */
    uint64_t data = ergo_sys_rlimit(2); /* RLIMIT_DATA */
    uint64_t cap = (uint64_t)1 << 30;
    if (as / 64u < cap) {
        cap = as / 64u;
    }
    /* A stack that grows in place counts against RLIMIT_DATA as it grows:
       at most a quarter of it, so a runaway recursion ends as Go's stack
       overflow, not as the bound's out of memory. */
    if (data / 4u < cap) {
        cap = data / 4u;
    }
    uint64_t r = (uint64_t)ERGO_STACK_RESERVE;
    while (r * 2u <= cap) {
        r *= 2u;
    }
    return (size_t)r;
}

/* The writable top of a fresh task's slot: ERGO_STACK_RESERVE where the
   stack grows in place (ergo_stack_grow_trap), else the whole slot. */
static size_t task_stack_commit(size_t reserve) {
#if defined(__x86_64__) && !defined(__APPLE__)
    return reserve > (size_t)ERGO_STACK_RESERVE ? (size_t)ERGO_STACK_RESERVE : 0u;
#else
    (void)reserve;
    return 0u;
#endif
}

#if defined(__x86_64__) && !defined(__APPLE__)
/* The prologue's slow path in a program that spawns: sp less the
   routine's use is below the stack limit. The stack grows in place and
   the prologue compares again; at the slot's low end it is Go's stack
   overflow, and pages the kernel refuses are Go's out-of-memory end. Runs
   in the margin below the limit, which is writable. */
void ergo_stack_grow_slow(void);
void ergo_stack_grow_slow(void) {
    int r = ergo_fiber_stack_grow();
    if (r == -1) {
        ergo_stack_overflow();
    }
    if (r != 0) {
        static const char text[] = "runtime: out of memory: cannot grow a task's stack\nfatal error: out of memory\n";
        ergo_stdout_flush();
        (void)ergo_write(2, (const uint8_t *)text, (int64_t)(sizeof(text) - 1u));
        ergo_sys_exit(2);
    }
}

/* ergo_stack_grow_trap: the entry the prologue calls, before its frame
   is written. It keeps every general register and xmm0-15 (the flags are
   dead: the prologue compares again), as ergo_steps_trap does, and aligns
   the stack for the C call. */
__asm__(
    ".text\n"
    ".globl ergo_stack_grow_trap\n"
    ".type ergo_stack_grow_trap,@function\n"
    "ergo_stack_grow_trap:\n"
    "\tpushq %rbp\n"
    "\tmovq %rsp, %rbp\n"
    "\tandq $-16, %rsp\n"
    "\tsubq $336, %rsp\n"
    "\tmovq %rax, 256(%rsp)\n"
    "\tmovq %rcx, 264(%rsp)\n"
    "\tmovq %rdx, 272(%rsp)\n"
    "\tmovq %rsi, 280(%rsp)\n"
    "\tmovq %rdi, 288(%rsp)\n"
    "\tmovq %r8, 296(%rsp)\n"
    "\tmovq %r9, 304(%rsp)\n"
    "\tmovq %r10, 312(%rsp)\n"
    "\tmovq %r11, 320(%rsp)\n"
    "\tmovdqa %xmm0, 0(%rsp)\n"
    "\tmovdqa %xmm1, 16(%rsp)\n"
    "\tmovdqa %xmm2, 32(%rsp)\n"
    "\tmovdqa %xmm3, 48(%rsp)\n"
    "\tmovdqa %xmm4, 64(%rsp)\n"
    "\tmovdqa %xmm5, 80(%rsp)\n"
    "\tmovdqa %xmm6, 96(%rsp)\n"
    "\tmovdqa %xmm7, 112(%rsp)\n"
    "\tmovdqa %xmm8, 128(%rsp)\n"
    "\tmovdqa %xmm9, 144(%rsp)\n"
    "\tmovdqa %xmm10, 160(%rsp)\n"
    "\tmovdqa %xmm11, 176(%rsp)\n"
    "\tmovdqa %xmm12, 192(%rsp)\n"
    "\tmovdqa %xmm13, 208(%rsp)\n"
    "\tmovdqa %xmm14, 224(%rsp)\n"
    "\tmovdqa %xmm15, 240(%rsp)\n"
    "\tcall ergo_stack_grow_slow\n"
    "\tmovdqa 0(%rsp), %xmm0\n"
    "\tmovdqa 16(%rsp), %xmm1\n"
    "\tmovdqa 32(%rsp), %xmm2\n"
    "\tmovdqa 48(%rsp), %xmm3\n"
    "\tmovdqa 64(%rsp), %xmm4\n"
    "\tmovdqa 80(%rsp), %xmm5\n"
    "\tmovdqa 96(%rsp), %xmm6\n"
    "\tmovdqa 112(%rsp), %xmm7\n"
    "\tmovdqa 128(%rsp), %xmm8\n"
    "\tmovdqa 144(%rsp), %xmm9\n"
    "\tmovdqa 160(%rsp), %xmm10\n"
    "\tmovdqa 176(%rsp), %xmm11\n"
    "\tmovdqa 192(%rsp), %xmm12\n"
    "\tmovdqa 208(%rsp), %xmm13\n"
    "\tmovdqa 224(%rsp), %xmm14\n"
    "\tmovdqa 240(%rsp), %xmm15\n"
    "\tmovq 256(%rsp), %rax\n"
    "\tmovq 264(%rsp), %rcx\n"
    "\tmovq 272(%rsp), %rdx\n"
    "\tmovq 280(%rsp), %rsi\n"
    "\tmovq 288(%rsp), %rdi\n"
    "\tmovq 296(%rsp), %r8\n"
    "\tmovq 304(%rsp), %r9\n"
    "\tmovq 312(%rsp), %r10\n"
    "\tmovq 320(%rsp), %r11\n"
    "\tmovq %rbp, %rsp\n"
    "\tpopq %rbp\n"
    "\tret\n"
    ".size ergo_stack_grow_trap,.-ergo_stack_grow_trap\n"
    ".section .note.GNU-stack,\"\",@progbits\n"
    ".text\n");
#endif

typedef struct MainRun {
    int64_t (*body)(int64_t);
    int64_t argc;
    int64_t status;
} MainRun;

static void main_fiber(void *arg) {
    MainRun *m = (MainRun *)arg;
    m->status = m->body(m->argc);
    main_status = m->status;
    main_ended = 1;
}

/* One worker (values that cross tasks are not yet counted atomically),
   the real reactor and clock; the root fiber keeps Main's region and its
   limit (ergo_stack_start), a task's limit sits Main's margin above its
   slot's low end, and its slot is reserved to Main's limit
   (task_stack_reserve). Without a region (a small RLIMIT_AS) the root
   takes a pooled slot like a task, and its overflow is reported as a
   task's. */
int64_t ergo_main_on_fiber(int64_t (*body)(int64_t), int64_t argc) {
    MainRun m = { body, argc, 0 };
    /* ergo_stack_start maps Main's region and writes its limit, the margin
       above the region's low end; the root fiber takes the region whole. */
    uint8_t *top = (uint8_t *)ergo_stack_start();
    uint8_t *low = NULL;
    if (top != NULL) {
        low = (uint8_t *)(ERGO_TB_FIELD(sched).stack_limit - (uintptr_t)ERGO_STACK_MARGIN);
    }
    ErgoSchedConfig cfg = { 0 };
    cfg.workers = 1u;
    cfg.root_stack = low;
    cfg.root_stack_size = low != NULL ? (size_t)(top - low) : 0u;
    cfg.stack_margin = (size_t)ERGO_STACK_MARGIN;
    cfg.stack_reserve = task_stack_reserve();
    cfg.stack_commit = task_stack_commit(cfg.stack_reserve);
    cfg.all_asleep = all_asleep;
    if (ergo_sched_run(&cfg, main_fiber, &m, NULL) != 0) {
        static const uint8_t text[] = "fatal error: nb2: cannot start the scheduler\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
    return m.status;
}

/* A Set's member on its own fiber: the body runs with its own exit stack
   and the context chain head its starter had at Go, its end is recorded
   as ergo_set_go's (ergo_set_member_end), and the last member to end wakes
   every fiber parked in ergo_set_join. The fiber is detached: the Set's
   running count, not a join, says when its members have ended. */
typedef struct SetRun {
    ErgoExits exits;
    void *set;
    void *body;
    uint64_t tags;
    int64_t id;
    /* The member's fiber and the next running member of its Set (the
       Set's members word heads the list). */
    ErgoFiber *fiber;
    struct SetRun *next;
} SetRun;

/* In ergo_task.c: the Set assigns each Go a member id and runs the member's
   policy loop (restart after a decided defect, ending the Set otherwise). */
int64_t ergo_set_take_id(void *h);
int64_t ergo_set_member_run(void *h, void *body, uint64_t tags, int64_t id);

/* Takes r off its Set's list of running members. */
static void set_unlist(SetRun *r) {
    SetRun **at = (SetRun **)ergo_set_members_word(r->set);
    while (*at != NULL && *at != r) {
        at = &(*at)->next;
    }
    if (*at == r) {
        *at = r->next;
    }
    r->next = NULL;
}

/* Stops every member of the Set still running (runtime/v1/set.go's end:
   the member whose end closed the Set interrupts the others). */
static void set_stop_members(void *h) {
    for (SetRun *o = (SetRun *)*ergo_set_members_word(h); o != NULL; o = o->next) {
        ergo_fiber_stop(o->fiber);
    }
}

/* A fiber parked in ergo_set_join, on its own stack, listed in the Set's
   waiters word until the last member's end wakes it. */
typedef struct SetWaiter {
    ErgoFiber *fiber;
    struct SetWaiter *next;
    int listed;
} SetWaiter;

void ergo_set_fiber_main(void *arg) {
    SetRun *r = (SetRun *)arg;
    int64_t closes = ergo_set_member_run(r->set, r->body, r->tags, r->id);
    set_unlist(r);
    if (closes != 0) {
        set_stop_members(r->set);
    }
    if (r->exits.ctx_head != NULL) {
        ergo_handle_drop(r->exits.ctx_head);
        r->exits.ctx_head = NULL;
    }
    ergo_exit_unwind();
    int64_t *running = ergo_set_running_word(r->set);
    *running -= 1;
    if (*running == 0) {
        void **w = ergo_set_waiters_word(r->set);
        SetWaiter *n = (SetWaiter *)*w;
        *w = NULL;
        while (n != NULL) {
            SetWaiter *next = n->next;
            n->listed = 0;
            ergo_wake(n->fiber);
            n = next;
        }
    }
    ergo_closure_drop(r->body);
    ergo_handle_drop(r->set);
    ergo_free(r);
    task_fiber_ended();
}

int64_t ergo_set_spawn(void *h, void *body, uint64_t tags) {
    if (ergo_set_closed(h)) {
        return 1;
    }
    if (ergo_fiber_self() == NULL) {
        return ergo_set_go(h, body, tags);
    }
    SetRun *r = (SetRun *)ergo_alloc(sizeof(SetRun));
    r->exits = (ErgoExits){ .stack = NULL, .len = 0u, .cap = 0u, .in_action = 0, .ctx_head = ergo_rc_dup(ergo_task_ctx_get()), .boundary = NULL, .unwinding = 0 };
    r->set = ergo_rc_dup(h);
    r->body = ergo_rc_dup(body);
    r->tags = tags;
    r->id = ergo_set_take_id(h);
    *ergo_set_running_word(h) += 1;
    ErgoFiber *f = ergo_spawn(ergo_set_fiber_main, r);
    if (f == NULL) {
        static const uint8_t text[] = "fatal error: nb2: cannot map a task's stack\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
    r->fiber = f;
    r->next = (SetRun *)*ergo_set_members_word(h);
    *ergo_set_members_word(h) = r;
    task_fiber_born(f);
    live_tasks += 1;
    ergo_detach(f);
    return 0;
}

void ergo_set_join(void *h) {
    int64_t *running = ergo_set_running_word(h);
    SetWaiter me = { ergo_fiber_self(), NULL, 0 };
    while (*running > 0) {
        if (me.listed == 0) {
            void **w = ergo_set_waiters_word(h);
            me.next = (SetWaiter *)*w;
            me.listed = 1;
            *w = &me;
        }
        ergo_park();
    }
}

void ergo_task_join(void *h) {
    void **w = ergo_task_fiber_word(h);
    ErgoFiber *f = (ErgoFiber *)*w;
    if (f == NULL) {
        return;
    }
    if (ergo_fiber_self() == NULL) {
        static const uint8_t text[] = "fatal error: nb2: a task spawned on a fiber is joined outside the scheduler\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
    *w = NULL;
    TaskRun *r = (TaskRun *)f->arg;
    ErgoFiberResult res = ergo_join(f);
    if (res.status == ERGO_FIBER_STACK_OVERFLOW) {
        ergo_stack_overflow();
    }
    if (res.status == ERGO_FIBER_OVER_STEPS) {
        ergo_task_set_status(h, 4);
        if (r != NULL) {
            ergo_task_set_defect(h, ergo_exit_unwind_of(&r->exits));
            if (r->exits.ctx_head != NULL) {
                ergo_handle_drop(r->exits.ctx_head);
                r->exits.ctx_head = NULL;
            }
            ergo_closure_drop(r->body);
            ergo_handle_drop(r->cell);
            ergo_free(r);
            task_fiber_ended();
        }
    } else if (res.status == ERGO_FIBER_STOPPED) {
        ergo_task_set_status(h, 3);
    }
}
