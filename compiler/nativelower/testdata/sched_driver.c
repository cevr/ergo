/* The freestanding scheduler's driver (NB-5A r7), linked with
   compiler/nativert's Freestanding and FreeScheduler objects by
   LinkProgram, no libc: nativelower emits no scheduler calls yet, so this
   C program stands for the lowered one. It prints one line a part, each
   with what it counted; the law compares the whole output. */
#include "actor.h"

/* sched_driver_scope.c's: a scope of two tasks, their values' sum (scope.h
   and actor.h name their exits alike, so it is a file of its own). */
uint64_t driver_scope(void);

static void out(const char *s) {
    uint64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    (void)ergo_sys_write(1, s, n);
}

static void out_u(uint64_t v) {
    char b[24];
    int n = 23;
    b[n] = '\0';
    do {
        b[--n] = (char)('0' + v % 10u);
        v /= 10u;
    } while (v != 0u);
    out(b + n);
}

static void line(const char *what, uint64_t v) {
    out(what);
    out(" ");
    out_u(v);
    out("\n");
}

/* ---- Two threads' blocks (the thread form's second law) ---- */

enum { SLOTS = 2, PER = 1000 };

typedef struct Slot {
    uint32_t i;
    ErgoThreadBlock *tb;
    uint64_t read_back;
    void **blocks;
} Slot;

static _Atomic uint32_t g_wrote;
static _Atomic uint32_t g_freed;
static Slot g_slots[SLOTS];

static void slot_main(void *arg) {
    Slot *s = (Slot *)arg;
    s->tb = ergo_tb();
    /* Each writes its slot (a word of its own block), waits until the
       other has written its, then reads its own back. */
    ERGO_TB_FIELD(sched.stack_limit) = 1000u + s->i;
    atomic_fetch_add(&g_wrote, 1u);
    while (atomic_load(&g_wrote) < SLOTS) {
        ergo_os_yield();
    }
    s->read_back = ERGO_TB_FIELD(sched.stack_limit);
    ERGO_TB_FIELD(sched.stack_limit) = 0u;
    /* Thread 0 frees thread 1's blocks and thread 1 thread 0's: every
       free is remote, and each owner collects them at its next refill. */
    Slot *other = &g_slots[1u - s->i];
    for (uint32_t k = 0; k < PER; k++) {
        ergo_free(other->blocks[k]);
    }
    atomic_fetch_add(&g_freed, 1u);
    while (atomic_load(&g_freed) < SLOTS) {
        ergo_os_yield();
    }
    for (uint32_t k = 0; k < PER; k++) {
        s->blocks[k] = ergo_alloc(48u);
    }
    for (uint32_t k = 0; k < PER; k++) {
        ergo_free(s->blocks[k]);
    }
}

static void blocks_law(void) {
    ErgoThread t[SLOTS];
    for (uint32_t i = 0; i < SLOTS; i++) {
        g_slots[i].i = i;
        g_slots[i].blocks = (void **)ergo_alloc(PER * sizeof(void *));
        for (uint32_t k = 0; k < PER; k++) {
            g_slots[i].blocks[k] = ergo_alloc(48u);
        }
    }
    ErgoAllocStats before = ergo_alloc_stats();
    for (uint32_t i = 0; i < SLOTS; i++) {
        if (ergo_thread_start(&t[i], slot_main, &g_slots[i]) != 0) {
            out("thread start failed\n");
            return;
        }
    }
    for (uint32_t i = 0; i < SLOTS; i++) {
        ergo_thread_join(&t[i]);
    }
    uint64_t ok = 0;
    for (uint32_t i = 0; i < SLOTS; i++) {
        Slot *s = &g_slots[i];
        ok += s->read_back == 1000u + i && s->tb != NULL && s->tb->self == s->tb && s->tb != ergo_tb();
    }
    ok += g_slots[0].tb != g_slots[1].tb;
    ErgoAllocStats after = ergo_alloc_stats();
    line("blocks distinct and read back", ok);
    line("remote frees, live blocks gone", before.live_blocks - after.live_blocks);
    for (uint32_t i = 0; i < SLOTS; i++) {
        ergo_free(g_slots[i].blocks);
    }
}

/* ---- Fibers, the reactor, scopes and actors, on four workers ---- */

static int32_t g_pipe[2];
static uint64_t g_read;
static uint64_t g_timeouts;
static uint64_t g_scope;
static uint64_t g_actor;

static void reader(void *arg) {
    (void)arg;
    char b[16];
    ErgoIoResult r = ergo_io_read(g_pipe[0], b, sizeof b, -1);
    if (r.status == ERGO_IO_OK && r.res > 0) {
        g_read = (uint64_t)r.res;
    }
}

static void writer(void *arg) {
    (void)arg;
    ErgoIoResult t = ergo_io_timeout(1000000u);
    g_timeouts += t.status == ERGO_IO_OK;
    (void)ergo_io_write(g_pipe[1], "freestanding", 12u, -1);
}

static uint32_t count_step(ErgoActor *self, uint64_t *state, void *msg, void **out) {
    (void)self;
    state[0] += (uint64_t)(uintptr_t)msg;
    *out = NULL;
    return state[0] >= 100u ? ERGO_STEP_FINISHED : ERGO_STEP_CONTINUE;
}

static void driver_main(void *arg) {
    (void)arg;
    if (ergo_os_pipe(g_pipe) != 0) {
        return;
    }
    ErgoFiber *r = ergo_spawn(reader, NULL);
    ErgoFiber *w = ergo_spawn(writer, NULL);
    (void)ergo_join(w);
    (void)ergo_join(r);
    (void)ergo_os_close(g_pipe[0]);
    (void)ergo_os_close(g_pipe[1]);
    g_scope = driver_scope();
    static ErgoActorSpec spec;
    spec = (ErgoActorSpec){.step = count_step};
    ErgoActor *a = ergo_actor_spawn(&spec, 0u, 0u);
    for (uint32_t i = 0; i < 100u; i++) {
        (void)ergo_actor_send(a, (void *)(uintptr_t)1u);
    }
    void *v = NULL;
    if (ergo_actor_wait(a, &v) == ERGO_EXIT_FINISHED) {
        uint64_t st[2];
        ergo_actor_state(a, st);
        g_actor = st[0];
    }
    ergo_actor_release(a);
}

int main(int argc, char **argv, char **envp) {
    line("start args kept", (uint64_t)(argc == ergo_rt_argc()) + (argv == ergo_rt_argv()) + (envp == ergo_rt_envp() && envp != NULL));
    blocks_law();
    ErgoSchedConfig c = {0};
    c.workers = 4u;
    ErgoSchedStats st;
    int rc = ergo_sched_run(&c, driver_main, NULL, &st);
    line("sched_run", (uint64_t)(int64_t)rc);
    line("workers", st.workers);
    line("pipe bytes", g_read);
    line("timeouts", g_timeouts);
    line("scope", g_scope);
    line("actor", g_actor);
    return 0;
}
