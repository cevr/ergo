#include "actor.h"
#include "ergo_os.h"
#include "ergo_unwind.h"

/* The closure form of an actor (docs/specs/native-backend/actor-rows.md,
   Spec and State Layout; the ruling of 2026-12-21): the compiled tier's
   machine is a closure the lowering writes, and the spec's hooks are this
   file's generic C, which enters Ergo through the closure's boxed entry
   (ergo_ref.c, ergo_call_closure: word 1 of the cell). One spec per
   mailbox capacity serves every site; the site's closure lives in the
   machine environment, state[1], an RC cell made at the start and dropped
   when the actor ends.

   Words. A message, a decision's output, a failure and a state each cross
   as one word: a box (ergo_actor_box_new), an RC cell whose payload is the
   value's descriptor and then the value. So every hook drops or retains a
   word by the box alone (drop, drop_out, dup_out, dup_state, drop_state),
   whatever the site's types.

   The step closure takes one argument, the turn (ErgoActorTurn: the state
   word, one reference the closure owns; the message, owned), and writes
   its ErgoActorTurnOut at out (kind, the next state and the output, each
   owned, NULL for none), or fails with its failure word at out (failure
   tag 1). The hook maps the kind (std actor's decision kinds) to actor.c's
   step words: Stay and Tell commit next (CONTINUE), Enter and Emit commit
   it and open an entry (ENTERED), Ignore and Reject commit nothing (KEPT:
   a next word is dropped), Done ends the actor Finished with the output
   (FINISHED). out runs inside the closure, before the commit (rule 17).
   A refusal (kind 7: what the lowering does not run yet, by name) ends
   the actor DEFECTED with the text's box as its exit value, and then the
   run refused at the end's notice, in the interpreter tier's words
   (ergo_actor_clo_refuse); any other kind is a defect whose value is the
   box of "actor: the turn answered kind <n>". */

enum {
    CLO_ENTER = 0,
    CLO_STAY = 1,
    CLO_EMIT = 2,
    CLO_IGNORE = 3,
    CLO_REJECT = 4,
    CLO_DONE = 5,
    CLO_TELL = 6,
    /* The turn's refusal (fromcheck's actorcloRefused): out is the box of
       its text, a string. */
    CLO_REFUSED = 7,
    /* An RC cell's type tags (diagnostics only). */
    CLO_BOX_TAG = 0x41424fu,
    CLO_ENV_TAG = 0x41454eu,
    CLO_HANDLE_TAG = 0x41484eu,
    /* The box's value starts after its descriptor word. */
    CLO_BOX_VALUE = 8u
};

typedef int64_t (*CloBoxedFn)(void *clo, const void *arg, void *out);

static int64_t clo_call(void *clo, const void *arg, void *out) {
    CloBoxedFn f = ((CloBoxedFn *)clo)[1];
    return f(clo, arg, out);
}

void *ergo_actor_box_new(const ErgoTypeDesc *desc, const void *v) {
    uint32_t size = desc != NULL ? desc->size : 0u;
    uint8_t *b = (uint8_t *)ergo_rc_alloc(CLO_BOX_VALUE + size, CLO_BOX_TAG, 0u);
    *(const ErgoTypeDesc **)(void *)b = desc;
    if (size != 0u) {
        memcpy(b + CLO_BOX_VALUE, v, size);
    }
    /* The actor runs on any worker: its words are shared. */
    (void)ergo_rc_share(b);
    if (desc != NULL && desc->nrefs != 0u) {
        (void)ergo_desc_share(desc, b + CLO_BOX_VALUE);
    }
    return b;
}

void *ergo_actor_box_value(void *box) {
    return (uint8_t *)box + CLO_BOX_VALUE;
}

void ergo_actor_box_dup(void *box) {
    if (box != NULL) {
        (void)ergo_rc_dup(box);
    }
}

void ergo_actor_box_drop(void *box) {
    if (box == NULL || !ergo_rc_release(box)) {
        return;
    }
    const ErgoTypeDesc *desc = *(const ErgoTypeDesc **)box;
    if (desc != NULL && desc->nrefs != 0u) {
        ergo_desc_drop(desc, (uint8_t *)box + CLO_BOX_VALUE);
    }
    ergo_rc_free(box);
}

