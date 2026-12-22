/* The closure form's laws (actor_clo.c; make test-actor, test-actor-asan
   and test-actor-tsan run them): an actor whose machine is a closure cell
   built by hand as compiler/nb2/emit lays it out (ergo_ref_test.c's form),
   over words that are boxes. Every box holds a probe, a handle cell whose
   drop counts it: probe_live is the words (and the environment's capture)
   alive, so a word dropped twice is a use after free under ASan and one
   never dropped keeps probe_live above 0. Each law prints its counted line
   once it holds. */

#include <stdatomic.h>
#include <stddef.h>
#include <stdio.h>
#include <string.h>
#include <sys/wait.h>
#include <unistd.h>

#include "actor.h"

ErgoStr ergo_host_text(const uint8_t *p, int64_t n);

static _Atomic int clo_failures;

#define CHECK(cond)                                                                                  \
    do {                                                                                             \
        if (!(cond)) {                                                                               \
            fprintf(stderr, "actor_clo_test: %s:%d: check failed: %s\n", __FILE__, __LINE__, #cond); \
            atomic_fetch_add(&clo_failures, 1);                                                      \
        }                                                                                            \
    } while (0)

/* ---- probes and words ---- */

static _Atomic int probe_live;

typedef struct Probe {
    ErgoDropFn drop;
} Probe;

static void probe_free(void *payload) {
    (void)payload;
    atomic_fetch_sub(&probe_live, 1);
}

static void *probe_new(void) {
    /* Shared: the actor drops it on its own fiber. */
    Probe *p = (Probe *)ergo_rc_alloc(sizeof(Probe), 0u, ERGO_RC_FLAG_SHARED);
    p->drop = probe_free;
    atomic_fetch_add(&probe_live, 1);
    return p;
}

/* A word's value: its probe and a number. */
typedef struct Val {
    void *probe;
    int64_t n;
} Val;

static const ErgoTypeRef val_refs[1] = {{0u, ERGO_REF_HANDLE, NULL}};
static const ErgoTypeDesc val_desc = {9001u, 16u, 8u, 1u, 0u, val_refs, NULL, NULL, NULL};

static void *word(int64_t n) {
    Val v = {probe_new(), n};
    return ergo_actor_box_new(&val_desc, &v);
}

static int64_t num(void *w) {
    return ((Val *)ergo_actor_box_value(w))->n;
}

/* ---- the step closure ---- */

/* A message's number says what the step decides: below 1000 a Stay that
   adds it; the others below. */
enum { OP_REJECT = 1000, OP_FAIL = 1001, OP_DONE = 1002, OP_SAME = 1003, OP_TELL = 1004, OP_REFUSE = 1005, OP_KIND = 1006, OP_GATE = 1007, OP_LATE = 1008 };

/* The text of OP_REFUSE's refusal (kind 7). */
#define REFUSAL "a drawn refusal"

/* Whether box is a string box of the text want. */
static bool text_is(void *box, const char *want) {
    if (box == NULL || *(const ErgoTypeDesc **)box != &ergo_desc_string) {
        return false;
    }
    const ErgoStr *s = (const ErgoStr *)ergo_actor_box_value(box);
    return s->len == (int64_t)strlen(want) && memcmp(s->ptr, want, (size_t)s->len) == 0;
}

/* What the actor's end did, in order: L and the state for the end probe,
   the action's letter for an OnEnd action; bad when it was seen ended or
   its queue dropped before that. */
static char end_log[64];
static _Atomic int end_len, end_bad, late_live, gate_open;
static void *end_handle;

static void end_note(char c) {
    int i = atomic_fetch_add(&end_len, 1);
    if (i < (int)sizeof end_log - 1) {
        end_log[i] = c;
    }
    if (end_handle != NULL && (ergo_actor_clo_ended(end_handle) || atomic_load(&late_live) != atomic_load(&gate_open))) {
        atomic_fetch_add(&end_bad, 1);
    }
}

static int64_t step_entry(void *clo, const void *arg, void *out) {
    (void)clo;
    ErgoActorTurn t = *(const ErgoActorTurn *)arg;
    int64_t s = num(t.state);
    if (t.msg == NULL) {
        /* The end probe. */
        ergo_actor_box_drop(t.state);
        end_note('L');
        end_note((char)('0' + s % 10));
        *(ErgoActorTurnOut *)out = (ErgoActorTurnOut){3, NULL, NULL};
        return 0;
    }
    int64_t m = num(t.msg);
    ergo_actor_box_drop(t.msg);
    ErgoActorTurnOut *r = (ErgoActorTurnOut *)out;
    switch (m) {
    case OP_GATE:
        /* Holds the runner until the test queued what follows. */
        while (atomic_load(&gate_open) == 0) {
            ergo_yield();
        }
        *r = (ErgoActorTurnOut){1, t.state, NULL};
        return 0;
    case OP_REJECT:
        /* A different word as next: the form must not commit it. */
        ergo_actor_box_drop(t.state);
        *r = (ErgoActorTurnOut){4, word(999), word(s)};
        return 0;
    case OP_FAIL:
        ergo_actor_box_drop(t.state);
        *(void **)out = word(-s);
        return 1;
    case OP_DONE:
        ergo_actor_box_drop(t.state);
        *r = (ErgoActorTurnOut){5, NULL, word(s)};
        return 0;
    case OP_SAME:
        /* The state itself, the turn's reference. */
        *r = (ErgoActorTurnOut){1, t.state, NULL};
        return 0;
    case OP_TELL:
        ergo_actor_box_drop(t.state);
        *r = (ErgoActorTurnOut){6, word(s + 1), word(s + 1)};
        return 0;
    case OP_REFUSE: {
        /* A refusal: its text's box; a next word, which is dropped. */
        ergo_actor_box_drop(t.state);
        ErgoStr txt = ergo_host_text((const uint8_t *)REFUSAL, (int64_t)(sizeof(REFUSAL) - 1u));
        *r = (ErgoActorTurnOut){7, word(s + 1), ergo_actor_box_new(&ergo_desc_string, &txt)};
        return 0;
    }
    case OP_KIND:
        /* No kind of std actor's. */
        ergo_actor_box_drop(t.state);
        *r = (ErgoActorTurnOut){9, word(s), word(s)};
        return 0;
    default:
        ergo_actor_box_drop(t.state);
        *r = (ErgoActorTurnOut){1, word(s + m), word(s + m)};
        return 0;
    }
}

/* The closure cell: thunk, boxed entry, captures' descriptor, then one
   capture, a probe: the environment's drop frees it. */
typedef struct Clo {
    void *thunk;
    void *boxed;
    const ErgoTypeDesc *desc;
    void *probe;
} Clo;

static const ErgoTypeRef cap_refs[1] = {{0u, ERGO_REF_HANDLE, NULL}};
static const ErgoTypeDesc cap_desc = {9002u, 8u, 8u, 1u, 0u, cap_refs, NULL, NULL, NULL};

static void *env_probe;

static void *step_clo(void) {
    Clo *c = (Clo *)ergo_rc_alloc(sizeof(Clo), 0u, ERGO_RC_FLAG_SHARED);
    c->thunk = NULL;
    c->boxed = (void *)step_entry;
    c->desc = &cap_desc;
    c->probe = probe_new();
    env_probe = c->probe;
    return c;
}

static void *start(int64_t s0, uint32_t capacity) {
    return ergo_actor_clo_start(step_clo(), word(s0), capacity);
}

static int64_t state_of(void *h) {
    void *s = NULL;
    CHECK(ergo_actor_clo_state(h, &s) == ERGO_SEND_OK);
    int64_t n = s != NULL ? num(s) : -12345;
    ergo_actor_box_drop(s);
    return n;
}

static void stop_and_drop(void *h) {
    void *f = NULL;
    (void)ergo_actor_clo_stop(h, &f);
    ergo_actor_box_drop(f);
    ergo_handle_drop(h);
}

/* ---- the laws ---- */

static bool commits_held, ask_held, reject_held, failed_held, drops_held, read_held, kind_held, spec_held;

static void commits_main(void *arg) {
    (void)arg;
    void *h = start(10, 4u);
    CHECK(ergo_actor_clo_send(h, word(5)) == ERGO_SEND_OK);
    bool ok = state_of(h) == 15;
    /* The same box as next, and a Tell. */
    CHECK(ergo_actor_clo_send(h, word(OP_SAME)) == ERGO_SEND_OK);
    ok = ok && state_of(h) == 15;
    CHECK(ergo_actor_clo_send(h, word(OP_TELL)) == ERGO_SEND_OK);
    ok = ok && state_of(h) == 16;
    stop_and_drop(h);
    commits_held = ok;
}

static void ask_main(void *arg) {
    (void)arg;
    void *h = start(10, 0u);
    void *a = NULL;
    bool ok = ergo_actor_clo_ask(h, word(3), &a) == ERGO_SEND_OK && a != NULL && num(a) == 13;
    ergo_actor_box_drop(a);
    ok = ok && state_of(h) == 13;
    stop_and_drop(h);
    ask_held = ok;
}

static void reject_main(void *arg) {
    (void)arg;
    void *h = start(10, 4u);
    CHECK(ergo_actor_clo_send(h, word(1)) == ERGO_SEND_OK);
    void *a = NULL;
    bool ok = ergo_actor_clo_ask(h, word(OP_REJECT), &a) == ERGO_SEND_OK && a != NULL && num(a) == 11;
    ergo_actor_box_drop(a);
    ok = ok && state_of(h) == 11;
    stop_and_drop(h);
    reject_held = ok;
}

static void failed_main(void *arg) {
    (void)arg;
    void *h = start(7, 4u);
    /* An Ask's failed step is the asker's, and the actor goes on. */
    void *a = NULL;
    bool ok = ergo_actor_clo_ask(h, word(OP_FAIL), &a) == ERGO_SEND_FAILED && a != NULL && num(a) == -7;
    ergo_actor_box_drop(a);
    /* A Send's ends the actor Failed with the failure as its value. */
    CHECK(ergo_actor_clo_send(h, word(OP_FAIL)) == ERGO_SEND_OK);
    void *v = NULL;
    ok = ok && ergo_actor_wait(ergo_actor_clo_actor(h), &v) == ERGO_EXIT_FAILED && v != NULL && num(v) == -7;
    void *f = NULL;
    ok = ok && ergo_actor_clo_stop(h, &f) == ERGO_SEND_FAILED && f == v;
    ergo_actor_box_drop(f);
    ok = ok && ergo_actor_clo_send(h, word(1)) == ERGO_SEND_STOPPED;
    ergo_handle_drop(h);
    failed_held = ok;
}

static void drops_main(void *arg) {
    (void)arg;
    bool ok = true;
    /* The handle released after the end: a Send's unclaimed output, a
       finishing Ask's answer and the messages queued behind the Done. */
    void *h = start(1, 8u);
    CHECK(ergo_actor_clo_send(h, word(2)) == ERGO_SEND_OK);
    void *a = NULL;
    ok = ok && ergo_actor_clo_ask(h, word(OP_DONE), &a) == ERGO_SEND_OK && a != NULL && num(a) == 3;
    ergo_actor_box_drop(a);
    ok = ok && ergo_actor_clo_send(h, word(4)) == ERGO_SEND_STOPPED;
    void *f = NULL;
    ok = ok && ergo_actor_clo_stop(h, &f) == ERGO_SEND_OK && f == NULL;
    ergo_handle_drop(h);
    /* The handle released before the end: the environment outlives it,
       and the messages a Stop overtakes are dropped. */
    h = start(1, 8u);
    void *probe = env_probe;
    ErgoActor *raw = ergo_actor_clo_actor(h);
    ergo_actor_retain(raw);
    for (int i = 0; i < 3; i++) {
        CHECK(ergo_actor_clo_send(h, word(1)) == ERGO_SEND_OK);
    }
    ergo_handle_drop(h);
    ok = ok && ergo_rc_count(probe) == 1u;
    ergo_actor_stop(raw);
    (void)ergo_actor_wait(raw, NULL);
    ergo_actor_release(raw);
    /* run() counts the words left once the scheduler has ended. */
    drops_held = ok;
}

static void read_main(void *arg) {
    (void)arg;
    void *h = start(10, 4u);
    void *s = NULL;
    bool ok = ergo_actor_clo_state(h, &s) == ERGO_SEND_OK && s != NULL;
    CHECK(ergo_actor_clo_send(h, word(1)) == ERGO_SEND_OK);
    CHECK(ergo_actor_clo_send(h, word(1)) == ERGO_SEND_OK);
    ok = ok && state_of(h) == 12;
    /* The read outlives the two commits that replaced it: it is the
       reader's only reference. */
    ok = ok && s != NULL && num(s) == 10 && ergo_rc_count(s) == 1u;
    ergo_actor_box_drop(s);
    stop_and_drop(h);
    read_held = ok;
}

/* An answer of no kind of std actor's ends the actor Defected with the
   box of its kind's text as the value: never a silent defect. */
static void kind_main(void *arg) {
    (void)arg;
    void *h = start(10, 4u);
    CHECK(ergo_actor_clo_send(h, word(OP_KIND)) == ERGO_SEND_OK);
    void *v = NULL;
    uint32_t k = ergo_actor_wait(ergo_actor_clo_actor(h), &v);
    bool ok = k == ERGO_EXIT_DEFECTED && text_is(v, "actor: the turn answered kind 9");
    stop_and_drop(h);
    kind_held = ok;
}

/* An actor of a capacity no law used (its spec made here) started, sent
   to and stopped: main counts the program's live blocks around it. */
static void spec_main(void *arg) {
    (void)arg;
    void *h = start(10, 7u);
    CHECK(ergo_actor_clo_send(h, word(1)) == ERGO_SEND_OK);
    bool ok = state_of(h) == 11;
    stop_and_drop(h);
    spec_held = ok;
}

/* ---- a refusal ends the run (in a child process: it exits) ---- */

static void refusal_main(void *arg) {
    (void)arg;
    void *h = start(10, 4u);
    CHECK(ergo_actor_clo_send(h, word(OP_REFUSE)) == ERGO_SEND_OK);
    /* Not a Stop, which could end the actor before its step: the end. */
    void *v = NULL;
    (void)ergo_actor_wait(ergo_actor_clo_actor(h), &v);
    stop_and_drop(h);
}

/* ---- the end (testdata/tla/ActorCloEnd.tla) ---- */

static bool ends_held, crash_held, onend_held, exit_held, changes_held, stream_held, stopped_held;

/* A message that counts itself while it is queued. */
static void late_free(void *payload) {
    atomic_fetch_sub(&late_live, 1);
    probe_free(payload);
}

static void *late(void) {
    Probe *p = (Probe *)ergo_rc_alloc(sizeof(Probe), 0u, ERGO_RC_FLAG_SHARED);
    p->drop = late_free;
    atomic_fetch_add(&probe_live, 1);
    atomic_fetch_add(&late_live, 1);
    Val v = {p, OP_LATE};
    return ergo_actor_box_new(&val_desc, &v);
}

static int64_t act_a(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    end_note('a');
    return 0;
}

static int64_t act_b(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    end_note('b');
    return 0;
}

static void *act_clo(void *boxed) {
    Clo *c = (Clo *)ergo_rc_alloc(sizeof(Clo), 0u, ERGO_RC_FLAG_SHARED);
    c->thunk = NULL;
    c->boxed = boxed;
    c->desc = &cap_desc;
    c->probe = probe_new();
    return c;
}

/* An action that adds another: refused, the end took its actions. */
static _Atomic uint32_t nested_status;

static int64_t act_nested(void *clo, const void *arg, void *out) {
    (void)clo;
    (void)arg;
    (void)out;
    atomic_store(&nested_status, ergo_actor_clo_onend(end_handle, act_clo((void *)act_b)));
    end_note('n');
    return 0;
}

static void end_reset(void) {
    memset(end_log, 0, sizeof end_log);
    atomic_store(&end_len, 0);
    atomic_store(&end_bad, 0);
    atomic_store(&late_live, 0);
    atomic_store(&gate_open, 0);
    end_handle = NULL;
}

/* Every way an actor ends (a Done, a Send's failed step, a defect, a Stop,
   a drained queue) runs the end probe with the last committed state, then
   the actions in order, each once, before what is queued behind is dropped
   and before the end is seen. */
static void ends_main(void *arg) {
    (void)arg;
    static const struct {
        int64_t op;
        int64_t kind;
        const char *log;
    } ends[] = {{OP_DONE, 0, "L5ab"}, {OP_FAIL, 2, "L5ab"}, {OP_KIND, 3, "L5ab"}, {0, 1, "L5ab"}, {-1, 1, "L5ab"}};
    bool ok = true;
    for (size_t i = 0; i < sizeof ends / sizeof ends[0]; i++) {
        end_reset();
        void *h = start(2, 8u);
        end_handle = h;
        ok = ok && ergo_actor_clo_onend(h, act_clo((void *)act_a)) == ERGO_SEND_OK;
        ok = ok && ergo_actor_clo_onend(h, act_clo((void *)act_b)) == ERGO_SEND_OK;
        ok = ok && ergo_actor_clo_send(h, word(3)) == ERGO_SEND_OK;
        void *f = NULL;
        if (ends[i].op > 0) {
            ok = ok && ergo_actor_clo_send(h, word(OP_GATE)) == ERGO_SEND_OK;
            ok = ok && ergo_actor_clo_send(h, word(ends[i].op)) == ERGO_SEND_OK;
            ok = ok && ergo_actor_clo_send(h, late()) == ERGO_SEND_OK;
            atomic_store(&gate_open, 1);
        } else {
            ok = ok && state_of(h) == 5;
            (void)(ends[i].op == 0 ? ergo_actor_clo_stop(h, &f) : ergo_actor_clo_drain(h, &f));
            /* The caller's return is after the last action. */
            ok = ok && atomic_load(&end_len) == 4;
        }
        ok = ok && ergo_actor_clo_exit(h) == ends[i].kind && ergo_actor_clo_ended(h);
        ok = ok && strcmp(end_log, ends[i].log) == 0 && atomic_load(&end_bad) == 0 && atomic_load(&late_live) == 0;
        if (!ok) {
            fprintf(stderr, "actor_clo_test: end %zu: log \"%s\" bad %d late %d\n", i, end_log, atomic_load(&end_bad), atomic_load(&late_live));
        }
        ergo_actor_box_drop(f);
        end_handle = NULL;
        ergo_handle_drop(h);
        if (!ok) {
            break;
        }
    }
    ends_held = ok;
}

/* The hooks of a supervised actor (no closure form makes one yet): each
   crash leaves its entry once, with its state, and a restart that fails, or
   an actor stopped after it, leaves no entry twice. */
static char crash_log[64];
static size_t crash_len;
static int crash_fresh_bad;

static uint32_t crash_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    (void)out;
    uint64_t m = (uint64_t)(uintptr_t)msg;
    if (m == 9u) {
        return ERGO_STEP_DEFECTED;
    }
    state[0] += m;
    return ERGO_STEP_CONTINUE;
}

