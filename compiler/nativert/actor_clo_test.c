/* The closure form's laws (actor_clo.c; make test-actor, test-actor-asan
   and test-actor-tsan run them): an actor whose machine is a closure cell
   built by hand as compiler/nb2/emit lays it out (ergo_ref_test.c's form),
   over words that are boxes. Every box holds a probe, a handle cell whose
   drop counts it: probe_live is the words (and the environment's capture)
   alive, so a word dropped twice is a use after free under ASan and one
   never dropped keeps probe_live above 0. Each law prints its counted line
   once it holds. */

#include <stdatomic.h>
#include <stdio.h>
#include <string.h>

#include "actor.h"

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
enum { OP_REJECT = 1000, OP_FAIL = 1001, OP_DONE = 1002, OP_SAME = 1003, OP_TELL = 1004 };

static int64_t step_entry(void *clo, const void *arg, void *out) {
    (void)clo;
    ErgoActorTurn t = *(const ErgoActorTurn *)arg;
    int64_t s = num(t.state);
    int64_t m = num(t.msg);
    ergo_actor_box_drop(t.msg);
    ErgoActorTurnOut *r = (ErgoActorTurnOut *)out;
    switch (m) {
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

static bool commits_held, ask_held, reject_held, failed_held, drops_held, read_held;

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
    const Law laws[] = {
        {commits_main, &commits_held, "closure_form_step_commits_the_next_state"},
        {ask_main, &ask_held, "closure_form_ask_gets_the_steps_output"},
        {reject_main, &reject_held, "closure_form_reject_keeps_the_state"},
        {failed_main, &failed_held, "closure_form_failed_step_ends_failed_with_its_failure"},
        {drops_main, &drops_held, "closure_form_drops_state_message_and_output_once"},
        {read_main, &read_held, "closure_form_state_read_is_owned"},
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
    if (atomic_load(&clo_failures) != 0) {
        fprintf(stderr, "actor_clo_test: %d check(s) failed\n", atomic_load(&clo_failures));
        return 1;
    }
    return 0;
}