static void clo_dup_state(uint64_t s) {
    ergo_actor_box_dup((void *)(uintptr_t)s);
}

static void clo_drop_state(uint64_t s) {
    ergo_actor_box_drop((void *)(uintptr_t)s);
}

/* The states a Changes reader holds, a ring of cap boxes. */
typedef struct CloRing {
    struct CloRing *next; /* the rings a commit emptied, freed after it */
    int64_t cap, head, n;
    void *box[];
} CloRing;

/* A Changes loop's reader, on its actor's list from open to close. */
typedef struct CloReader {
    struct CloReader *next;
    int64_t room, missed;
    CloRing *ring;      /* NULL until it holds a state */
    ErgoFiber *waiting; /* its fiber, while it waits for a commit */
} CloReader;

/* An OnEnd action, a closure of no parameter. */
typedef struct CloAct {
    struct CloAct *next;
    void *f;
} CloAct;

/* The machine environment, shared by the runner (until the end's notice)
   and the handle: the site's step closure, one reference, dropped at the
   notice; whether the turn refused (the notice then ends the run); and,
   under lock, what other fibers read and add: the state's commit, its
   version, the readers and the end's actions
   (testdata/tla/ActorCloEnd.tla). A commit and a reader's open each hold
   the lock whole, so a reader has the state it opened with and then every
   commit, once. */
typedef struct CloEnv {
    void *step;
    bool refused;
    bool taken; /* the end took its actions: OnEnd is Stopped */
    bool ended; /* the end is published */
    ErgoLock lock;
    int64_t version;
    CloReader *readers;
    CloAct *acts; /* in the order the OnEnd calls came */
} CloEnv;

ErgoStr ergo_host_text(const uint8_t *p, int64_t n);
_Noreturn void ergo_actor_clo_refuse(void *box);

/* The run's end by a refusal, as the interpreter tier ends it (nb2run's
   refuse): "refused: " and the text of the string box on stderr, exit 1.
   The program's own output so far is flushed first. */
_Noreturn void ergo_actor_clo_refuse(void *box) {
    static const char head[] = "refused: ";
    ergo_stdout_flush();
    (void)ergo_write(2, (const uint8_t *)head, (int64_t)(sizeof(head) - 1u));
    if (box != NULL && *(const ErgoTypeDesc **)box == &ergo_desc_string) {
        const ErgoStr *s = (const ErgoStr *)ergo_actor_box_value(box);
        (void)ergo_write(2, s->ptr, s->len);
    } else {
        static const char none[] = "actor: a refusal with no text";
        (void)ergo_write(2, (const uint8_t *)none, (int64_t)(sizeof(none) - 1u));
    }
    (void)ergo_write(2, (const uint8_t *)"\n", 1);
    ergo_sys_exit(1);
}

/* The defect value of a turn that answered no kind of std actor's. */
static void *clo_kind_defect(int64_t k) {
    char text[64];
    bool neg = k < 0;
    uint64_t kind = neg ? (uint64_t)0 - (uint64_t)k : (uint64_t)k;
    static const char head[] = "actor: the turn answered kind ";
    size_t n = sizeof(head) - 1u;
    memcpy(text, head, n);
    char digits[20];
    size_t d = 0;
    do {
        digits[d++] = (char)('0' + (int)(kind % 10u));
        kind /= 10u;
    } while (kind != 0u);
    if (neg) {
        text[n++] = '-';
    }
    while (d > 0) {
        text[n++] = digits[--d];
    }
    ErgoStr s = ergo_host_text((const uint8_t *)text, (int64_t)n);
    return ergo_actor_box_new(&ergo_desc_string, &s);
}

static void clo_rings_drop(CloRing *r) {
    while (r != NULL) {
        CloRing *next = r->next;
        for (int64_t i = 0; i < r->n; i++) {
            ergo_actor_box_drop(r->box[(r->head + i) % r->cap]);
        }
        ergo_free(r);
        r = next;
    }
}