static void crash_note(char c, uint64_t s) {
    if (crash_len + 2u < sizeof crash_log) {
        crash_log[crash_len++] = c;
        crash_log[crash_len++] = (char)('0' + (int)(s % 10u));
    }
}

static void crash_leave(ErgoActor *self, const uint64_t state[2]) {
    (void)self;
    crash_note('L', state[0]);
}

static void crash_ending(ErgoActor *self, const uint64_t state[2]) {
    (void)self;
    crash_note('E', state[0]);
}

static uint32_t crash_fresh(ErgoActor *self, uint64_t state[2]) {
    (void)self;
    state[0] = 6u;
    return crash_fresh_bad != 0 ? ERGO_STEP_DEFECTED : 0u;
}

static int64_t crash_decide(void *ctx, ErgoActor *self) {
    (void)self;
    int *left = (int *)ctx;
    return (*left)-- > 0 ? 0 : -1;
}

static bool crash_run(int fresh_bad, int restarts, bool twice, const char *want) {
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = crash_step, .capacity = 8u, .fresh = crash_fresh, .decide = crash_decide, .leave = crash_leave, .ending = crash_ending};
    memset(crash_log, 0, sizeof crash_log);
    crash_len = 0;
    crash_fresh_bad = fresh_bad;
    ErgoActor *a = ergo_actor_supervise(&spec, 1u, 0u, &restarts);
    CHECK(ergo_actor_send(a, (void *)2) == ERGO_SEND_OK);
    CHECK(ergo_actor_send(a, (void *)9) == ERGO_SEND_OK);
    uint64_t w[2];
    while (fresh_bad == 0 && ergo_actor_restarts(a) == 0u) {
        ergo_yield();
    }
    if (fresh_bad == 0) {
        if (twice) {
            CHECK(ergo_actor_send(a, (void *)9) == ERGO_SEND_OK);
        } else {
            (void)ergo_actor_live_state(a, w);
            ergo_actor_stop(a);
        }
    }
    (void)ergo_actor_wait(a, NULL);
    ergo_actor_release(a);
    bool ok = strcmp(crash_log, want) == 0;
    if (!ok) {
        fprintf(stderr, "actor_clo_test: crash: log \"%s\", want \"%s\"\n", crash_log, want);
    }
    return ok;
}

