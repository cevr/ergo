#ifndef ERGO_ACTOR_H
#define ERGO_ACTOR_H

/* Actors over the fiber scheduler (NB-5A r4 and r5). An actor is a
   192-byte record: its state, its mailbox header and its heap header. An
   idle actor holds no stack. A send that finds it idle activates it with
   one compare-and-swap from Idle to Scheduled. The winner puts it on the
   ready list, and a drainer fiber on a pooled stack runs it: it steps one
   message at a time until the mailbox is empty, stores Idle and looks
   once more. The protocol is the Ergo model models/mailbox (Design, and
   Admission for the bounded mailbox). The ABI the lowering uses is
   compiler/nativeabi/actor.ergo. The rules are the Go route's (runtime/v1
   mailbox.go and actor.go; docs/spec/runtime.md, Machines and actors 11). */

#include "sched.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef struct ErgoActor ErgoActor;
typedef struct ErgoActorMonitor ErgoActorMonitor;
typedef struct ErgoActorLink ErgoActorLink;
typedef struct ErgoActorWork ErgoActorWork;

enum {
    /* What a step returns. CONTINUE: the state is committed and the entry
       stays (Stay, Tell). KEPT: as CONTINUE, but the state is unchanged
       and nothing is committed (Ignore, Reject: the version stays, as
       Go's publish does not run for them). ENTERED: a new entry opens
       (Enter, Emit): the old entry's work is stopped, and its timer
       goes stale; then the new entry arms its timer and starts its work.
       The others end the actor, with *out the exit's value (Finished's
       output, Failed's failure). A failed step of an Ask is the asker's
       failure, and the actor goes on. */
    ERGO_STEP_CONTINUE = 0,
    ERGO_STEP_FINISHED = 1,
    ERGO_STEP_FAILED = 3,
    ERGO_STEP_DEFECTED = 4,
    ERGO_STEP_ENTERED = 5,
    ERGO_STEP_KEPT = 6,

    /* An actor's exit (actor.Exit, numbered as std actor's exitCode):
       none while it runs. */
    ERGO_EXIT_NONE = 0,
    ERGO_EXIT_FINISHED = 1,
    ERGO_EXIT_HALTED = 2,
    ERGO_EXIT_FAILED = 3,
    ERGO_EXIT_DEFECTED = 4,

    /* A Defected exit's reason: a linked peer's abnormal exit (std actor's
       LinkedExit), or a defect of a work, a source or a restart's state. */
    ERGO_REASON_NONE = 0,
    ERGO_REASON_LINKED = 1,
    ERGO_REASON_WORK = 2,
    ERGO_REASON_FRESH = 3,
    /* A child's defect (rule 13): it ends the parent, as a work's does. */
    ERGO_REASON_CHILD = 4,

    /* A send's, an Ask's, a Feed's and a State read's outcome. OK. STOPPED:
       the actor has ended or admission closed (the language's Stopped).
       FAILED: the step of an Ask failed, and *answer is its failure. */
    ERGO_SEND_OK = 0,
    ERGO_SEND_STOPPED = 1,
    ERGO_SEND_FAILED = 3,

    /* An After that arms no timer. */
    ERGO_NO_TIMER = -1,
    /* An After whose delay is not positive (MachineTimerNotPositive):
       *signal is the defect, which ends the actor Defected. */
    ERGO_TIMER_DEFECT = -2,

    /* ErgoActorSpec.flags: an unbounded mailbox, whatever the capacity.
       Nothing in std sets it; the runtime's own supervisor (sup.c) does. */
    ERGO_ACTOR_UNBOUNDED = 1,

    /* The bytes of an actor record, its mailbox and heap headers in it. */
    ERGO_ACTOR_RECORD_BYTES = 192,
    /* The first chunk of an actor's heap, taken at its first allocation. */
    ERGO_ACTOR_FIRST_CHUNK = 256,
    /* Messages a runner steps before it yields its worker. */
    ERGO_ACTOR_BATCH = 64
};