static void clo_env_free(void *payload) {
    CloEnv *env = (CloEnv *)payload;
    /* A reader no close reached: its loop was unwound by a defect. */
    while (env->readers != NULL) {
        CloReader *r = env->readers;
        env->readers = r->next;
        clo_rings_drop(r->ring);
        ergo_free(r);
    }
    ergo_lock_destroy(&env->lock);
}

/* Gives box, one reference of its own, to reader r; the lock is held. A
   reader that holds its room drops and counts what it holds, and holds box
   alone: the emptied ring goes on *gone, dropped after the lock (a box's
   drop runs the program's drops). */
static void clo_reader_put(CloReader *r, void *box, CloRing **gone) {
    CloRing *g = r->ring;
    if (g != NULL && g->n >= r->room) {
        r->missed += g->n;
        g->next = *gone;
        *gone = g;
        g = NULL;
    }
    if (g == NULL || g->n == g->cap) {
        int64_t cap = g == NULL ? 4 : g->cap * 2;
        cap = cap < r->room ? cap : r->room;
        CloRing *to = (CloRing *)ergo_alloc(sizeof *to + (size_t)cap * sizeof(void *));
        to->next = NULL;
        to->cap = cap;
        to->head = 0;
        to->n = 0;
        if (g != NULL) {
            for (; to->n < g->n; to->n++) {
                to->box[to->n] = g->box[(g->head + to->n) % g->cap];
            }
            ergo_free(g);
        }
        g = to;
    }
    g->box[(g->head + g->n) % g->cap] = box;
    g->n++;
    r->ring = g;
}

static void clo_reader_wake(CloReader *r) {
    if (r->waiting != NULL) {
        ergo_wake(r->waiting);
        r->waiting = NULL;
    }
}

/* Commits next as the actor's state, counts it and gives it to each open
   reader (Go's publishLocked). actor.c drops the state it replaced after
   the step. */
static void clo_commit(CloEnv *env, uint64_t *state, void *next) {
    CloRing *gone = NULL;
    ergo_lock(&env->lock);
    state[0] = (uint64_t)(uintptr_t)next;
    env->version++;
    for (CloReader *r = env->readers; r != NULL; r = r->next) {
        ergo_actor_box_dup(next);
        clo_reader_put(r, next, &gone);
        clo_reader_wake(r);
    }
    ergo_unlock(&env->lock);
    clo_rings_drop(gone);
}

static void clo_word_drop(void *w) {
    ergo_actor_box_drop(w);
}

static uint32_t clo_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    CloEnv *env = (CloEnv *)(uintptr_t)state[1];
    ErgoActorTurn turn;
    turn.state = (void *)(uintptr_t)state[0];
    turn.msg = msg;
    /* The closure takes the turn over: its own reference to the state. */
    ergo_actor_box_dup(turn.state);
    ErgoActorTurnOut res;
    memset(&res, 0, sizeof res);
    if (clo_call(env->step, &turn, &res) != 0) {
        /* The failure word, the first of out. */
        *out = *(void **)(void *)&res;
        return ERGO_STEP_FAILED;
    }
    switch (res.kind) {
    case CLO_STAY:
    case CLO_TELL:
    case CLO_ENTER:
    case CLO_EMIT: {
        if (res.next == NULL) {
            break;
        }
        bool same = (uint64_t)(uintptr_t)res.next == state[0];
        clo_commit(env, state, res.next);
        if (same) {
            /* The same box: actor.c releases nothing, so the turn's
               reference is given back here. */
            ergo_actor_box_drop(res.next);
        }
        *out = res.out;
        return res.kind == CLO_ENTER || res.kind == CLO_EMIT ? ERGO_STEP_ENTERED : ERGO_STEP_CONTINUE;
    }
    case CLO_IGNORE:
    case CLO_REJECT:
        ergo_actor_box_drop(res.next);
        *out = res.out;
        return ERGO_STEP_KEPT;
    case CLO_DONE:
        ergo_actor_box_drop(res.next);
        *out = res.out;
        return ERGO_STEP_FINISHED;
    case CLO_REFUSED:
        ergo_actor_box_drop(res.next);
        env->refused = true;
        *out = res.out;
        return ERGO_STEP_DEFECTED;
    default:
        break;
    }
    /* No kind of std actor's, or a commit with no state: a defect, by its
       kind. */
    ergo_actor_box_drop(res.next);
    ergo_actor_box_drop(res.out);
    *out = clo_kind_defect(res.kind);
    return ERGO_STEP_DEFECTED;
}

