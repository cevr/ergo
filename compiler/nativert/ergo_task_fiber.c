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
}

void *ergo_task_spawn(void *body, const ErgoTypeDesc *t, const ErgoTypeDesc *e, uint64_t tags, int64_t poff) {
    void *k = ergo_task_cell(t, e);
    if (ergo_fiber_self() == NULL) {
        ergo_task_run(k, body, tags, poff);
        return k;
    }
    TaskRun *r = (TaskRun *)ergo_alloc(sizeof(TaskRun));
    r->exits = (ErgoExits){ NULL, 0u, 0u, 0, NULL };
    r->cell = ergo_rc_dup(k);
    r->body = ergo_rc_dup(body);
    r->tags = tags;
    r->poff = poff;
    ErgoFiber *f = ergo_spawn(ergo_task_fiber_main, r);
    if (f == NULL) {
        static const uint8_t text[] = "fatal error: nb2: cannot map a task's stack\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
    *ergo_task_fiber_word(k) = f;
    return k;
}

typedef struct MainRun {
    int64_t (*body)(int64_t);
    int64_t argc;
    int64_t status;
} MainRun;

static void main_fiber(void *arg) {
    MainRun *m = (MainRun *)arg;
    m->status = m->body(m->argc);
}

/* One worker (values that cross tasks are not yet counted atomically),
   the real reactor and clock; the root fiber keeps Main's region and its
   limit (ergo_stack_start), a task's limit sits Main's margin above its
   slot's low end. Without a region (a small RLIMIT_AS) the root takes a
   pooled slot like a task, and its overflow is reported as a task's. */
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
    if (ergo_sched_run(&cfg, main_fiber, &m, NULL) != 0) {
        static const uint8_t text[] = "fatal error: nb2: cannot start the scheduler\n";
        ergo_exit_defect(text, (int64_t)(sizeof(text) - 1u));
    }
    return m.status;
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
    ErgoFiberResult res = ergo_join(f);
    if (res.status == ERGO_FIBER_STACK_OVERFLOW) {
        ergo_stack_overflow();
    }
}