/* A step: one message, the actor's two state words, run to completion.
   *out is NULL on entry. On CONTINUE, KEPT or ENTERED it may hold the
   decision's value: an Ask's answer, which the asker takes, or else
   spec->drop_out drops it. A step that replaces state[0] leaves the S it
   replaced to the runtime, which releases it (spec->drop_state). */
typedef uint32_t (*ErgoActorStep)(ErgoActor *self, uint64_t *state, void *msg, void **out);
/* Drops a message the actor never stepped (queued at its end). */
typedef void (*ErgoActorDrop)(void *msg);
/* Retains (dup) or releases (drop) the S of state[0]. */
typedef void (*ErgoActorStateRef)(uint64_t s);
/* Retains a decision's value (one more reference to *out). */
typedef void (*ErgoActorDup)(void *out);
/* A step of the actor's end that the machine runs itself, on the runner:
   state is the actor's, whose last commit it holds. */
typedef void (*ErgoActorHook)(ErgoActor *self, const uint64_t state[2]);
/* A monitor's report: once, when the actor has ended, on the fiber that
   ended it (or at once on the monitoring fiber when it had ended). value
   is borrowed from the record and lives until its release: a reader that
   keeps it past its handle retains it itself. */
typedef void (*ErgoActorNotify)(void *ctx, ErgoActor *ended, uint32_t kind, void *value);
/* The entry's timer (a machine's After): the delay in nanoseconds and,
   in *signal, the message the timer delivers. ERGO_NO_TIMER: none.
   ERGO_TIMER_DEFECT: a delay that is not positive, with the defect in
   *signal: the entry does not open (no timer, no work) and the actor
   ends Defected with that defect as its exit value, as a step's defect
   does (a supervised actor crashes; runtime/v1 actor.go, arm). */
typedef int64_t (*ErgoActorAfter)(const uint64_t state[2], void **signal);
/* The entry's work (a machine's Work): its environment, or NULL for none.
   It runs on the runner, so it must not park. */
typedef void *(*ErgoActorWorkOf)(const uint64_t state[2]);
/* A work's body, on a fiber of its own: it sends with ergo_actor_work_send
   and owns env. It returns 0, or ERGO_STEP_DEFECTED for a defect, which
   ends the actor (never dropped). */
typedef uint32_t (*ErgoActorWorkRun)(ErgoActorWork *w, void *env);
/* A source of Feed, on a fiber of its own: it sends with ergo_actor_send
   and stops at its first Stopped. It returns 0, or ERGO_STEP_DEFECTED. */
typedef uint32_t (*ErgoActorSource)(ErgoActor *a, void *env);
/* A supervised actor's restart (rule 16): the new incarnation's state.
   It returns 0, or a defect of the incarnation, which is a crash too. */
typedef uint32_t (*ErgoActorFresh)(ErgoActor *self, uint64_t state[2]);
/* A crash's answer (tasks.Decide): wait this many nanoseconds, then
   restart; negative: give up. */
typedef int64_t (*ErgoActorDecide)(void *ctx, ErgoActor *self);
/* A child's output for its parent (actor.Child's toParent, rule 13): the
   parent's message for the child's Emit, Tell or Done output, or NULL for
   none. out stays the child's: its asker takes it, or drop_out drops it.
   It runs on the child's runner and must not park. */
typedef void *(*ErgoActorToParent)(const void *out);

/* What the lowering emits once per machine: it outlives every actor
   spawned from it. Every hook but step may be NULL. */