/* spec->leave: the turn's end probe (a NULL message), which runs the open
   entry's exit action with the state it holds. A turn that refused ends the
   run: nothing of the program runs after it. */
static void clo_leave(ErgoActor *self, const uint64_t state[2]) {
    (void)self;
    CloEnv *env = (CloEnv *)(uintptr_t)state[1];
    if (env->refused) {
        return;
    }
    ErgoActorTurn turn = {(void *)(uintptr_t)state[0], NULL};
    ergo_actor_box_dup(turn.state);
    ErgoActorTurnOut res;
    memset(&res, 0, sizeof res);
    (void)clo_call(env->step, &turn, &res);
}

/* spec->ending: takes the OnEnd actions, then runs each in the order the
   calls came. */
static void clo_ending(ErgoActor *self, const uint64_t state[2]) {
    (void)self;
    CloEnv *env = (CloEnv *)(uintptr_t)state[1];
    ergo_lock(&env->lock);
    env->taken = true;
    CloAct *act = env->acts;
    env->acts = NULL;
    ergo_unlock(&env->lock);
    while (act != NULL) {
        CloAct *next = act->next;
        if (!env->refused) {
            uint64_t none[2] = {0u, 0u};
            (void)clo_call(act->f, none, none);
        }
        ergo_closure_drop(act->f);
        ergo_free(act);
        act = next;
    }
}

/* The specs, one per capacity, made once and never freed: a spec outlives
   every actor spawned from it. */
typedef struct CloSpec {
    ErgoActorSpec spec;
    struct CloSpec *next;
} CloSpec;

static _Atomic(CloSpec *) clo_specs;
static _Atomic uint32_t clo_specs_lock;

static const ErgoActorSpec *clo_spec_for(uint32_t capacity) {
    for (CloSpec *s = atomic_load_explicit(&clo_specs, memory_order_acquire); s != NULL; s = s->next) {
        if (s->spec.capacity == capacity) {
            return &s->spec;
        }
    }
    while (atomic_exchange_explicit(&clo_specs_lock, 1u, memory_order_acquire) != 0u) {
    }
    CloSpec *head = atomic_load_explicit(&clo_specs, memory_order_relaxed);
    for (CloSpec *s = head; s != NULL; s = s->next) {
        if (s->spec.capacity == capacity) {
            atomic_store_explicit(&clo_specs_lock, 0u, memory_order_release);
            return &s->spec;
        }
    }
    /* The runtime's own block (ergo_os.h): never the program's. */
    CloSpec *n = (CloSpec *)ergo_os_alloc(sizeof *n);
    memset(n, 0, sizeof *n);
    n->spec.step = clo_step;
    n->spec.drop = clo_word_drop;
    n->spec.capacity = capacity;
    n->spec.drop_out = clo_word_drop;
    n->spec.dup_state = clo_dup_state;
    n->spec.drop_state = clo_drop_state;
    n->spec.dup_out = ergo_actor_box_dup;
    n->spec.leave = clo_leave;
    n->spec.ending = clo_ending;
    n->next = head;
    atomic_store_explicit(&clo_specs, n, memory_order_release);
    atomic_store_explicit(&clo_specs_lock, 0u, memory_order_release);
    return &n->spec;
}

/* The handle: a counted cell whose payload starts with its drop routine
   (ergo_handle_drop) and holds one reference to the actor and one to its
   environment. */
typedef struct CloHandle {
    ErgoDropFn drop;
    ErgoActor *actor;
    CloEnv *env;
} CloHandle;

static void clo_handle_free(void *p) {
    CloHandle *h = (CloHandle *)p;
    ergo_actor_release(h->actor);
    ergo_rc_drop(h->env, clo_env_free);
}

static CloEnv *clo_env(void *h) {
    return ((CloHandle *)h)->env;
}

static ErgoActor *clo_actor(void *h) {
    return ((CloHandle *)h)->actor;
}

