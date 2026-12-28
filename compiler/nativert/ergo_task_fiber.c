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
#include "ergo_os.h"
#include "ergo_unwind.h"
#include "fiber.h"

/* The task and Set member fibers that have not ended, and the fiber
   parked in ergo_task_drain until none has. Tasks start and end on every
   worker at once: both words are atomic. The drainer names itself, then
   reads the count; the last end takes the drainer's name and wakes it.
   Whichever of the two takes the name back, the wake is never lost, and
   a wake the drainer did not park for is taken before it returns. */
static _Atomic int64_t live_tasks;
static _Atomic(ErgoFiber *) drainer;

static void task_fiber_ended(void) {
    if (atomic_fetch_sub(&live_tasks, 1) == 1) {
        ErgoFiber *d = atomic_exchange(&drainer, NULL);
        if (d != NULL) {
            ergo_wake(d);
        }
    }
}

/* ergo_tokens.c's, linked when the program arms a StopAfter alarm: it ends
   every alarm still armed and gives the count of their timers whose one
   call is to come, whose last call wakes the drainer. */
__attribute__((weak)) _Atomic int64_t *ergo_task_alarm_end(void);

void ergo_task_drain_wake(void) {
    ErgoFiber *d = atomic_exchange(&drainer, NULL);
    if (d != NULL) {
        ergo_wake(d);
    }
}

/* At the program's end only (nb2/emit's drainTasks, after Main's code):
   first the tasks end, then the alarms, which name tasks that all ended,
   give back what they hold, as Go's process leaves its timers behind. */
void ergo_task_drain(void) {
    ErgoFiber *self = ergo_fiber_self();
    if (self == NULL) {
        return;
    }
    _Atomic int64_t *left = &live_tasks;
    for (;;) {
        while (atomic_load(left) > 0) {
            atomic_store(&drainer, self);
            if (atomic_load(left) == 0) {
                if (atomic_exchange(&drainer, NULL) == NULL) {
                    /* The last end took the name: its wake comes. */
                    ergo_park();
                }
                continue;
            }
            ergo_park();
        }
        if (left != &live_tasks || ergo_task_alarm_end == NULL) {
            return;
        }
        left = ergo_task_alarm_end();
    }
}

/* The start tree (runtime/rt/task.go: init, interrupt, finish): each
   task, Set member and Transform call has a node in its run record, the
   second word after its exit stack, linked under the node of the task
   that started it, so a stop of a task reaches every task below it that
   is not shielded (task_stop_tree_locked). Fibers start and end on every
   worker at once: task_joins_mu guards every link, the walk, and a run
   record's word in its fiber (arg), and a node is unlinked under it
   before its record is freed, so the walk never reads a freed node
   (testdata/tla/TaskStopTree.tla). It is the innermost lock but a
   worker's inbox lock (ergo_fiber_stop); scope.c's tree is another
   runtime's (its ErgoTask in the fiber's ext area, not linked into a
   program nb2 builds), so no order with its locks arises.

   The starter links the node before the fiber can run, with no fiber:
   the child writes its own at its first step. A stop of the starter in
   between owes the child its stop, which that first step takes, so an
   unshielded child takes no step of its body after its starter's stop
   was taken; a child started while its starter's stop is pending is
   owed it at the link (born stopped, rt init). A child started while its
   starter is masked (an exit action, a Ref's Update: I2) is shielded:
   no walk from above reaches it or its subtree. A task that ends hands
   its children to its own starter (rt finish), which stops each
   unshielded one when its own stop was taken.

   ergo_task_fiber_under is the one other reader of the tree:
   ergo_timeline.c's ergo_timeline_asleep asks whether a task cell's
   fiber is a parked waiter's or an ancestor of its node. It reads under
   task_joins_mu only, changes no node, and wakes, stops or frees
   nothing; its caller may hold a timeline's lock (ergo_timeline_asleep
   holds it), and no path takes a timeline's lock while holding
   task_joins_mu, so that order has no cycle. */
typedef struct TaskNode {
    ErgoFiber *fiber;
    struct TaskNode *up;
    struct TaskNode *kids;
    struct TaskNode *next;
    struct TaskNode *prev;
    uint64_t walk;
    uint32_t shield;
    uint32_t owed;
} TaskNode;

static ErgoLock task_joins_mu = ERGO_LOCK_INIT;
/* The walk in progress's number: a node it has met is not walked twice
   (a joined task is also a child). Under task_joins_mu. */
static uint64_t task_walks;

static TaskNode *task_node_of(ErgoFiber *f);

static void task_node_push(TaskNode *up, TaskNode *n) {
    n->up = up;
    n->prev = NULL;
    n->next = NULL;
    if (up != NULL) {
        n->next = up->kids;
        if (up->kids != NULL) {
            up->kids->prev = n;
        }
        up->kids = n;
    }
}