typedef struct ErgoActorSpec {
    ErgoActorStep step;
    ErgoActorDrop drop;
    /* 0: a rendezvous (Go's capacity 0): a send waits until the runner
       takes its message, and admission's close turns the waiting sends
       away Stopped. Else a send waits while this many are queued, and the
       waiting senders are served first come, first served. A timer's
       signal, a source's start and a child's output never wait at 0. */
    uint32_t capacity;
    /* ERGO_ACTOR_UNBOUNDED: no send waits, and capacity is not read. */
    uint32_t flags;
    /* 0: no limit on the actor's heap. */
    uint64_t limit_bytes;
    /* Drops a decision's value; at the record's release it also drops the
       exit value of a Finished or Failed end, so it takes an output word
       and a failure word alike. */
    ErgoActorDrop drop_out;
    ErgoActorAfter after;
    ErgoActorWorkOf work_of;
    ErgoActorWorkRun work_run;
    ErgoActorFresh fresh;
    ErgoActorDecide decide;
    /* state[0]'s S when it is an RC box (NULL for an inline scalar S). The
       spawn's s0 is the actor's. A State read gives the reader an S it
       owns (dup_state; the reader drops it); the commit of a step or of a
       restart releases the S it replaced, and the record's free the last. */
    ErgoActorStateRef dup_state;
    ErgoActorStateRef drop_state;
    /* The actor keeps the last decision's value (latest, rule 12) with one
       reference of its own, besides the asker's; NULL: it keeps none. */
    ErgoActorDup dup_out;
    /* The open entry's exit action (rule 18), once per entry: at the
       actor's end and at a supervised actor's crash, after the entry's
       children and work ended and before the sources stop and the queue is
       dropped. A step that returns ENTERED ran the one of the entry it
       left itself. */
    ErgoActorHook leave;
    /* The end's actions (rule 14b), once, at the actor's end: after the
       sources ended and before the queue is dropped and the end is
       published, so Stop, Drain and every wait return after them. */
    ErgoActorHook ending;
} ErgoActorSpec;

/* Counted by the runtime, never read from RSS. */
typedef struct ErgoActorStats {
    uint64_t actors_live;
    uint64_t record_bytes;
    uint64_t node_bytes;
    uint64_t monitor_bytes;
    uint64_t heap_bytes;
    /* Bytes the pools mapped: what the counts above take from the system. */
    uint64_t pool_mapped;
    /* Runner fibers alive: each holds a stack. */
    uint64_t stacks_held;
    uint64_t activations;
    /* Armed timers, and the record a stepped actor takes for its last
       decision, its version and its stale count. */
    uint64_t extra_bytes;
} ErgoActorStats;

/* On a fiber. The handle is one reference: release it. The first entry
   arms its timer and starts its work here. */
ErgoActor *ergo_actor_spawn(const ErgoActorSpec *spec, uint64_t s0, uint64_t s1);
/* ergo_actor_spawn for a supervised actor (std actor's Supervise, rule
   16): after a defect, decide(ctx) answers; the restart runs spec->fresh. */
ErgoActor *ergo_actor_supervise(const ErgoActorSpec *spec, uint64_t s0, uint64_t s1, void *decide_ctx);
void ergo_actor_retain(ErgoActor *a);
void ergo_actor_release(ErgoActor *a);
/* Moves msg into the mailbox (ERGO_SEND_OK), or fails Stopped and keeps
   nothing. A bounded mailbox that is full parks the sender. */
uint32_t ergo_actor_send(ErgoActor *a, void *msg);
/* a.Ask(msg): parks until the step of msg has run. OK with *answer the
   step's value, FAILED with its failure, or STOPPED when the actor ended
   first. msg is always consumed (dropped when it was never stepped). The
   answer of an Ask whose step finished the actor is its exit value: the
   asker's own reference when the spec has dup_out (the record keeps its
   own), else borrowed from the record. */
uint32_t ergo_actor_ask(ErgoActor *a, void *msg, void **answer);
/* a.State(): the state after every message admitted before it, in out.
   STOPPED once the actor ended, with its last state. The S is the
   caller's (spec->dup_state ran for it): it releases it. */
uint32_t ergo_actor_live_state(ErgoActor *a, uint64_t out[2]);
/* hasLatest(a): a has stepped a signal (any decision, a Reject and an
   Ignore included; a failed step, a defect or a dropped signal not). Once
   true it stays true. */