/* The end's notice: no hook runs after it, so the step closure goes; the
   readers learn of the end.
   An actor the turn refused ends the run refused (its value the text's
   box); it is the first monitor, so it is told last. */
static void clo_env_end(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)ended;
    CloEnv *env = (CloEnv *)ctx;
    bool refused = env->refused;
    ergo_closure_drop(env->step);
    ergo_lock(&env->lock);
    env->ended = true;
    for (CloReader *r = env->readers; r != NULL; r = r->next) {
        clo_reader_wake(r);
    }
    ergo_unlock(&env->lock);
    ergo_rc_drop(env, clo_env_free);
    if (refused && kind == ERGO_EXIT_DEFECTED) {
        ergo_actor_clo_refuse(value);
    }
}

void *ergo_actor_clo_start(void *step, void *s0, uint32_t capacity) {
    CloEnv *env = (CloEnv *)ergo_rc_alloc(sizeof(CloEnv), CLO_ENV_TAG, ERGO_RC_FLAG_SHARED);
    memset(env, 0, sizeof *env);
    env->step = step;
    env->version = 1;
    ergo_lock_init(&env->lock);
    /* The runner's reference and the handle's. */
    (void)ergo_rc_dup(env);
    (void)ergo_closure_share(step);
    ErgoActor *a = ergo_actor_spawn(clo_spec_for(capacity), (uint64_t)(uintptr_t)s0, (uint64_t)(uintptr_t)env);
    (void)ergo_actor_monitor(a, clo_env_end, env);
    CloHandle *h = (CloHandle *)ergo_rc_alloc(sizeof(CloHandle), CLO_HANDLE_TAG, ERGO_RC_FLAG_SHARED);
    h->drop = clo_handle_free;
    h->actor = a;
    h->env = env;
    return h;
}

ErgoActor *ergo_actor_clo_actor(void *h) {
    return clo_actor(h);
}

uint32_t ergo_actor_clo_send(void *h, void *msg) {
    uint32_t st = ergo_actor_send(clo_actor(h), msg);
    if (st != ERGO_SEND_OK) {
        ergo_actor_box_drop(msg);
    }
    return st;
}

uint32_t ergo_actor_clo_ask(void *h, void *msg, void **answer) {
    *answer = NULL;
    return ergo_actor_ask(clo_actor(h), msg, answer);
}

uint32_t ergo_actor_clo_state(void *h, void **s) {
    uint64_t w[2] = {0u, 0u};
    uint32_t st = ergo_actor_live_state(clo_actor(h), w);
    *s = (void *)(uintptr_t)w[0];
    return st;
}

/* Stop's and Drain's end: OK, or FAILED with *failure the caller's own
   reference to the failure that ended the actor. */
static uint32_t clo_ended(uint32_t kind, void *value, void **failure) {
    if (kind == ERGO_EXIT_FAILED && value != NULL) {
        ergo_actor_box_dup(value);
        *failure = value;
        return ERGO_SEND_FAILED;
    }
    *failure = NULL;
    return ERGO_SEND_OK;
}

uint32_t ergo_actor_clo_stop(void *h, void **failure) {
    ErgoActor *a = clo_actor(h);
    ergo_actor_stop(a);
    void *v = NULL;
    uint32_t k = ergo_actor_wait(a, &v);
    return clo_ended(k, v, failure);
}

uint32_t ergo_actor_clo_drain(void *h, void **failure) {
    void *v = NULL;
    uint32_t k = ergo_actor_drain(clo_actor(h), &v);
    return clo_ended(k, v, failure);
}

/* ---- the end's actions and the exit ---- */

int64_t ergo_actor_clo_onend(void *h, void *f) {
    CloEnv *env = clo_env(h);
    (void)ergo_closure_share(f);
    CloAct *act = (CloAct *)ergo_alloc(sizeof *act);
    act->next = NULL;
    act->f = f;
    ergo_lock(&env->lock);
    bool taken = env->taken;
    if (!taken) {
        CloAct **at = &env->acts;
        while (*at != NULL) {
            at = &(*at)->next;
        }
        *at = act;
    }
    ergo_unlock(&env->lock);
    if (taken) {
        ergo_free(act);
        ergo_closure_drop(f);
        return ERGO_SEND_STOPPED;
    }
    return ERGO_SEND_OK;
}