/* Links n under the running fiber's node, before n's fiber is spawned. */
static void task_node_link(TaskNode *n) {
    ErgoFiber *self = ergo_fiber_self();
    n->fiber = NULL;
    n->kids = NULL;
    n->walk = 0u;
    n->shield = self != NULL && atomic_load(&self->mask) != 0u ? 1u : 0u;
    n->owed = 0u;
    ergo_lock(&task_joins_mu);
    if (n->shield == 0u && self != NULL && atomic_load(&self->stop) != 0u) {
        n->owed = 1u;
    }
    task_node_push(task_node_of(self), n);
    ergo_unlock(&task_joins_mu);
}

/* The child's first step: its node names its fiber, and a stop owed to
   it is taken (it has no child yet, so the stop is its own only). */
static void task_node_start(TaskNode *n) {
    ErgoFiber *self = ergo_fiber_self();
    ergo_lock(&task_joins_mu);
    n->fiber = self;
    if (n->owed != 0u) {
        /* ergo_fiber_stop's record, without its wake: the fiber runs, in
           no wait, unmasked. Only the end of its Set or Transform owes a
           shielded node its stop. */
        atomic_store(&self->stop, 1u);
    }
    ergo_unlock(&task_joins_mu);
}

static void task_stop_tree_locked(ErgoFiber *f);
static void task_stop_kids_locked(TaskNode *n);

/* The walk reaches n: its fiber is stopped and its subtree walked; a
   child not started yet is owed the stop; one that ended without its
   end (over its steps, not joined yet) is passed through. */
static void task_stop_node_locked(TaskNode *n) {
    if (n->walk == task_walks) {
        return;
    }
    if (n->fiber == NULL) {
        n->owed = 1u;
        return;
    }
    if (atomic_load(&n->fiber->state) != ERGO_FIBER_ENDED) {
        task_stop_tree_locked(n->fiber);
        return;
    }
    n->walk = task_walks;
    task_stop_kids_locked(n);
}

static void task_stop_kids_locked(TaskNode *n) {
    for (TaskNode *k = n->kids; k != NULL; k = k->next) {
        if (k->shield == 0u) {
            task_stop_node_locked(k);
        }
    }
}

/* f's task ended: its node leaves the tree, its children go to its
   starter (each stopped, unless shielded, when the starter's stop was
   taken), and f's run record is no longer read through f. */
static void task_node_end(TaskNode *n, ErgoFiber *f) {
    ergo_lock(&task_joins_mu);
    TaskNode *up = n->up;
    if (up != NULL) {
        if (n->prev != NULL) {
            n->prev->next = n->next;
        } else {
            up->kids = n->next;
        }
        if (n->next != NULL) {
            n->next->prev = n->prev;
        }
    }
    int up_stopped = up != NULL && up->fiber != NULL && atomic_load(&up->fiber->stop) != 0u;
    task_walks += 1u;
    while (n->kids != NULL) {
        TaskNode *k = n->kids;
        n->kids = k->next;
        task_node_push(up, k);
        if (up_stopped && k->shield == 0u) {
            task_stop_node_locked(k);
        }
    }
    f->arg = NULL;
    ergo_unlock(&task_joins_mu);
}

/* ergo_tokens.c's, linked when the program arms a StopAfter alarm. */
__attribute__((weak)) void ergo_task_alarm_settle_ended(void);

typedef struct TaskRun {
    ErgoExits exits;
    TaskNode node;
    void *cell;
    void *body;
    uint64_t tags;
    int64_t poff;
} TaskRun;

