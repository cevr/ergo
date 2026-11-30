#include "actor.h"

/* Supervisors (actor.h; NB-5A r5): std actor's DynamicSupervisor
   (internal/sketch/std/actor/supervise.ergo), whose rules this file keeps
   step for step: supStep, supHandleExit, executeRestarts,
   prepareStrategyRestart and rearmState, with tasks.NextRestart for the
   intensity. A supervisor is an actor whose state word points to its
   SupState, which only its step touches. A child's exit comes to it as a
   message from a monitor, tagged with the child's generation, so the exit
   of a child it stopped or restarted is ignored. A restart that waits a
   backoff arms the actor's entry timer (After), as rearmState does. */

enum { M_ADD = 0, M_STOP = 1, M_EXITED = 2, M_TICK = 3, M_CHILDREN = 4, M_RESTARTS = 5, M_SHUTDOWN = 6 };

typedef struct SupMsg {
    uint32_t kind;
    uint32_t heap;
    uint64_t seq;
    uint64_t gen;
    uint32_t abnormal;
    uint32_t restart;
    const char *name;
    ErgoChildStart start;
    void *env;
    uint64_t *ids;
    uint32_t cap;
    uint32_t n;
} SupMsg;

typedef struct Entry {
    uint64_t seq;
    uint64_t gen;
    const char *name;
    ErgoChildStart start;
    void *env;
    ErgoActor *target;
    uint64_t due;
    uint32_t restart;
    uint32_t restarts;
    bool running;
    bool awaiting;
} Entry;

typedef struct SupState {
    ErgoSupPolicy policy;
    uint64_t origin;
    uint64_t *past;
    uint32_t npast;
    uint32_t n;
    uint32_t cap;
    bool has_timer;
    int64_t next_delay;
    uint64_t next_seq;
    uint64_t next_gen;
    Entry *e;
    ErgoActor *self;
} SupState;

struct ErgoSup {
    ErgoActor *a;
    SupState *st;
};

static SupMsg tick_msg = {.kind = M_TICK};

static void sup_drop(void *msg) {
    SupMsg *m = (SupMsg *)msg;
    if (m != NULL && m->heap != 0u) {
        ergo_os_free(m);
    }
}

static int64_t sup_after(const uint64_t state[2], void **signal) {
    SupState *s = (SupState *)(uintptr_t)state[0];
    if (!s->has_timer) {
        return ERGO_NO_TIMER;
    }
    *signal = &tick_msg;
    return s->next_delay;
}

static uint64_t elapsed(SupState *s) {
    return ergo_now() - s->origin;
}

/* A child's exit, on the fiber that ended it: a message to the supervisor,
   dropped once the supervisor has ended. */
typedef struct ExitCtx {
    ErgoActor *sup;
    uint64_t seq;
    uint64_t gen;
} ExitCtx;

static void exit_notify(void *ctx, ErgoActor *ended, uint32_t kind, void *value) {
    (void)ended;
    (void)value;
    ExitCtx *c = (ExitCtx *)ctx;
    SupMsg *m = (SupMsg *)ergo_os_calloc(1u, sizeof *m);
    if (m == NULL) {
        ergo_os_abort();
    }
    m->kind = M_EXITED;
    m->heap = 1u;
    m->seq = c->seq;
    m->gen = c->gen;
    m->abnormal = kind == ERGO_EXIT_FAILED || kind == ERGO_EXIT_DEFECTED;
    if (ergo_actor_send(c->sup, m) != ERGO_SEND_OK) {
        ergo_os_free(m);
    }
    ergo_actor_release(c->sup);
    ergo_os_free(c);
}

static void attach(SupState *s, ErgoActor *t, uint64_t seq, uint64_t gen) {
    ExitCtx *c = (ExitCtx *)ergo_os_alloc(sizeof *c);
    if (c == NULL) {
        ergo_os_abort();
    }
    ergo_actor_retain(s->self);
    c->sup = s->self;
    c->seq = seq;
    c->gen = gen;
    (void)ergo_actor_monitor(t, exit_notify, c);
}