bool ergo_actor_clo_ended(void *h) {
    return ergo_actor_exit_of(clo_actor(h), NULL, NULL) != ERGO_EXIT_NONE;
}

/* A wait for the end that a stop of its fiber ends too. */
typedef struct CloWait {
    ErgoLock lock;
    ErgoFiber *f;
    bool told;
} CloWait;

static void clo_wait_told(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)ended;
    (void)kind;
    (void)value;
    CloWait *w = (CloWait *)ctx;
    ergo_lock(&w->lock);
    w->told = true;
    if (w->f != ergo_fiber_self()) {
        ergo_wake(w->f);
    }
    ergo_unlock(&w->lock);
}

/* The exit's kind once the actor ended, or ERGO_EXIT_NONE when the waiting
   fiber was stopped first. */
static uint32_t clo_wait(ErgoActor *a) {
    uint32_t k = ergo_actor_exit_of(a, NULL, NULL);
    if (k != ERGO_EXIT_NONE) {
        return k;
    }
    CloWait w;
    ergo_lock_init(&w.lock);
    w.f = ergo_fiber_self();
    w.told = false;
    ErgoActorMonitor *m = ergo_actor_monitor(a, clo_wait_told, &w);
    ergo_lock(&w.lock);
    while (!w.told) {
        ergo_unlock(&w.lock);
        /* A monitor no longer listed is being told: w stays until it is. */
        if (m != NULL && ergo_fiber_stopping() && ergo_actor_demonitor(a, m)) {
            ergo_lock_destroy(&w.lock);
            return ERGO_EXIT_NONE;
        }
        ergo_park();
        ergo_lock(&w.lock);
    }
    ergo_unlock(&w.lock);
    ergo_lock_destroy(&w.lock);
    return ergo_actor_exit_of(a, NULL, NULL);
}

int64_t ergo_actor_clo_exit(void *h) {
    /* actor.h's kinds are std's exitKind plus one. */
    uint32_t k = clo_wait(clo_actor(h));
    return (int64_t)(k == ERGO_EXIT_NONE ? ERGO_EXIT_HALTED : k) - (int64_t)ERGO_EXIT_FINISHED;
}

/* The exit's value when it ended as kind, borrowed from the record. */
static void *clo_exit_value(void *h, uint32_t kind) {
    void *v = NULL;
    return ergo_actor_exit_of(clo_actor(h), &v, NULL) == kind ? v : NULL;
}

/* A copy of box's value at out, the caller's. */
static void clo_value_out(void *out, void *box) {
    const ErgoTypeDesc *desc = *(const ErgoTypeDesc **)box;
    if (desc != NULL && desc->size != 0u) {
        memcpy(out, ergo_actor_box_value(box), desc->size);
        if (desc->nrefs != 0u) {
            ergo_desc_dup(desc, out);
        }
    }
}

void ergo_actor_clo_final(void *out, void *h, uint64_t size) {
    void *v = clo_exit_value(h, ERGO_EXIT_FINISHED);
    if (v == NULL) {
        memset(out, 0, size);
        return;
    }
    clo_value_out(out, v);
}

void *ergo_actor_clo_failure(void *h) {
    void *v = clo_exit_value(h, ERGO_EXIT_FAILED);
    ergo_actor_box_dup(v);
    return v;
}

/* A Defected exit's text, borrowed: its value is a string's box. */
static ErgoStr clo_defect_str(void *h) {
    void *v = clo_exit_value(h, ERGO_EXIT_DEFECTED);
    if (v != NULL && *(const ErgoTypeDesc **)v == &ergo_desc_string) {
        return *(const ErgoStr *)ergo_actor_box_value(v);
    }
    ErgoStr none;
    memset(&none, 0, sizeof none);
    return none;
}

void ergo_actor_clo_defect_text(ErgoStr *out, void *h) {
    ErgoStr s = clo_defect_str(h);
    *out = ergo_host_text(s.ptr, s.len);
}

/* std/task's Defect handle as ergo_task.c's DefectView lays it out: its
   drop, then one reference to the defect cell. */