bool ergo_actor_has_latest(ErgoActor *a);
/* latest(a): the last stepped signal's decision value, retained for the
   caller (it drops it with spec->drop_out); NULL before the first, or for
   a spec with no dup_out. */
void *ergo_actor_latest(ErgoActor *a);
/* The states a showed: 1 for its first, one more for each commit (a Stay,
   a Tell, an Enter, an Emit, a restart's fresh state; not an Ignore, a
   Reject or a Done). */
uint64_t ergo_actor_version(ErgoActor *a);
/* Feed(a, source): admits the source as a send is admitted; the runner
   starts it on a fiber of its own when it reaches it. STOPPED: env stays
   the caller's. drop_env frees env if the actor ends before the start. */
uint32_t ergo_actor_feed(ErgoActor *a, ErgoActorSource run, void *env, ErgoActorDrop drop_env);
/* A work's send: tagged with its entry, so a signal of an ended entry is
   dropped. STOPPED once the actor ended or the work is stopped. */
uint32_t ergo_actor_work_send(ErgoActorWork *w, void *msg);
ErgoActor *ergo_actor_work_actor(ErgoActorWork *w);
/* actor.Child(send, m, capacity, toParent), in the work w on its fiber: an
   actor of spec that w's entry owns (rule 13), or NULL when that entry
   has ended (nothing starts). Its outputs reach the parent through
   to_parent as signals of the entry, and one of an ended entry is
   dropped. When the entry ends, and when the parent ends, its children
   stop, the last started first, each one's own children first, before
   the entry's timer and work stop and before the next entry opens. A
   child's failure ends only the child; its defect ends the parent
   (ERGO_REASON_CHILD). The handle is one reference: release it. */
ErgoActor *ergo_actor_child(ErgoActorWork *w, const ErgoActorSpec *spec, uint64_t s0, uint64_t s1, ErgoActorToParent to_parent);
/* The actor whose step runs on this fiber, or NULL. */
ErgoActor *ergo_actor_self(void);
uint64_t ergo_actor_id(const ErgoActor *a);
/* Closes the mailbox and asks the actor to end Halted after its step. */
void ergo_actor_stop(ErgoActor *a);
/* a.Drain(): closes admission, steps every message queued before it, then
   ends Halted (or as a queued message ends it). Parks for the end. */
uint32_t ergo_actor_drain(ErgoActor *a, void **value);
/* Parks until a has ended; its exit kind, its value in *value. Here, in
   ergo_actor_exit_of and ergo_actor_drain, *value is borrowed from the
   record and lives until its release: a reader that keeps it past its
   handle retains it itself. */
uint32_t ergo_actor_wait(ErgoActor *a, void **value);
/* The exit, or ERGO_EXIT_NONE while it runs. */
uint32_t ergo_actor_exit_of(ErgoActor *a, void **value, uint32_t *reason);
/* The state words: the last state of an ended actor. */
void ergo_actor_state(ErgoActor *a, uint64_t out[2]);
/* The restarts a supervised actor made (actor.Restarts). */
uint32_t ergo_actor_restarts(ErgoActor *a);
/* The senders parked on a's full mailbox, now (for observers). */
uint32_t ergo_actor_senders_waiting(const ErgoActor *a);
/* a.Dropped(): the signals of ended entries a dropped (a stale timer's
   or work's signal); 0 for an actor that never held them. */
uint64_t ergo_actor_dropped(const ErgoActor *a);
/* Notify runs exactly once, unless a demonitor that returns true comes
   first; m is the runtime's until then. */
ErgoActorMonitor *ergo_actor_monitor(ErgoActor *a, ErgoActorNotify notify, void *ctx);
bool ergo_actor_demonitor(ErgoActor *a, ErgoActorMonitor *m);
/* A link both ways: a Failed or Defected exit of one ends the other
   Defected with ERGO_REASON_LINKED. The handle is the caller's to unlink. */
