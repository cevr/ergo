/* Frame scopes and tasks for lowered native code (NB-5A r3): the target
   of ergo.Scope, task.Go, Wait, Stop, scope.OnExit, tasks.Transform and
   tasks.Race. The rules are the Go route's (runtime/v1 task.go, runtime/rt
   handle.go and tasks.go; docs/spec/runtime.md Tasks, Exit causes, Exit
   actions, I1, I2), proved as a protocol in models/scopes. The calls and
   records a lowered program uses are compiler/nativeabi/scope.ergo.

   How exits cross lowered code. A lowered function returns a status word:
   ERGO_OK, ERGO_FAILED (its typed failure in the failure word it was
   given) or ERGO_RAISED (a cause, in the running task's raised cause: a
   defect, an interruption, or more than one reason). A caller that gets
   ERGO_RAISED returns ERGO_RAISED at once, unless it is the end of a
   frame scope, which takes the cause, runs the scope's releases and joins
   their causes to it (ergo_scope_end). This is the Go route's panic path
   (Exit causes 7) as a return path. */
#ifndef ERGO_SCOPE_H
#define ERGO_SCOPE_H

#include <stddef.h>

#include "fiber.h"
#include "sched.h"

enum { ERGO_OK = 0u, ERGO_FAILED = 1u, ERGO_RAISED = 2u };

/* One defect: its reason and the task it happened in. */
typedef struct ErgoDefect {
    struct ErgoDefect *next;
    const char *reason;
    uint64_t task;
} ErgoDefect;

/* A cause (Exit causes 1): typed failures (the first one's word), defects
   and an interruption. A lone typed failure is the only cause a catch
   sees. */
typedef struct ErgoCause {
    uint32_t failures;
    uint32_t interrupted;
    uint64_t failure;
    ErgoDefect *first;
    ErgoDefect *last;
} ErgoCause;

typedef struct ErgoTask ErgoTask;
typedef struct ErgoEntry ErgoEntry;

/* An entry of a scope's list: a task it owns or an exit action. */
struct ErgoEntry {
    ErgoEntry *prev;
    ErgoEntry *next;
    uint32_t kind;
    uint32_t _pad;
    uint32_t (*action)(void *env);
    void *env;
};

/* The frame scope of one lowered function (runtime/v1 Scope), in the
   function's own frame: ergo_scope_open makes it, ergo_scope_end ends it
   on every path. */
typedef struct ErgoScope {
    ErgoTask *task;
    ErgoEntry *last;
    struct ErgoScope *action;
    ErgoCause exits;
    uint32_t n;
    uint8_t ended;
    uint8_t plain;
    uint8_t in_action;
    uint8_t _pad;
} ErgoScope;

/* The layouts compiler/nativeabi/scope.ergo states (ScopeLayoutHolds). */
_Static_assert(sizeof(ErgoCause) == 32 && offsetof(ErgoCause, failure) == 8 && offsetof(ErgoCause, first) == 16, "ErgoCause layout");
_Static_assert(sizeof(ErgoDefect) == 24 && sizeof(ErgoEntry) == 40, "ErgoDefect, ErgoEntry layout");
_Static_assert(sizeof(ErgoScope) == 64 && _Alignof(ErgoScope) == 8 && offsetof(ErgoScope, exits) == 24 && offsetof(ErgoScope, ended) == 60, "ErgoScope layout");
_Static_assert(ERGO_FIBER_EXT_WORDS * 8 == 384, "the task record's area (FiberExtBytes)");

/* A task's body: it runs on the child's fiber; its result word in *value,
   its typed failure in *failure. */
typedef uint32_t (*ErgoTaskFn)(void *env, uint64_t *value, uint64_t *failure);
/* The i-th call of tasks.Transform and tasks.Race. */
typedef uint32_t (*ErgoIndexFn)(void *env, uint32_t i, uint64_t *value, uint64_t *failure);

/* The running task (the root's record is made at its first use). */
ErgoTask *ergo_task_self(void);
uint64_t ergo_task_id(const ErgoTask *t);