typedef struct CloDefect {
    ErgoDropFn drop;
    ErgoDefectCell *cell;
} CloDefect;

static void clo_defect_free(void *p) {
    ergo_defect_cell_drop(((CloDefect *)p)->cell);
}

void *ergo_actor_clo_defect(void *h) {
    ErgoStr s = clo_defect_str(h);
    CloDefect *d = (CloDefect *)ergo_rc_alloc(sizeof *d, 0u, ERGO_RC_FLAG_SHARED);
    d->drop = clo_defect_free;
    d->cell = ergo_defect_cell_create(s.ptr, s.len, NULL, 0, NULL, 0, 0);
    return d;
}

/* ---- Changes ---- */

/* The state the actor shows, one reference the caller's; the lock is
   held. */
static void *clo_shown(void *h) {
    uint64_t w[2];
    ergo_actor_state(clo_actor(h), w);
    ergo_actor_box_dup((void *)(uintptr_t)w[0]);
    return (void *)(uintptr_t)w[0];
}

void *ergo_actor_clo_changes_open(void *h, int64_t room) {
    CloEnv *env = clo_env(h);
    CloReader *r = (CloReader *)ergo_alloc(sizeof *r);
    memset(r, 0, sizeof *r);
    r->room = room < 1 ? 1 : room;
    CloRing *gone = NULL;
    ergo_lock(&env->lock);
    clo_reader_put(r, clo_shown(h), &gone);
    r->next = env->readers;
    env->readers = r;
    ergo_unlock(&env->lock);
    return r;
}

void ergo_actor_clo_changes_next(void *out, void *h, void *r, uint64_t s_off, uint64_t s_size, uint64_t n_off) {
    CloEnv *env = clo_env(h);
    CloReader *me = (CloReader *)r;
    uint8_t *o = (uint8_t *)out;
    void *box = NULL;
    int64_t missed = 0;
    ergo_lock(&env->lock);
    for (;;) {
        CloRing *g = me->ring;
        if (g != NULL && g->n > 0) {
            box = g->box[g->head];
            g->head = (g->head + 1) % g->cap;
            g->n--;
            missed = me->missed;
            me->missed = 0;
            break;
        }
        if (env->ended || ergo_fiber_stopping()) {
            break;
        }
        me->waiting = ergo_fiber_self();
        ergo_unlock(&env->lock);
        ergo_park();
        ergo_lock(&env->lock);
        /* A commit's wake cleared it; a stop's, or an older one, did not. */
        me->waiting = NULL;
    }
    ergo_unlock(&env->lock);
    *(int64_t *)(void *)o = box == NULL;
    *(int64_t *)(void *)(o + n_off) = missed;
    if (box == NULL) {
        memset(o + s_off, 0, s_size);
        return;
    }
    clo_value_out(o + s_off, box);
    ergo_actor_box_drop(box);
}

void ergo_actor_clo_changes_close(void *h, void *r) {
    CloEnv *env = clo_env(h);
    CloReader *me = (CloReader *)r;
    ergo_lock(&env->lock);
    for (CloReader **at = &env->readers; *at != NULL; at = &(*at)->next) {
        if (*at == me) {
            *at = me->next;
            break;
        }
    }
    ergo_unlock(&env->lock);
    clo_rings_drop(me->ring);
    ergo_free(me);
}

int64_t ergo_actor_clo_held(void *h) {
    CloEnv *env = clo_env(h);
    int64_t n = 0;
    ergo_lock(&env->lock);
    for (CloReader *r = env->readers; r != NULL; r = r->next) {
        n += r->ring != NULL ? r->ring->n : 0;
    }
    ergo_unlock(&env->lock);
    return n;
}

void ergo_actor_clo_shown(void *out, void *h, uint64_t v_off) {
    CloEnv *env = clo_env(h);
    ergo_lock(&env->lock);
    void *box = clo_shown(h);
    int64_t version = env->version;
    ergo_unlock(&env->lock);
    clo_value_out(out, box);
    ergo_actor_box_drop(box);
    *(int64_t *)(void *)((uint8_t *)out + v_off) = version;
}