static void crash_main(void *arg) {
    (void)arg;
    /* A crash, the fresh entry, a Stop. */
    bool ok = crash_run(0, 1, false, "L3L6E6");
    /* A crash, the fresh entry, a crash decide gives up on. */
    ok = crash_run(0, 1, true, "L3L6E6") && ok;
    /* A crash whose fresh fails: no entry opened after the one left. */
    ok = crash_run(1, 1, false, "L3E6") && ok;
    crash_held = ok;
}

/* An OnEnd from an action or after the end is Stopped, its closure
   dropped, and never runs. */
static void onend_main(void *arg) {
    (void)arg;
    end_reset();
    atomic_store(&nested_status, 99u);
    void *h = start(4, 0u);
    end_handle = h;
    bool ok = ergo_actor_clo_onend(h, act_clo((void *)act_nested)) == ERGO_SEND_OK;
    ok = ok && ergo_actor_clo_onend(h, act_clo((void *)act_a)) == ERGO_SEND_OK;
    void *f = NULL;
    ok = ok && ergo_actor_clo_stop(h, &f) == ERGO_SEND_OK;
    ok = ok && atomic_load(&nested_status) == ERGO_SEND_STOPPED;
    ok = ok && ergo_actor_clo_onend(h, act_clo((void *)act_b)) == ERGO_SEND_STOPPED;
    ok = ok && strcmp(end_log, "L4na") == 0;
    end_handle = NULL;
    ergo_handle_drop(h);
    onend_held = ok;
}