/* Interruption point (I1): ERGO_RAISED with the interruption when the
   running task is stopped and not masked, else ERGO_OK. */
uint32_t ergo_check(void);
/* A defect (Unreachable, die, a fault the lowering checks): records it in
   the running task's raised cause; returns ERGO_RAISED. */
uint32_t ergo_defect(const char *reason);
/* The running task's raised cause, taken (the boundary that keeps it). */
ErgoCause ergo_raised_take(void);
void ergo_cause_free(ErgoCause *c);
uint32_t ergo_cause_defects(const ErgoCause *c);

/* ---- Frame scopes ---- */

/* plain: a scope opened only for owned values (NewOwnerScope): its end is
   no interruption point. */
void ergo_scope_open(ErgoScope *s, bool plain);
/* task.Go: starts fn(env) as a child of the running task and registers it
   on s (inside an exit action, on the action's frame). Returns NULL with
   ERGO_RAISED pending when s has ended (law R9). */
ErgoTask *ergo_sched_go(ErgoScope *s, const char *span, ErgoTaskFn fn, void *env);
/* scope.OnExit: registers action on s's function; it runs masked at s's
   end, last registered first, as a frame of its own. ERGO_RAISED with a
   defect when the function has returned. */
uint32_t ergo_scope_on_exit(ErgoScope *s, uint32_t (*action)(void *env), void *env);
/* The end of s on every path: status is the frame's exit so far (with
   *failure for ERGO_FAILED, the raised cause for ERGO_RAISED). Releases
   the entries last first (a task: stopped and drained; an action: run);
   their defects join. A stop the task can observe beats success. The
   result is the frame's whole exit. */
uint32_t ergo_scope_end(ErgoScope *s, uint32_t status, uint64_t *failure);

/* ---- Tasks ---- */

/* Wait: the value, the typed failure (a lone one), or ERGO_RAISED with
   the rest. An interruption point of the waiter: stopped first or while
   it waits, it stops and drains t and raises its defects with the
   interruption. Consumes t. */
uint32_t ergo_task_wait(ErgoTask *t, uint64_t *value, uint64_t *failure);
/* task.ExitOf: waits as Wait does; ERGO_OK with *kind ERGO_EXIT_DONE
   (*value), _FAILED (*failure), _DEFECTED (contained: no one raises it
   again) or _STOPPED (a stop that was not the waiter's); ERGO_RAISED when
   the waiter was stopped. Consumes t. */
enum { ERGO_EXIT_DONE = 1u, ERGO_EXIT_FAILED = 2u, ERGO_EXIT_DEFECTED = 3u, ERGO_EXIT_STOPPED = 4u };
uint32_t ergo_task_exit_of(ErgoTask *t, uint32_t *kind, uint64_t *value, uint64_t *failure);
/* Stop: stops t and waits, uninterruptibly, until it ended, its releases
   included; ERGO_RAISED with its defects, else ERGO_OK. Consumes t. */
uint32_t ergo_task_stop(ErgoTask *t);
/* A stop request with no wait (task.StopAfter's fire, a scope's cancel):
   t and every task below it, except shielded subtrees. */
void ergo_task_interrupt(ErgoTask *t);

/* tasks.Transform: fn(env, i, ...) for i in 0..n-1, each on a child, at
   most limit at once; the first exit that is not a success ends it, the
   rest are stopped, all drained; values[i] on success. */
uint32_t ergo_tasks_all(const char *span, uint32_t n, uint32_t limit, ErgoIndexFn fn, void *env, uint64_t *values, uint64_t *failure);
/* tasks.Race: the first call to end decides (the lowest index among those
   that ended with their own exit); the rest are stopped, all drained. */
uint32_t ergo_tasks_race(const char *span, uint32_t n, ErgoIndexFn fn, void *env, uint64_t *value, uint64_t *failure);

/* Counters for tests and receipts. */
typedef struct ErgoScopeStats {
    uint64_t entry_allocs;
    uint64_t group_allocs;
    uint64_t defect_allocs;
} ErgoScopeStats;
ErgoScopeStats ergo_scope_stats(void);

#endif /* ERGO_SCOPE_H */
