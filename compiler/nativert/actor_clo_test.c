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
enum { OP_REJECT = 1000, OP_FAIL = 1001, OP_DONE = 1002, OP_SAME = 1003, OP_TELL = 1004, OP_REFUSE = 1005, OP_KIND = 1006 };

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