/* StopPeer: a child's Stop, which waits for its end. */
static void stop_peer(Entry *e) {
    if (e->target == NULL) {
        return;
    }
    ergo_actor_stop(e->target);
    (void)ergo_actor_wait(e->target, NULL);
    ergo_actor_release(e->target);
    e->target = NULL;
}

static void forget(Entry *e) {
    if (e->target != NULL) {
        ergo_actor_release(e->target);
        e->target = NULL;
    }
}

static int find(SupState *s, uint64_t seq) {
    for (uint32_t i = 0; i < s->n; i++) {
        if (s->e[i].seq == seq) {
            return (int)i;
        }
    }
    return -1;
}

static void remove_at(SupState *s, uint32_t i) {
    forget(&s->e[i]);
    memmove(&s->e[i], &s->e[i + 1u], (size_t)(s->n - i - 1u) * sizeof(Entry));
    s->n--;
}

/* rearmState: the earliest restart due arms the entry timer. */
static uint32_t rearm(SupState *s) {
    bool found = false;
    uint64_t min = 0u;
    for (uint32_t i = 0; i < s->n; i++) {
        if (s->e[i].awaiting && (!found || s->e[i].due < min)) {
            found = true;
            min = s->e[i].due;
        }
    }
    s->has_timer = found;
    s->next_delay = 0;
    if (found) {
        uint64_t now = elapsed(s);
        s->next_delay = min > now ? (int64_t)(min - now) : 0;
    }
    return ERGO_STEP_ENTERED;
}

/* tasks.NextRestart: GiveUp (negative) when Intensity allows no more,
   else the backoff's wait, with now recorded in the window. */
static int64_t next_restart(SupState *s, uint64_t now) {
    uint32_t n = 0u;
    uint64_t first = now;
    uint64_t period = s->policy.period_ns;
    for (uint32_t i = 0; i < s->npast; i++) {
        uint64_t t = s->past[i];
        if (t + period > now && t <= now) {
            if (n == 0u) {
                first = t;
            }
            n++;
        }
    }
    if (n >= s->policy.max) {
        return -1;
    }
    int64_t wait = s->policy.backoff != NULL ? s->policy.backoff(s->policy.backoff_ctx, n + 1u, now - first) : 0;
    if (wait < 0) {
        return -1;
    }
    /* Recent: what is still in the window, and now. */
    uint32_t k = 0u;
    for (uint32_t i = 0; i < s->npast; i++) {
        uint64_t t = s->past[i];
        if (t + period > now && t <= now) {
            s->past[k++] = t;
        }
    }
    s->past[k++] = now;
    s->npast = k;
    return wait;
}

static bool start_child(SupState *s, Entry *e) {
    ErgoActor *t = e->start(e->env);
    if (t == NULL) {
        return false;
    }
    e->target = t;
    e->running = true;
    e->awaiting = false;
    attach(s, t, e->seq, e->gen);
    return true;
}

static uint32_t execute_restarts(SupState *s, uint64_t now) {
    for (uint32_t i = 0; i < s->n; i++) {
        Entry *e = &s->e[i];
        if (e->awaiting && e->due <= now) {
            e->gen = ++s->next_gen;
            e->restarts++;
            if (!start_child(s, e)) {
                return ERGO_STEP_DEFECTED;
            }
        }
    }
    return rearm(s);
}

static bool restarted(uint32_t strategy, uint32_t idx, uint32_t k) {
    switch (strategy) {
    case ERGO_REST_FOR_ONE:
        return k >= idx;
    case ERGO_ALL_FOR_ONE:
        return true;
    default:
        return k == idx;
    }
}

/* prepareStrategyRestart: the crashed child and the others its strategy
   restarts wait for due; those others are stopped, last started first,
   and a Temporary one among them is dropped. */