ErgoActorLink *ergo_actor_link(ErgoActor *a, ErgoActor *b);
void ergo_actor_unlink(ErgoActorLink *l);
/* Bytes from the running actor's heap, freed whole at its exit; NULL past
   its limit_bytes or outside an actor. */
void *ergo_actor_take_bytes(size_t size);
/* The running drainer's per-turn scratch arena, reset as soon as each
   completed step returns and destroyed when its drainer exits; NULL (or 0
   chunks) outside an active actor step. */
ErgoArena *ergo_actor_turn_arena(void);
void *ergo_actor_turn_alloc(size_t size, size_t align);
size_t ergo_actor_turn_arena_chunks(void);
ErgoActorStats ergo_actor_stats(void);

/* ---- Supervisors (std actor's DynamicSupervisor, supervise.ergo) ----

   A supervisor is an actor that starts children by their specs and
   restarts them by its policy: a Permanent child always, a Transient one
   after an abnormal exit (Failed or Defected), a Temporary one never. A
   crash restarts the crashed child (OneForOne), it and the children
   started after it (RestForOne), or every child (AllForOne), stopping the
   others last started first. Past Intensity (max restarts in period) the
   supervisor gives up: it stops its children and ends Failed (GaveUp).
   Shutdown stops every child, last started first, then the supervisor. */

typedef struct ErgoSup ErgoSup;

enum {
    ERGO_PERMANENT = 0,
    ERGO_TRANSIENT = 1,
    ERGO_TEMPORARY = 2,

    ERGO_ONE_FOR_ONE = 0,
    ERGO_ALL_FOR_ONE = 1,
    ERGO_REST_FOR_ONE = 2,

    /* A supervisor's typed failure: tasks.GaveUp. */
    ERGO_SUP_GAVE_UP = 5
};

/* A child's start, on the supervisor's runner: the child's handle (the
   supervisor keeps that reference), or NULL for a defect of the start,
   which ends the supervisor Defected. */
typedef ErgoActor *(*ErgoChildStart)(void *env);
/* The policy's backoff (schedule.Decide): the wait before the n-th
   restart in the window, since_first after its first; negative: stop. */
typedef int64_t (*ErgoSupBackoff)(void *ctx, uint32_t n, uint64_t since_first);

typedef struct ErgoSupPolicy {
    uint32_t strategy;
    uint32_t max;
    uint64_t period_ns;
    /* NULL: restart at once (schedule.Forever). */
    ErgoSupBackoff backoff;
    void *backoff_ctx;
} ErgoSupPolicy;

/* On a fiber; the policy is copied. */
ErgoSup *ergo_sup_start(const ErgoSupPolicy *policy);
/* Starts a child: OK with *id, or STOPPED when the supervisor has ended.
   name is kept until the child is removed. */
uint32_t ergo_sup_add(ErgoSup *s, const char *name, uint32_t restart, ErgoChildStart start, void *env, uint64_t *id);
/* Stops and removes a child, with no restart. STOPPED: the supervisor ended. */
uint32_t ergo_sup_stop_child(ErgoSup *s, uint64_t id);
/* The children's ids in start order, up to cap of them; their count. */
uint32_t ergo_sup_children(ErgoSup *s, uint64_t *ids, uint32_t cap);
uint32_t ergo_sup_restarts_of(ErgoSup *s, uint64_t id);
/* Stops every child, last started first, then the supervisor: 0,
   ERGO_SUP_GAVE_UP when it had given up, or ERGO_EXIT_DEFECTED when a
   start defected. */
uint32_t ergo_sup_shutdown(ErgoSup *s);
ErgoActor *ergo_sup_actor(ErgoSup *s);
void ergo_sup_release(ErgoSup *s);

/* The closure form (actor_clo.c; actor-rows.md, Spec and State Layout):
   the compiled tier's actor, whose machine is one Ergo closure of the
   start site and whose words are boxes. */

/* The step closure's one argument: the state word (one reference the
   closure owns) and the message (owned). */
/* A NULL message is the end probe: the closure runs the open entry's exit
   action with the state and answers no word. */