void ergo_task_fiber_main(void *arg) {
    TaskRun *r = (TaskRun *)arg;
    task_node_start(&r->node);
    ergo_task_run(r->cell, r->body, r->tags, r->poff);
    /* A task's end sees the host's time pass: StopAfter alarms on the
       host's timers due by now fire (ergo_task_alarm_settle). */
    if (ergo_task_alarm_settle_ended != NULL) {
        ergo_task_alarm_settle_ended();
    }
    ergo_exit_unwind();
    ergo_closure_drop(r->body);
    ergo_handle_drop(r->cell);
    task_node_end(&r->node, ergo_fiber_self());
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
    /* The body and what it captures cross to another worker. */
    (void)ergo_closure_share(body);
    TaskRun *r = (TaskRun *)ergo_alloc(sizeof(TaskRun));
    r->exits = (ErgoExits){ .stack = NULL, .len = 0u, .cap = 0u, .in_action = 0, .ctx_head = NULL, .boundary = NULL, .unwinding = 0 };
    r->cell = ergo_rc_dup(k);
    r->body = ergo_rc_dup(body);
    r->tags = tags;
    r->poff = poff;
    uint64_t limit = task_fiber_parent_limit();
    task_node_link(&r->node);
    /* Counted first: the task may end before the spawn returns. */
    atomic_fetch_add(&live_tasks, 1);
    ErgoFiber *f = ergo_spawn_limited(ergo_task_fiber_main, r, limit);
    if (f == NULL) {
        static const uint8_t text[] = "fatal error: nb2: cannot map a task's stack\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
    *ergo_task_fiber_word(k) = f;
    return k;
}

/* Main's status once its body returned: the run then ends, as Go's does
   when main returns, even if a task still waits. Main's worker writes them,
   the status first; the worker that sees every fiber asleep reads them. */
static _Atomic int main_ended;
static _Atomic int64_t main_status;

/* Every fiber waits and nothing can wake one. When Main has returned, the
   run ends with its status, the tasks still waiting (Go ends with main).
   Else it is the Go route's end: its runtime's report and exit status 2
   after the held output, as ergo_queue.c's wait off a fiber. No exit
   action runs: Go's fatal error runs no deferred call. */
_Noreturn static void all_asleep(void) {
    static const uint8_t text[] = "fatal error: all goroutines are asleep - deadlock!\n";
    ergo_stdout_flush();
    if (atomic_load(&main_ended)) {
        ergo_sys_exit((int32_t)atomic_load(&main_status));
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

/* The workers a program's tasks run on: one, or as many as ERGO_WORKERS
   names (1 to 4096; any other value is one worker). One is the default
   until a value stored into a shared slice or map is shared with it: its
   count is plain, right only while one worker touches it. */
static uint32_t task_workers(void) {
    int64_t n = 0;
    const char *env = ergo_os_env("ERGO_WORKERS");
    for (; env != NULL && *env >= '0' && *env <= '9' && n <= 4096; env++) {
        n = n * 10 + (*env - '0');
    }
    return env != NULL && *env == '\0' && n >= 1 && n <= 4096 ? (uint32_t)n : 1u;
}

/* Runs root as the root fiber of a scheduler of task_workers workers (its
   region low and size, or a pooled slot for NULL) until every fiber has
   ended. */
static void task_sched_run(void (*root)(void *), void *arg, uint8_t *low, size_t size) {
    ErgoSchedConfig cfg = { 0 };
    cfg.workers = task_workers();
    cfg.root_stack = low;
    cfg.root_stack_size = size;
    cfg.stack_margin = (size_t)ERGO_STACK_MARGIN;
    cfg.stack_reserve = task_stack_reserve();
    cfg.stack_commit = task_stack_commit(cfg.stack_reserve);
    cfg.all_asleep = all_asleep;
    if (ergo_sched_run(&cfg, root, arg, NULL) != 0) {
        static const uint8_t text[] = "fatal error: nb2: cannot start the scheduler\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
}

/* In sched.c: Main returned, so no signal watch keeps the run. */
void ergo_sched_unheld(void);

static void main_fiber(void *arg) {
    MainRun *m = (MainRun *)arg;
    m->status = m->body(m->argc);
    atomic_store(&main_status, m->status);
    atomic_store(&main_ended, 1);
    ergo_sched_unheld();
}

/* The workers task_workers names, the real reactor and clock; the root fiber keeps Main's region and its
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
    task_sched_run(main_fiber, &m, low, low != NULL ? (size_t)(top - low) : 0u);
    return m.status;
}

/* A Set's member on its own fiber: the body runs with its own exit stack
   and the context chain head its starter had at Go, its end is recorded
   as ergo_set_go's (ergo_set_member_end), and the last member to end wakes
   every fiber parked in ergo_set_join. The fiber is detached: the Set's
   running count, not a join, says when its members have ended. */
typedef struct SetRun {
    ErgoExits exits;
    TaskNode node;
    void *set;
    void *body;
    uint64_t tags;
    int64_t id;
    /* The next running member of its Set (the Set's members word heads the
       list, under the Set's lock). */
    struct SetRun *next;
} SetRun;

/* In ergo_task.c: the Set assigns each Go a member id and runs the member's
   policy loop (restart after a decided defect, ending the Set otherwise). */
int64_t ergo_set_take_id(void *h);
/* The lock of the Set's words: running, waiters, members, closed, the next
   id. Members start and end on every worker at once; it is never held
   across ergo_park. A stop of the members takes task_joins_mu under it. */
ErgoLock *ergo_set_lock(void *h);
void ergo_set_waited(void *h, int parked);
int64_t ergo_set_member_run(void *h, void *body, uint64_t tags, int64_t id);

/* Takes r off its Set's list of running members. */
static void set_unlist(SetRun *r) {
    ergo_lock(ergo_set_lock(r->set));
    SetRun **at = (SetRun **)ergo_set_members_word(r->set);
    while (*at != NULL && *at != r) {
        at = &(*at)->next;
    }
    if (*at == r) {
        *at = r->next;
    }
    r->next = NULL;
    ergo_unlock(ergo_set_lock(r->set));
}

/* Stops every member of the Set still running (runtime/v1/set.go's end:
   the member whose end closed the Set interrupts the others). */
static void set_stop_members(void *h) {
    ergo_lock(ergo_set_lock(h));
    ergo_lock(&task_joins_mu);
    task_walks += 1u;
    for (SetRun *o = (SetRun *)*ergo_set_members_word(h); o != NULL; o = o->next) {
        /* The member's fiber, or the stop it is owed when it has not begun
           (task_node_start), and the tasks it started (rt Interrupt). */
        task_stop_node_locked(&o->node);
    }
    ergo_unlock(&task_joins_mu);
    ergo_unlock(ergo_set_lock(h));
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
    task_node_start(&r->node);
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
    /* Before the count: a Wait that returned holds the last reference to
       what the members captured. */
    ergo_closure_drop(r->body);
    ergo_lock(ergo_set_lock(r->set));
    int64_t *running = ergo_set_running_word(r->set);
    *running -= 1;
    if (*running == 0) {
        void **w = ergo_set_waiters_word(r->set);
        SetWaiter *n = (SetWaiter *)*w;
        *w = NULL;
        while (n != NULL) {
            SetWaiter *next = n->next;
            n->listed = 0;
            /* Under the lock: n is on the stack of a fiber that reads the
               count under it before it goes on. */
            ergo_wake(n->fiber);
            n = next;
        }
    }
    ergo_unlock(ergo_set_lock(r->set));
    ergo_handle_drop(r->set);
    task_node_end(&r->node, ergo_fiber_self());
    ergo_free(r);
    task_fiber_ended();
}

int64_t ergo_set_spawn(void *h, void *body, uint64_t tags) {
    if (ergo_fiber_self() == NULL) {
        return ergo_set_go(h, body, tags);
    }
    /* Linked and counted before the spawn, in one step with the read of
       closed: the member may run, and end, before the spawn returns, and
       the member that closes the Set stops each one counted. */
    ergo_lock(ergo_set_lock(h));
    if (ergo_set_closed(h)) {
        ergo_unlock(ergo_set_lock(h));
        return 1;
    }
    /* The body and what it captures cross to another worker. */
    (void)ergo_closure_share(body);
    SetRun *r = (SetRun *)ergo_alloc(sizeof(SetRun));
    r->exits = (ErgoExits){ .stack = NULL, .len = 0u, .cap = 0u, .in_action = 0, .ctx_head = ergo_rc_dup(ergo_task_ctx_get()), .boundary = NULL, .unwinding = 0 };
    r->set = ergo_rc_dup(h);
    r->body = ergo_rc_dup(body);
    r->tags = tags;
    r->id = ergo_set_take_id(h);
    *ergo_set_running_word(h) += 1;
    r->next = (SetRun *)*ergo_set_members_word(h);
    *ergo_set_members_word(h) = r;
    task_node_link(&r->node);
    ergo_unlock(ergo_set_lock(h));
    atomic_fetch_add(&live_tasks, 1);
    ErgoFiber *f = ergo_spawn(ergo_set_fiber_main, r);
    if (f == NULL) {
        static const uint8_t text[] = "fatal error: nb2: cannot map a task's stack\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
    ergo_detach(f);
    return 0;
}

/* Joins the Set for its Wait and for its Stop, so a stop of the waiter
   ends it only after its members did, and a Wait's stop is raised where
   the Wait reads its result (ergo_set_wait). */
void ergo_set_join(void *h) {
    int64_t *running = ergo_set_running_word(h);
    SetWaiter me = { ergo_fiber_self(), NULL, 0 };
    ergo_lock(ergo_set_lock(h));
    int waited = *running > 0;
    while (*running > 0) {
        if (me.listed == 0) {
            void **w = ergo_set_waiters_word(h);
            me.next = (SetWaiter *)*w;
            me.listed = 1;
            *w = &me;
        }
        ergo_unlock(ergo_set_lock(h));
        ergo_park();
        ergo_lock(ergo_set_lock(h));
    }
    ergo_set_waited(h, waited);
    ergo_unlock(ergo_set_lock(h));
}

/* A join in flight: the fiber that waits and the task fiber it waits
   for, on the waiter's stack, listed while it waits, so a stop of the
   waiter reaches the task it waits for (task_stop_tree). Fibers on every
   worker join and stop at once: task_joins_mu guards the list, and a
   joined fiber stays listed until its join has seen its end and before
   its slot goes back to the pool (ergo_join_wait, then
   ergo_join_release), so a stop under the lock never reads a fiber
   another spawn reuses. task is the joined task's cell, whose fiber word
   the join cleared: an alarm finds the fiber here. */
typedef struct TaskJoin {
    ErgoFiber *waiter;
    ErgoFiber *joined;
    void *task;
    struct TaskJoin *next;
} TaskJoin;

static TaskJoin *task_joins;

/* Stops f and, when f waits in a join, the task it waits for, and so on
   down: runtime/rt's interrupted Wait stops and drains the task it waits
   for (docs/spec/runtime.md, tasks 9), so the stopped waiter's join ends
   once that task has, and the waiter sees its stop at its next
   interruption point. */
static void task_stop_tree_locked(ErgoFiber *f) {
    TaskNode *n = task_node_of(f);
    if (n != NULL) {
        if (n->walk == task_walks) {
            return;
        }
        n->walk = task_walks;
    }
    ergo_fiber_stop(f);
    /* A join f waits in masked (an exit action's, I2) is uninterruptible:
       the stop does not reach the task it joins (rt's masked Wait), which
       may be a shielded child of f. */
    int masked = atomic_load(&f->mask) != 0u;
    for (TaskJoin *j = task_joins; j != NULL && !masked; j = j->next) {
        if (j->waiter == f && atomic_load(&j->joined->state) != ERGO_FIBER_ENDED) {
            task_stop_tree_locked(j->joined);
        }
    }
    /* And every task f started that is not shielded (rt interrupt). */
    if (n != NULL) {
        task_stop_kids_locked(n);
    }
}

static void task_stop_tree(ErgoFiber *f) {
    ergo_lock(&task_joins_mu);
    task_walks += 1u;
    task_stop_tree_locked(f);
    ergo_unlock(&task_joins_mu);
}

/* ergo_tokens.c's alarm fire on task cell h, from any worker: under
   task_joins_mu, the fiber the cell's word names, or the one a listed join
   of the cell waits for (the join took the word: After, ExitOf and Wait
   wait past the deadline), is stopped unless there is none (the task ran
   inline or its join is over), it ended, or it is the caller's own (the
   task whose end runs the settle has ended: Done). task_joins_mu and not
   ergo_tokens.c's task_alarms_mu: the join writes the word under this one
   already, a stop under it is task_stop_tree's form, and task_alarms_mu
   is innermost (no stop runs while it is held). Lock order: the caller holds neither task_alarms_mu
   nor a timeline's lock (a settle fires after releasing both), and
   ergo_fiber_stop under task_joins_mu takes only a worker's inbox lock. */
void ergo_task_stop_unless_ended(void *h) {
    ergo_lock(&task_joins_mu);
    ErgoFiber *f = (ErgoFiber *)*ergo_task_fiber_word(h);
    for (TaskJoin *j = task_joins; j != NULL && f == NULL; j = j->next) {
        if (j->task == h) {
            f = j->joined;
        }
    }
    if (f != NULL && atomic_load(&f->state) != ERGO_FIBER_ENDED && f != ergo_fiber_self()) {
        task_walks += 1u;
        task_stop_tree_locked(f);
    }
    ergo_unlock(&task_joins_mu);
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
    TaskRun *r = NULL;
    TaskJoin me = { ergo_fiber_self(), f, h, NULL };
    /* Listed before the word is cleared, so an alarm that fires between
       the two still finds the fiber (testdata/tla/TaskAlarms.tla). */
    ergo_lock(&task_joins_mu);
    me.next = task_joins;
    task_joins = &me;
    ergo_unlock(&task_joins_mu);
    /* Cleared under the lock: an alarm on another worker reads the word
       and stops its fiber under it (ergo_task_stop_unless_ended), so it
       never stops f after ergo_join_release below freed it for another
       spawn. The owner's own read above needs no lock: only this join
       writes the word once the spawn returned. */
    ergo_lock(&task_joins_mu);
    *w = NULL;
    /* The run record, read under the lock its end clears the word under
       (task_node_end): NULL once the task ended its run, the record when
       it is over its steps and its end is this join's. */
    r = (TaskRun *)f->arg;
    ergo_unlock(&task_joins_mu);
    if (ergo_fiber_stopping()) {
        task_stop_tree(f);
    }
    ErgoFiberResult res = ergo_join_wait(f);
    if (res.status == ERGO_FIBER_OVER_STEPS && r != NULL) {
        /* Its fiber ended without its end: its node leaves the tree here,
           before the slot goes back to the pool. */
        task_node_end(&r->node, f);
    }
    ergo_lock(&task_joins_mu);
    for (TaskJoin **at = &task_joins; *at != NULL; at = &(*at)->next) {
        if (*at == &me) {
            *at = me.next;
            break;
        }
    }
    ergo_unlock(&task_joins_mu);
    ergo_join_release(f);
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

/* Task.Stop and Close (runtime/rt's Handle.StopBy: Interrupt, then an
   uninterruptible join): a task still on its fiber is stopped (it sees
   the stop at its next interruption point; one parked in a wait is woken
   with it, its exit actions run), then joined, so Stop returns after its
   end. A task that ended, ran inline or was joined is only joined (once:
   a second Stop returns at once). A task that stops itself is stopped
   and not joined: Go's join of itself never returns; here the stop is
   seen at its next interruption point. */
void ergo_task_stop_join(void *h) {
    ErgoFiber *f = (ErgoFiber *)*ergo_task_fiber_word(h);
    if (f != NULL && atomic_load(&f->state) != ERGO_FIBER_ENDED) {
        task_stop_tree(f);
        if (f == ergo_fiber_self()) {
            return;
        }
    }
    ergo_task_join(h);
}

/* A Set's Stop and Close, after ergo_set_stop closed its admission: every
   member still on its fiber is stopped (runtime/v1's Set.Stop); the
   caller then joins the Set. */
void ergo_set_stop_members(void *h) { set_stop_members(h); }

/* ---- tasks.Transform at its limit (runtime/v1's TasksTransform over
   rt.MapSpan): f of each element, each call on a fiber of its own, at
   most limit at once, a new one started as one ends, in the order of xs;
   the first failure or defect stops the calls still running, no call
   starts after it, and once every call has ended the result is the
   values in the order of xs, that failure, or the defect (every later
   defect joined to it, a defect winning over a failure, as Go's cause
   does). A value a call returned is dropped when Transform fails, and so
   is a failure after the first (E's descriptor e). Outside a scheduler
   the calls run on one started for the Transform; a limit of 1, or one
   element, has the one schedule ergo_task.c's inline loop gives. */

void ergo_tasks_transform_limit(int64_t limit);
int64_t ergo_transform_call(void *f, const ErgoTypeDesc *a, const uint8_t *x, uint8_t *buf, void **defect, int64_t *stopped);
void ergo_transform_fail_as(uint8_t *dst, const uint8_t *raw, int64_t tag, uint64_t tags, int64_t poff, uint64_t size);
uint8_t *ergo_task_zeroed(uint64_t n);

typedef struct TransformCall TransformCall;

typedef struct TransformRun {
    /* Guards running and every word after it: the calls end on every
       worker at once. Never held across a park or a call of the program's
       code. A stop of the calls takes task_joins_mu under it. Each call
       writes its own element of vals and have. */
    ErgoLock mu;
    const ErgoTypeDesc *a;
    const ErgoTypeDesc *b;
    const ErgoTypeDesc *e;
    const uint8_t *xs;
    int64_t n;
    int64_t limit;
    void *f;
    uint64_t need;
    uint64_t fail_size;
    uint64_t tags;
    int64_t poff;
    /* The values by element, and whether call i returned its value. */
    uint8_t *vals;
    uint8_t *have;
    int64_t running;
    /* The first failure's tag (0: none) and that failure as E. */
    int64_t tag;
    uint8_t *fail;
    /* The defect that ended the Transform, later ones joined to it. */
    void *defect;
    /* The calls still running, and the starter while it is parked. */
    TransformCall *calls;
    ErgoFiber *waiter;
    int stopped_calls;
} TransformRun;

/* One call on its fiber; its first word is its exit stack (ergo_task.c's
   exits_now). */
struct TransformCall {
    ErgoExits exits;
    TaskNode node;
    TransformRun *run;
    int64_t i;
    TransformCall *next;
};

/* The start-tree node in f's run record, by the record's kind; NULL for
   a fiber that is no task's (Main, a scheduler's root) or whose record
   is gone (task_node_end). Under task_joins_mu, or on f itself. */
static TaskNode *task_node_of(ErgoFiber *f) {
    if (f == NULL || f->arg == NULL) {
        return NULL;
    }
    if (f->fn == ergo_task_fiber_main) {
        return &((TaskRun *)f->arg)->node;
    }
    if (f->fn == ergo_set_fiber_main) {
        return &((SetRun *)f->arg)->node;
    }
    if (f->fn == ergo_transform_fiber_main) {
        return &((TransformCall *)f->arg)->node;
    }
    return NULL;
}

/* Whether task (a Task cell) is f's task or an ancestor's in the start
   tree: 1 when f's node or one of its up nodes names the fiber the task
   cell's word holds, else 0. Read-only under task_joins_mu; it takes no
   other lock, changes no node and wakes, stops or frees nothing. Its
   caller may hold a timeline's lock (ergo_timeline_asleep does); no path
   takes a timeline's lock while holding task_joins_mu. */
int ergo_task_fiber_under(void *task, ErgoFiber *f) {
    if (task == NULL || f == NULL) {
        return 0;
    }
    ergo_lock(&task_joins_mu);
    ErgoFiber *tf = (ErgoFiber *)*ergo_task_fiber_word(task);
    int under = 0;
    if (tf != NULL) {
        for (TaskNode *n = task_node_of(f); n != NULL; n = n->up) {
            if (n->fiber == tf) {
                under = 1;
                break;
            }
        }
    }
    ergo_unlock(&task_joins_mu);
    return under;
}

static void transform_unlist(TransformRun *r, TransformCall *c) {
    TransformCall **at = &r->calls;
    while (*at != NULL && *at != c) {
        at = &(*at)->next;
    }
    if (*at == c) {
        *at = c->next;
    }
    c->next = NULL;
}

/* Stops every call still running (MapSpan's Interrupt of each child), one
   that has not begun included (it is owed the stop, task_node_start). The
   run's lock is held. */
static void transform_stop_calls(TransformRun *r) {
    r->stopped_calls = 1;
    ergo_lock(&task_joins_mu);
    task_walks += 1u;
    for (TransformCall *c = r->calls; c != NULL; c = c->next) {
        /* A stop of a call reaches the tasks it started (rt Interrupt). */
        task_stop_node_locked(&c->node);
    }
    ergo_unlock(&task_joins_mu);
}

/* Under the run's lock, or once no call runs. */
static int transform_ended(const TransformRun *r) { return r->tag != 0 || r->defect != NULL; }

void ergo_transform_fiber_main(void *arg) {
    TransformCall *c = (TransformCall *)arg;
    TransformRun *r = c->run;
    task_node_start(&c->node);
    uint8_t *buf = ergo_task_zeroed(r->need);
    void *d = NULL;
    int64_t stopped = 0;
    int64_t tag = ergo_transform_call(r->f, r->a, r->xs + (uint64_t)c->i * r->a->size, buf, &d, &stopped);
    uint8_t *e = NULL;
    if (d == NULL && stopped == 0 && tag != 0) {
        e = ergo_task_zeroed(r->fail_size);
        ergo_transform_fail_as(e, buf, tag, r->tags, r->poff, r->fail_size);
    }
    ergo_lock(&r->mu);
    transform_unlist(r, c);
    if (d != NULL) {
        int first = !transform_ended(r);
        ergo_defect_cell_record((ErgoDefectCell **)&r->defect, (ErgoDefectCell *)d);
        if (first) {
            transform_stop_calls(r);
        }
    } else if (e != NULL) {
        if (!transform_ended(r)) {
            r->tag = tag;
            r->fail = e;
            e = NULL;
            transform_stop_calls(r);
        }
    } else if (stopped == 0) {
        uint8_t *v = r->vals + (uint64_t)c->i * r->b->size;
        for (uint64_t k = 0; k < r->b->size; k++) {
            v[k] = buf[k];
        }
        r->have[c->i] = 1u;
    }
    ergo_unlock(&r->mu);
    if (e != NULL) {
        /* A failure after the first. */
        ergo_desc_drop(r->e, e);
        ergo_free(e);
    }
    ergo_free(buf);
    if (c->exits.ctx_head != NULL) {
        ergo_handle_drop(c->exits.ctx_head);
        c->exits.ctx_head = NULL;
    }
    ergo_exit_unwind();
    ergo_lock(&r->mu);
    r->running -= 1;
    if (r->waiter != NULL) {
        ErgoFiber *w = r->waiter;
        r->waiter = NULL;
        ergo_wake(w);
    }
    /* r is on the starter's stack: nothing reads it after this. */
    ergo_unlock(&r->mu);
    task_node_end(&c->node, ergo_fiber_self());
    ergo_free(c);
    task_fiber_ended();
}

/* Parks the starter until at most below calls run; a stop of the starter
   stops the calls (MapSpan's deferred drain). */
static void transform_wait(TransformRun *r, int64_t below) {
    ergo_lock(&r->mu);
    while (r->running > below) {
        if (ergo_fiber_stopping() && r->stopped_calls == 0) {
            transform_stop_calls(r);
        }
        r->waiter = ergo_fiber_self();
        ergo_unlock(&r->mu);
        ergo_park();
        ergo_lock(&r->mu);
        r->waiter = NULL;
    }
    ergo_unlock(&r->mu);
}

/* The calls of r on fibers, the running fiber the starter. */
static void transform_on_fiber(TransformRun *r) {
    void *ctx = ergo_task_ctx_get();
    for (int64_t i = 0; i < r->n; i++) {
        transform_wait(r, r->limit - 1);
        ergo_lock(&r->mu);
        int ended = transform_ended(r);
        ergo_unlock(&r->mu);
        if (ended || ergo_fiber_stopping()) {
            break;
        }
        TransformCall *c = (TransformCall *)ergo_alloc(sizeof(TransformCall));
        c->exits = (ErgoExits){ .stack = NULL, .len = 0u, .cap = 0u, .in_action = 0, .ctx_head = ergo_rc_dup(ctx), .boundary = NULL, .unwinding = 0 };
        c->run = r;
        c->i = i;
        /* Linked and counted before the spawn: the call may end before
           the spawn returns. One that ended the run since the read above
           stopped the calls it found: this one is owed the same stop. */
        ergo_lock(&r->mu);
        task_node_link(&c->node);
        c->next = r->calls;
        r->calls = c;
        r->running += 1;
        if (transform_ended(r)) {
            transform_stop_calls(r);
        }
        ergo_unlock(&r->mu);
        atomic_fetch_add(&live_tasks, 1);
        ErgoFiber *f = ergo_spawn(ergo_transform_fiber_main, c);
        if (f == NULL) {
            static const uint8_t text[] = "fatal error: nb2: cannot map a task's stack\n";
            ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
        }
        ergo_detach(f);
    }
    /* A stop of the starter stops the calls there. */
    transform_wait(r, 0);
}

static void transform_root(void *arg) { transform_on_fiber((TransformRun *)arg); }

void ergo_tasks_transform_spawn(void *out, const ErgoTypeDesc *a, const ErgoTypeDesc *b, const ErgoSlice *xsp, int64_t limit, void *f, uint64_t s_off, uint64_t e_off, uint64_t fail_size, uint64_t tags, int64_t poff, const ErgoTypeDesc *e) {
    ergo_tasks_transform_limit(limit);
    ErgoSlice xs = *xsp;
    if (limit == 1 || xs.len <= 1) {
        ergo_tasks_transform(out, a, b, xsp, limit, f, s_off, e_off, fail_size, tags, poff);
        return;
    }
    /* f, what it captures and the elements cross to other workers, which
       take references of their own (ergo_transform_call); the walk ends at
       a block already shared. */
    (void)ergo_closure_share(f);
    if (ergo_rc_share(xs.ptr) != 0u && a->nrefs != 0u) {
        uint64_t n = ergo_rc_payload_size(xs.ptr) / a->size;
        for (uint64_t i = 0; i < n; i++) {
            (void)ergo_desc_share(a, (uint8_t *)xs.ptr + i * a->size);
        }
    }
    TransformRun r;
    ergo_lock_init(&r.mu);
    r.a = a;
    r.b = b;
    r.e = e;
    r.xs = (const uint8_t *)xs.ptr;
    r.n = xs.len;
    r.limit = limit;
    r.f = f;
    r.need = b->size > fail_size ? b->size : fail_size;
    r.fail_size = fail_size;
    r.tags = tags;
    r.poff = poff;
    r.vals = ergo_task_zeroed(b->size * (uint64_t)xs.len);
    r.have = ergo_task_zeroed((uint64_t)xs.len);
    r.running = 0;
    r.tag = 0;
    r.fail = NULL;
    r.defect = NULL;
    r.calls = NULL;
    r.waiter = NULL;
    r.stopped_calls = 0;
    int on_fiber = ergo_fiber_self() != NULL;
    if (on_fiber) {
        transform_on_fiber(&r);
    } else {
        task_sched_run(transform_root, &r, NULL, 0u);
    }
    ergo_lock_destroy(&r.mu);
    uint8_t *o = (uint8_t *)out;
    int ok = !transform_ended(&r) && !(on_fiber && ergo_fiber_stopping());
    ErgoSlice acc = { NULL, 0, 0 };
    if (ok) {
        acc = ergo_slice_append(acc, b, r.vals, xs.len);
    } else {
        for (int64_t i = 0; i < xs.len; i++) {
            if (r.have[i] != 0u) {
                ergo_desc_drop(b, r.vals + (uint64_t)i * b->size);
            }
        }
    }
    ergo_free(r.vals);
    ergo_free(r.have);
    for (uint64_t k = 0; k < fail_size; k++) {
        o[e_off + k] = 0u;
    }
    for (uint64_t k = 0; k < (uint64_t)sizeof(ErgoSlice); k++) {
        o[s_off + k] = 0u;
    }
    *(int64_t *)o = 0;
    if (r.defect != NULL) {
        if (r.fail != NULL) {
            ergo_desc_drop(e, r.fail);
            ergo_free(r.fail);
        }
        ergo_raise_recorded_defect(r.defect);
    }
    if (r.fail != NULL) {
        for (uint64_t k = 0; k < fail_size; k++) {
            o[e_off + k] = r.fail[k];
        }
        ergo_free(r.fail);
        *(int64_t *)o = r.tag;
        return;
    }
    if (!ok) {
        /* A stop of the starter: MapSpan's Interrupted, at its next point. */
        ergo_unwind_stop();
        return;
    }
    *(ErgoSlice *)(o + s_off) = acc;
}