/* The exit is one record: each reader gets its own copy, any number of
   times. */
static void exit_main(void *arg) {
    (void)arg;
    bool ok = true;
    void *h = start(3, 4u);
    ok = ok && !ergo_actor_clo_ended(h);
    CHECK(ergo_actor_clo_send(h, word(OP_DONE)) == ERGO_SEND_OK);
    for (int i = 0; i < 2; i++) {
        Val v = {NULL, 0};
        ok = ok && ergo_actor_clo_exit(h) == 0 && ergo_actor_clo_ended(h);
        ergo_actor_clo_final(&v, h, sizeof v);
        ok = ok && v.n == 3 && v.probe != NULL && ergo_actor_clo_failure(h) == NULL;
        ergo_handle_drop(v.probe);
    }
    stop_and_drop(h);
    h = start(7, 4u);
    CHECK(ergo_actor_clo_send(h, word(OP_FAIL)) == ERGO_SEND_OK);
    for (int i = 0; i < 2; i++) {
        ok = ok && ergo_actor_clo_exit(h) == 2;
        void *f = ergo_actor_clo_failure(h);
        ok = ok && f != NULL && num(f) == -7;
        ergo_actor_box_drop(f);
        Val v = {h, 1};
        ergo_actor_clo_final(&v, h, sizeof v);
        ok = ok && v.probe == NULL && v.n == 0;
    }
    stop_and_drop(h);
    h = start(7, 4u);
    CHECK(ergo_actor_clo_send(h, word(OP_KIND)) == ERGO_SEND_OK);
    static const char why[] = "actor: the turn answered kind 9";
    ok = ok && ergo_actor_clo_exit(h) == 3;
    ErgoStr s;
    ergo_actor_clo_defect_text(&s, h);
    ok = ok && s.len == (int64_t)strlen(why) && memcmp(s.ptr, why, strlen(why)) == 0;
    ergo_desc_drop(&ergo_desc_string, &s);
    void *d = ergo_actor_clo_defect(h);
    s = ergo_defect_text(d);
    ok = ok && s.len == (int64_t)strlen(why) && memcmp(s.ptr, why, strlen(why)) == 0;
    ergo_desc_drop(&ergo_desc_string, &s);
    ergo_handle_drop(d);
    stop_and_drop(h);
    exit_held = ok;
}