static void prepare(SupState *s, uint32_t idx, uint64_t due) {
    Entry *e = &s->e[idx];
    e->gen = ++s->next_gen;
    forget(e);
    e->running = false;
    e->awaiting = true;
    e->due = due;
    for (uint32_t k = s->n; k-- > 0u;) {
        if (k == idx || !restarted(s->policy.strategy, idx, k)) {
            continue;
        }
        Entry *c = &s->e[k];
        c->gen = ++s->next_gen;
        bool was = c->running;
        c->running = false;
        c->awaiting = c->restart != ERGO_TEMPORARY;
        c->due = due;
        if (was) {
            stop_peer(c);
        }
        forget(c);
    }
    uint32_t j = 0u;
    for (uint32_t k = 0; k < s->n; k++) {
        if (k != idx && restarted(s->policy.strategy, idx, k) && s->e[k].restart == ERGO_TEMPORARY) {
            continue;
        }
        s->e[j++] = s->e[k];
    }
    s->n = j;
}

static void stop_others_reverse(SupState *s, int skip) {
    for (uint32_t i = s->n; i-- > 0u;) {
        if ((int)i != skip && s->e[i].running) {
            stop_peer(&s->e[i]);
        }
    }
}

static uint32_t handle_exit(SupState *s, SupMsg *m, void **out) {
    int i = find(s, m->seq);
    if (i < 0) {
        return ERGO_STEP_CONTINUE;
    }
    Entry *e = &s->e[i];
    if (!e->running || e->gen != m->gen) {
        return ERGO_STEP_CONTINUE;
    }
    bool again = e->restart == ERGO_PERMANENT || (e->restart == ERGO_TRANSIENT && m->abnormal != 0u);
    if (!again) {
        remove_at(s, (uint32_t)i);
        return rearm(s);
    }
    uint64_t now = elapsed(s);
    int64_t wait = next_restart(s, now);
    if (wait < 0) {
        e->gen = s->next_gen + 1u;
        e->running = false;
        e->awaiting = false;
        forget(e);
        stop_others_reverse(s, i);
        *out = (void *)(uintptr_t)ERGO_SUP_GAVE_UP;
        return ERGO_STEP_FAILED;
    }
    prepare(s, (uint32_t)i, now + (uint64_t)wait);
    if (wait == 0) {
        return execute_restarts(s, now);
    }
    return rearm(s);
}

static uint32_t sup_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    SupState *s = (SupState *)(uintptr_t)state[0];
    SupMsg *m = (SupMsg *)msg;
    uint32_t r = ERGO_STEP_CONTINUE;
    switch (m->kind) {
    case M_ADD: {
        if (s->n == s->cap) {
            s->cap = s->cap == 0u ? 8u : s->cap * 2u;
            s->e = (Entry *)ergo_os_realloc(s->e, s->cap * sizeof(Entry));
            if (s->e == NULL) {
                ergo_os_abort();
            }
        }
        Entry *e = &s->e[s->n];
        memset(e, 0, sizeof *e);
        e->seq = ++s->next_seq;
        e->gen = ++s->next_gen;
        e->name = m->name;
        e->start = m->start;
        e->env = m->env;
        e->restart = m->restart;
        if (!start_child(s, e)) {
            return ERGO_STEP_DEFECTED;
        }
        s->n++;
        m->seq = e->seq;
        r = rearm(s);
        break;
    }
    case M_STOP: {
        int i = find(s, m->seq);
        if (i >= 0) {
            if (s->e[i].running) {
                s->next_gen++;
                stop_peer(&s->e[i]);
            }
            remove_at(s, (uint32_t)i);
        }
        r = rearm(s);
        break;
    }
    case M_EXITED:
        r = handle_exit(s, m, out);
        sup_drop(m);
        return r;
    case M_TICK:
        return execute_restarts(s, elapsed(s));
    case M_CHILDREN:
        m->n = s->n;
        for (uint32_t i = 0; i < s->n && i < m->cap; i++) {
            m->ids[i] = s->e[i].seq;
        }
        break;
    case M_RESTARTS: {
        int i = find(s, m->seq);
        m->n = i >= 0 ? s->e[i].restarts : 0u;
        break;
    }
    default:
        stop_others_reverse(s, -1);
        return ERGO_STEP_FINISHED;
    }
    return r;
}