typedef struct ErgoActorTurn {
    void *state;
    void *msg;
} ErgoActorTurn;

/* What the step closure writes at out on its value: std actor's decision
   kind (Enter 0, Stay 1, Emit 2, Ignore 3, Reject 4, Done 5, Tell 6), the
   next state and the decision's output, each owned, NULL for none (a
   next of Ignore, Reject or Done is dropped). On a failure (tag 1) out's
   first word is the failure's box. */
typedef struct ErgoActorTurnOut {
    int64_t kind;
    void *next;
    void *out;
} ErgoActorTurnOut;

/* A word: an RC cell, shared, of desc and a copy of the value at v (taken
   over); its value's address; one more reference; one less, the value
   dropped by desc with the last. */
void *ergo_actor_box_new(const ErgoTypeDesc *desc, const void *v);
void *ergo_actor_box_value(void *box);
void ergo_actor_box_dup(void *box);
void ergo_actor_box_drop(void *box);
/* start (MachineSupervise, limit 0: no supervision): an actor of the step
   closure (taken over) from the state s0 (taken over) with a mailbox of
   capacity (0: a rendezvous), as a handle (ergo_handle_drop drops it). */
void *ergo_actor_clo_start(void *step, void *s0, uint32_t capacity);
ErgoActor *ergo_actor_clo_actor(void *h);
/* Send: OK, or STOPPED with msg dropped. */
uint32_t ergo_actor_clo_send(void *h, void *msg);
/* Ask: OK with *answer the decision's output, FAILED with the step's
   failure, each the caller's; STOPPED with NULL. msg is consumed. */
uint32_t ergo_actor_clo_ask(void *h, void *msg, void **answer);
/* State and live: *s the state, the caller's; STOPPED once ended. */
uint32_t ergo_actor_clo_state(void *h, void **s);
/* Stop and Drain: OK, or FAILED with *failure (the caller's) the failure
   that ended the actor. */
uint32_t ergo_actor_clo_stop(void *h, void **failure);
uint32_t ergo_actor_clo_drain(void *h, void **failure);
/* OnEnd: OK with f (a closure of no parameter, taken over) added to the
   end's actions, or STOPPED with f dropped once the end took them. */
int64_t ergo_actor_clo_onend(void *h, void *f);
/* Whether the actor's end is published; never waits. */
bool ergo_actor_clo_ended(void *h);
/* The exit, waited for: std actor's exitKind (0 Finished, 1 Halted, 2
   Failed, 3 Defected). A stop of the waiting fiber ends the wait: 1. */
int64_t ergo_actor_clo_exit(void *h);
/* A Finished exit's output copied at out, the caller's; else size zeros. */
void ergo_actor_clo_final(void *out, void *h, uint64_t size);
/* A Failed exit's failure, its box the caller's; else NULL. */
void *ergo_actor_clo_failure(void *h);
/* A Defected exit's text ("" when it has none), and its std/task Defect
   handle. */
void ergo_actor_clo_defect_text(ErgoStr *out, void *h);
void *ergo_actor_clo_defect(void *h);
/* Changes. open: a reader of at most room states (1 under 1), the state
   at the call held first. next: 0 with the reader's next state at out +
   s_off (the caller's) and at out + n_off the states its room dropped just
   before it, or 1 with zeros once the actor ended (or the waiting fiber is
   stopped) and the reader holds none; the status is out's first word. close
   frees the reader. held: the states every open reader holds. shown: the
   state at out and at out + v_off its version, read together. */
void *ergo_actor_clo_changes_open(void *h, int64_t room);
void ergo_actor_clo_changes_next(void *out, void *h, void *r, uint64_t s_off, uint64_t s_size, uint64_t n_off);
void ergo_actor_clo_changes_close(void *h, void *r);
int64_t ergo_actor_clo_held(void *h);
void ergo_actor_clo_shown(void *out, void *h, uint64_t v_off);

#ifdef __cplusplus
}
#endif

#endif