/* ---- Changes ---- */

/* changes_next's out: the status, the state, the count missed. */
typedef struct Next {
    int64_t over;
    Val s;
    int64_t missed;
} Next;

/* The next state's number (-1 at the end), its value dropped. */
static int64_t next_of(void *h, void *r, int64_t *missed) {
    Next x;
    memset(&x, 0xff, sizeof x);
    ergo_actor_clo_changes_next(&x, h, r, offsetof(Next, s), sizeof x.s, offsetof(Next, missed));
    *missed = x.missed;
    if (x.over != 0) {
        CHECK(x.over == 1 && x.s.probe == NULL && x.s.n == 0 && x.missed == 0);
        return -1;
    }
    ergo_handle_drop(x.s.probe);
    return x.s.n;
}

typedef struct Shown {
    Val s;
    int64_t version;
} Shown;

static bool shows(void *h, int64_t n, int64_t version) {
    Shown x;
    ergo_actor_clo_shown(&x, h, offsetof(Shown, version));
    bool ok = x.s.n == n && x.version == version;
    ergo_handle_drop(x.s.probe);
    return ok;
}

/* A reader of room 2 against the list by hand: the state it opened with,
   each commit, the full reader's states dropped and counted, and what it
   holds at the end given before the end. */
static void changes_main(void *arg) {
    (void)arg;
    void *h = start(10, 8u);
    int64_t missed = 0;
    bool ok = shows(h, 10, 1);
    void *r = ergo_actor_clo_changes_open(h, 2);
    void *left_open = ergo_actor_clo_changes_open(h, 0);
    ok = ok && left_open != NULL && ergo_actor_clo_held(h) == 2;
    for (int64_t m = 1; m <= 3; m++) {
        CHECK(ergo_actor_clo_send(h, word(m)) == ERGO_SEND_OK);
    }
    /* No commit: neither the version nor a reader moves. */
    CHECK(ergo_actor_clo_send(h, word(OP_REJECT)) == ERGO_SEND_OK);
    ok = ok && state_of(h) == 16 && shows(h, 16, 4) && ergo_actor_clo_held(h) == 3;
    ok = ok && next_of(h, r, &missed) == 13 && missed == 2;
    ok = ok && next_of(h, r, &missed) == 16 && missed == 0;
    CHECK(ergo_actor_clo_send(h, word(OP_SAME)) == ERGO_SEND_OK);
    ok = ok && state_of(h) == 16 && shows(h, 16, 5);
    void *f = NULL;
    ok = ok && ergo_actor_clo_stop(h, &f) == ERGO_SEND_OK;
    ok = ok && next_of(h, r, &missed) == 16 && missed == 0;
    ok = ok && next_of(h, r, &missed) == -1 && next_of(h, r, &missed) == -1;
    ergo_actor_clo_changes_close(h, r);
    ok = ok && ergo_actor_clo_held(h) == 1 && shows(h, 16, 5);
    /* left_open's loop never closed it: it goes with the handle. */
    ergo_handle_drop(h);
    changes_held = ok;
}