static const ErgoActorSpec sup_spec = {
    .step = sup_step,
    .drop = sup_drop,
    .capacity = 1024u,
    .after = sup_after,
};

ErgoSup *ergo_sup_start(const ErgoSupPolicy *policy) {
    ErgoSup *sup = (ErgoSup *)ergo_os_calloc(1u, sizeof *sup);
    SupState *s = (SupState *)ergo_os_calloc(1u, sizeof *s);
    if (sup == NULL || s == NULL) {
        ergo_os_abort();
    }
    s->policy = *policy;
    s->origin = ergo_now();
    s->past = (uint64_t *)ergo_os_calloc((size_t)policy->max + 1u, sizeof(uint64_t));
    if (s->past == NULL) {
        ergo_os_abort();
    }
    sup->st = s;
    sup->a = ergo_actor_spawn(&sup_spec, (uint64_t)(uintptr_t)s, 0u);
    s->self = sup->a;
    return sup;
}

ErgoActor *ergo_sup_actor(ErgoSup *s) {
    return s->a;
}

uint32_t ergo_sup_add(ErgoSup *s, const char *name, uint32_t restart, ErgoChildStart start, void *env, uint64_t *id) {
    SupMsg m = {.kind = M_ADD, .name = name, .restart = restart, .start = start, .env = env};
    uint32_t r = ergo_actor_ask(s->a, &m, NULL);
    if (r == ERGO_SEND_OK && id != NULL) {
        *id = m.seq;
    }
    return r;
}

uint32_t ergo_sup_stop_child(ErgoSup *s, uint64_t id) {
    SupMsg m = {.kind = M_STOP, .seq = id};
    return ergo_actor_ask(s->a, &m, NULL);
}

uint32_t ergo_sup_children(ErgoSup *s, uint64_t *ids, uint32_t cap) {
    SupMsg m = {.kind = M_CHILDREN, .ids = ids, .cap = cap};
    if (ergo_actor_ask(s->a, &m, NULL) != ERGO_SEND_OK) {
        return 0u;
    }
    return m.n;
}

uint32_t ergo_sup_restarts_of(ErgoSup *s, uint64_t id) {
    SupMsg m = {.kind = M_RESTARTS, .seq = id};
    if (ergo_actor_ask(s->a, &m, NULL) != ERGO_SEND_OK) {
        return 0u;
    }
    return m.n;
}

uint32_t ergo_sup_shutdown(ErgoSup *s) {
    if (ergo_actor_exit_of(s->a, NULL, NULL) == ERGO_EXIT_NONE) {
        SupMsg m = {.kind = M_SHUTDOWN};
        (void)ergo_actor_ask(s->a, &m, NULL);
    }
    ergo_actor_stop(s->a);
    uint32_t k = ergo_actor_wait(s->a, NULL);
    if (k == ERGO_EXIT_FAILED) {
        return ERGO_SUP_GAVE_UP;
    }
    return k == ERGO_EXIT_DEFECTED ? ERGO_EXIT_DEFECTED : 0u;
}

/* Stops the supervisor if it still runs (its children stay as they are, as
   a Stop leaves them), then frees it. */
void ergo_sup_release(ErgoSup *s) {
    ergo_actor_stop(s->a);
    (void)ergo_actor_wait(s->a, NULL);
    SupState *st = s->st;
    for (uint32_t i = 0; i < st->n; i++) {
        forget(&st->e[i]);
    }
    ergo_os_free(st->e);
    ergo_os_free(st->past);
    ergo_os_free(st);
    ergo_actor_release(s->a);
    ergo_os_free(s);
}
