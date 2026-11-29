#ifndef ERGO_ACTOR_H
#define ERGO_ACTOR_H

/* Actors over the fiber scheduler (NB-5A r4): an actor is a record of 192
   bytes (its state, its mailbox header and its heap header) that holds no
   stack while it is idle. A send that finds it idle activates it: one
   compare-and-swap from Idle to Scheduled, whose winner starts a runner
   fiber on a pooled stack; the runner steps one message at a time until
   the mailbox is empty, stores Idle, looks once more, and ends, so its
   stack goes back to the pool. Its protocol is the Ergo model
   models/mailbox; the ABI the lowering uses is compiler/nativeabi/actor.ergo;
   the rules are the Go route's (runtime/v1 mailbox.go and actor.go;
   docs/spec/runtime.md, Machines and actors 11). */

#include "sched.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef struct ErgoActor ErgoActor;
typedef struct ErgoActorMonitor ErgoActorMonitor;
typedef struct ErgoActorLink ErgoActorLink;

enum {
    /* What a step returns: go on, or end the actor with *out its exit's
       value (Finished's output, Failed's failure). */
    ERGO_STEP_CONTINUE = 0,
    ERGO_STEP_FINISHED = 1,
    ERGO_STEP_FAILED = 3,
    ERGO_STEP_DEFECTED = 4,

    /* An actor's exit (actor.Exit, numbered as std actor's exitCode):
       none while it runs. */
    ERGO_EXIT_NONE = 0,
    ERGO_EXIT_FINISHED = 1,
    ERGO_EXIT_HALTED = 2,
    ERGO_EXIT_FAILED = 3,
    ERGO_EXIT_DEFECTED = 4,

    /* A Defected exit's reason the runtime gives: a linked peer's abnormal
       exit (std actor's LinkedExit). */
    ERGO_REASON_NONE = 0,
    ERGO_REASON_LINKED = 1,

    /* A send's outcome: queued, or Stopped (the actor has ended or a stop
       was requested): the message is not taken, the caller still owns it. */
    ERGO_SEND_OK = 0,
    ERGO_SEND_STOPPED = 1,

    /* The bytes of an actor record, its mailbox and heap headers in it. */
    ERGO_ACTOR_RECORD_BYTES = 192,
    /* The first chunk of an actor's heap, taken at its first allocation. */
    ERGO_ACTOR_FIRST_CHUNK = 256,
    /* Messages a runner steps before it yields its worker. */
    ERGO_ACTOR_BATCH = 64
};

/* A step: one message, the actor's two state words, run to completion. */
typedef uint32_t (*ErgoActorStep)(ErgoActor *self, uint64_t *state, void *msg, void **out);
/* Drops a message the actor never stepped (queued at its end). */
typedef void (*ErgoActorDrop)(void *msg);
/* A monitor's report: once, when the actor has ended, on the fiber that
   ended it (or at once on the monitoring fiber when it had ended). */
typedef void (*ErgoActorNotify)(void *ctx, ErgoActor *ended, uint32_t kind, void *value);

typedef struct ErgoActorSpec {
    ErgoActorStep step;
    ErgoActorDrop drop;
    /* 0: unbounded; else a send waits while this many are queued. */
    uint32_t capacity;
    uint32_t _pad;
    /* 0: no limit on the actor's heap. */
    uint64_t limit_bytes;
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
} ErgoActorStats;

/* On a fiber. The handle is one reference: release it. */
ErgoActor *ergo_actor_spawn(const ErgoActorSpec *spec, uint64_t s0, uint64_t s1);
void ergo_actor_retain(ErgoActor *a);
void ergo_actor_release(ErgoActor *a);
/* Moves msg into the mailbox (ERGO_SEND_OK), or fails Stopped and keeps
   nothing. A bounded mailbox that is full parks the sender. */
uint32_t ergo_actor_send(ErgoActor *a, void *msg);
/* The actor whose step runs on this fiber, or NULL. */
ErgoActor *ergo_actor_self(void);
uint64_t ergo_actor_id(const ErgoActor *a);
/* Closes the mailbox and asks the actor to end Halted after its step. */
void ergo_actor_stop(ErgoActor *a);
/* Parks until a has ended; its exit kind, its value in *value. */
uint32_t ergo_actor_wait(ErgoActor *a, void **value);
/* The exit, or ERGO_EXIT_NONE while it runs. */
uint32_t ergo_actor_exit_of(ErgoActor *a, void **value, uint32_t *reason);
/* The state words: the last state of an ended actor. */
void ergo_actor_state(ErgoActor *a, uint64_t out[2]);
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
ErgoActorStats ergo_actor_stats(void);

#ifdef __cplusplus
}
#endif

#endif