enum { STREAM = 400 };

typedef struct Stream {
    void *h;
    int64_t seen, last;
    bool rising;
} Stream;

static void stream_reader(void *arg) {
    Stream *s = (Stream *)arg;
    void *r = ergo_actor_clo_changes_open(s->h, 8);
    s->rising = true;
    s->last = -1;
    for (;;) {
        int64_t missed = 0;
        int64_t n = next_of(s->h, r, &missed);
        if (n < 0) {
            break;
        }
        s->rising = s->rising && (s->last < 0 || n == s->last + missed + 1);
        s->seen += missed + 1;
        s->last = n;
    }
    ergo_actor_clo_changes_close(s->h, r);
}

/* A reader on its own fiber beside the runner: each state is one more than
   the last plus the count it missed, up to the last commit. */
static void stream_main(void *arg) {
    (void)arg;
    void *h = start(0, 4u);
    Stream s = {h, 0, 0, false};
    ErgoFiber *f = ergo_spawn(stream_reader, &s);
    for (int i = 0; i < STREAM; i++) {
        CHECK(ergo_actor_clo_send(h, word(1)) == ERGO_SEND_OK);
    }
    void *e = NULL;
    (void)ergo_actor_clo_drain(h, &e);
    (void)ergo_join(f);
    stream_held = s.rising && s.last == STREAM && s.seen <= STREAM + 1 && s.seen >= 1;
    ergo_handle_drop(h);
}

typedef struct Waits {
    void *h;
    _Atomic int at;
    int64_t got, kind;
} Waits;

static void stopped_reader(void *arg) {
    Waits *w = (Waits *)arg;
    int64_t missed = 0;
    void *r = ergo_actor_clo_changes_open(w->h, 1);
    w->got = next_of(w->h, r, &missed);
    atomic_store(&w->at, 1);
    w->got = w->got * 100 + next_of(w->h, r, &missed);
    ergo_actor_clo_changes_close(w->h, r);
}

static void stopped_waiter(void *arg) {
    Waits *w = (Waits *)arg;
    atomic_store(&w->at, 1);
    w->kind = ergo_actor_clo_exit(w->h);
}

/* A stop ends a reader's wait and an exit's, and the actor runs on. */
static void stopped_main(void *arg) {
    (void)arg;
    void *h = start(5, 4u);
    bool ok = true;
    ErgoFiberFn fns[2] = {stopped_reader, stopped_waiter};
    for (int i = 0; i < 2; i++) {
        Waits w;
        memset(&w, 0, sizeof w);
        w.h = h;
        ErgoFiber *f = ergo_spawn(fns[i], &w);
        while (atomic_load(&w.at) == 0) {
            ergo_yield();
        }
        ergo_fiber_stop(f);
        (void)ergo_join(f);
        ok = ok && (i == 0 ? w.got == 499 : w.kind == 1);
    }
    ok = ok && !ergo_actor_clo_ended(h) && state_of(h) == 5;
    stop_and_drop(h);
    stopped_held = ok;
}

static size_t read_all(int fd, char *buf, size_t cap) {
    size_t n = 0;
    while (n + 1u < cap) {
        ssize_t r = read(fd, buf + n, cap - 1u - n);
        if (r <= 0) {
            break;
        }
        n += (size_t)r;
    }
    buf[n] = 0;
    return n;
}

/* Kind 7 ends the actor Defected with the text's box as its value, and
   the end's notice then the run: "refused: <text>" on stderr and exit 1,
   as the interpreter tier's run ends (nb2run). The notice refuses only a
   Defected end and prints the record's value, so the text on stderr is
   the exit value's: a dropped text prints none, a kind 7 taken as a
   commit survives. */
static bool refusal_ends_the_run(void) {
    int err[2];
    if (pipe(err) != 0) {
        return false;
    }
    pid_t pid = fork();
    if (pid == 0) {
        close(err[0]);
        (void)dup2(err[1], 2);
        ErgoSchedConfig c;
        memset(&c, 0, sizeof c);
        c.workers = 1u;
        (void)ergo_sched_run(&c, refusal_main, NULL, NULL);
        _exit(0);
    }
    close(err[1]);
    char said[256];
    (void)read_all(err[0], said, sizeof said);
    close(err[0]);
    int st = -1;
    bool waited = pid > 0 && waitpid(pid, &st, 0) == pid;
    bool ok = waited && WIFEXITED(st) && WEXITSTATUS(st) == 1 && strcmp(said, "refused: " REFUSAL "\n") == 0;
    if (!ok) {
        fprintf(stderr, "actor_clo_test: refusal: status %d, stderr \"%s\"\n", st, said);
    }
    return ok;
}

static bool run(ErgoFiberFn f, uint32_t workers) {
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = workers;
    CHECK(ergo_sched_run(&c, f, NULL, NULL) == 0);
    bool none = atomic_load(&probe_live) == 0;
    CHECK(none);
    return none;
}

typedef struct Law {
    ErgoFiberFn fn;
    bool *held;
    const char *line;
} Law;

int main(void) {
    setvbuf(stdout, NULL, _IOLBF, 0);
    /* First, before any run: the child forks a process with no threads. */
    bool refused = refusal_ends_the_run();
    CHECK(refused);
    if (refused) {
        printf("closure_form_refusal_ends_the_actor_and_the_run=1\n");
    }
    const Law laws[] = {
        {commits_main, &commits_held, "closure_form_step_commits_the_next_state"},
        {ask_main, &ask_held, "closure_form_ask_gets_the_steps_output"},
        {reject_main, &reject_held, "closure_form_reject_keeps_the_state"},
        {failed_main, &failed_held, "closure_form_failed_step_ends_failed_with_its_failure"},
        {drops_main, &drops_held, "closure_form_drops_state_message_and_output_once"},
        {read_main, &read_held, "closure_form_state_read_is_owned"},
        {kind_main, &kind_held, "closure_form_unknown_kind_defects_with_its_text"},
        {ends_main, &ends_held, "closure_form_every_end_runs_the_probe_then_the_actions_first"},
        {crash_main, &crash_held, "actor_hooks_leave_each_entry_once_over_a_crash"},
        {onend_main, &onend_held, "closure_form_onend_is_stopped_once_the_end_took_its_actions"},
        {exit_main, &exit_held, "closure_form_exit_is_one_record"},
        {changes_main, &changes_held, "closure_form_changes_count_what_their_room_drops"},
        {stream_main, &stream_held, "closure_form_changes_give_every_commit_or_its_count"},
        {stopped_main, &stopped_held, "closure_form_a_stop_ends_a_wait"},
    };
    for (size_t i = 0; i < sizeof laws / sizeof laws[0]; i++) {
        /* On one worker, then on four. */
        bool ok = run(laws[i].fn, 1u) && *laws[i].held;
        *laws[i].held = false;
        ok = ok && run(laws[i].fn, 4u) && *laws[i].held;
        CHECK(ok);
        if (ok) {
            printf("%s=1\n", laws[i].line);
        }
    }
    /* The spec block is the runtime's (ergo_os_alloc): an actor started,
       sent to and stopped leaves no program block live. */
    uint64_t live0 = ergo_alloc_stats().live_blocks;
    bool spec_ok = run(spec_main, 1u) && spec_held;
    uint64_t live1 = ergo_alloc_stats().live_blocks;
    CHECK(spec_ok && live1 == live0);
    if (spec_ok && live1 == live0) {
        printf("closure_form_spec_block_is_the_runtimes=1\n");
    }
    if (atomic_load(&clo_failures) != 0) {
        fprintf(stderr, "actor_clo_test: %d check(s) failed\n", atomic_load(&clo_failures));
        return 1;
    }
    return 0;
}
