/* test_host.c: the laws of the running task's context chain head
   (ergo_task_ctx_get, ergo_task_ctx_set; ergo_task.c), freestanding: run
   by nativert_test.ergo's PerTaskContextInheritsAndIsolatesSiblings,
   linked with every Freestanding() object and free_start.c, no libc. Its
   arguments are the deterministic schedules' seeds to run (each a
   decimal); one run on several workers follows them. Exit status 0 when
   every law holds; a broken law writes its name to standard error. */
#include "ergo_rt.h"
#include "fiber.h"
#include "sched.h"

static int failures;

static void say(const char *s) {
    int64_t n = 0;
    while (s[n] != '\0') {
        n++;
    }
    (void)ergo_write(2, (const uint8_t *)s, n);
}

#define LAW(name, cond)                       \
    do {                                      \
        if (!(cond)) {                        \
            say("test_host: " name "\n");     \
            failures++;                       \
        }                                     \
    } while (0)

/* A head: a shared handle cell whose payload starts with its drop
   routine, then the task index it names. */
typedef struct Head {
    ErgoDropFn drop;
    int64_t who;
} Head;

static void head_drop_payload(void *h) { (void)h; }

static void *head_new(int64_t who) {
    Head *h = (Head *)ergo_rc_alloc(sizeof(Head), 0u, ERGO_RC_FLAG_SHARED);
    h->drop = head_drop_payload;
    h->who = who;
    return h;
}

static int64_t who(void *h) { return h == NULL ? -1 : ((Head *)h)->who; }

typedef int64_t (*BoxedFn)(void *clo, const void *arg, void *out);

/* A closure cell as compiler/nb2/emit lays it out (thunk, boxed entry,
   descriptor), then the test's own words. */
typedef struct Clo {
    void *thunk;
    BoxedFn boxed;
    const ErgoTypeDesc *desc;
    int64_t index;
} Clo;

static Clo *clo_new(BoxedFn fn, int64_t index) {
    Clo *c = (Clo *)ergo_rc_alloc(sizeof(Clo), 0u, ERGO_RC_FLAG_SHARED);
    c->thunk = NULL;
    c->boxed = fn;
    c->desc = NULL;
    c->index = index;
    return c;
}

enum { TASKS = 12, PARENT = 1000, GRAND = 2000 };

/* What each task saw: its head at start, then whether every read after
   its own set, across its yields and its child's run, gave its own. */
static int64_t seen_start[TASKS];
static int64_t seen_own[TASKS];
static int64_t seen_grand[TASKS];

/* A grandchild: gives the head it starts with, then sets its own. */
static int64_t grand(void *clo, const void *arg, void *out) {
    (void)arg;
    Clo *c = (Clo *)clo;
    *(int64_t *)out = who(ergo_task_ctx_get());
    void *g = head_new(GRAND + c->index);
    ergo_task_ctx_set(g);
    ergo_handle_drop(g);
    ergo_yield();
    return 0;
}

/* A task: it starts with its spawner's head, sets one of its own,
   yields while its siblings set theirs, spawns a grandchild that starts
   with its head, and still reads its own after the grandchild's set. */
static int64_t child(void *clo, const void *arg, void *out) {
    (void)arg;
    Clo *c = (Clo *)clo;
    int64_t i = c->index;
    seen_start[i] = who(ergo_task_ctx_get());
    void *h = head_new(i);
    ergo_task_ctx_set(h);
    ergo_handle_drop(h);
    int64_t own = 1;
    for (int k = 0; k < 3; k++) {
        ergo_yield();
        own = own && who(ergo_task_ctx_get()) == i;
    }
    Clo *gc = clo_new(grand, i);
    void *gk = ergo_task_spawn(gc, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(gc);
    ergo_yield();
    own = own && who(ergo_task_ctx_get()) == i;
    ergo_task_join(gk);
    int64_t gv = -7;
    ergo_task_value(&gv, gk);
    ergo_handle_drop(gk);
    seen_grand[i] = gv;
    own = own && who(ergo_task_ctx_get()) == i;
    seen_own[i] = own;
    *(int64_t *)out = i;
    return 0;
}

static void tasks_main(void *arg) {
    (void)arg;
    void *p = head_new(PARENT);
    ergo_task_ctx_set(p);
    ergo_handle_drop(p);
    void *tk[TASKS];
    for (int64_t i = 0; i < TASKS; i++) {
        seen_start[i] = -9;
        seen_own[i] = 0;
        seen_grand[i] = -9;
        Clo *b = clo_new(child, i);
        tk[i] = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
        ergo_closure_drop(b);
        ergo_yield();
        LAW("TaskNeverSetsItsSpawnersHead", who(ergo_task_ctx_get()) == PARENT);
    }
    for (int64_t i = 0; i < TASKS; i++) {
        ergo_task_join(tk[i]);
        ergo_handle_drop(tk[i]);
    }
    LAW("SpawnerKeepsItsHead", who(ergo_task_ctx_get()) == PARENT);
    for (int64_t i = 0; i < TASKS; i++) {
        LAW("TaskStartsWithItsSpawnersHead", seen_start[i] == PARENT);
        LAW("TaskReadsItsOwnHeadAcrossSiblings", seen_own[i] == 1);
        LAW("GrandchildStartsWithItsSpawnersHead", seen_grand[i] == i);
    }
    ergo_task_ctx_set(NULL);
}

static uint64_t parse_seed(const char *s) {
    uint64_t v = 0;
    while (*s >= '0' && *s <= '9') {
        v = v * 10u + (uint64_t)(*s - '0');
        s++;
    }
    return v;
}

int main(int argc, char **argv, char **envp) {
    (void)envp;
    LAW("RootStartsEmpty", ergo_task_ctx_get() == NULL);
    uint64_t live = ergo_alloc_stats().live_blocks;
    /* Outside a scheduler a task runs inline on its spawner's record:
       it starts with the spawner's head and its own set ends with it. */
    void *p = head_new(PARENT);
    ergo_task_ctx_set(p);
    ergo_handle_drop(p);
    Clo *b = clo_new(grand, 5);
    void *k = ergo_task_spawn(b, &ergo_desc_int64, &ergo_desc_int64, 0u, -1);
    ergo_closure_drop(b);
    int64_t v = -7;
    ergo_task_value(&v, k);
    ergo_handle_drop(k);
    LAW("InlineTaskStartsWithItsSpawnersHead", v == PARENT);
    LAW("InlineTaskGivesItsSpawnersHeadBack", who(ergo_task_ctx_get()) == PARENT);
    ergo_task_ctx_set(NULL);
    LAW("NoInlineHeadOutlivesItsHolders", ergo_alloc_stats().live_blocks == live);

    for (int a = 1; a < argc; a++) {
        ErgoSchedConfig c;
        __builtin_memset(&c, 0, sizeof c);
        c.deterministic = true;
        c.seed = parse_seed(argv[a]);
        LAW("SchedRuns", ergo_sched_run(&c, tasks_main, NULL, NULL) == 0);
    }
    ErgoSchedConfig w;
    __builtin_memset(&w, 0, sizeof w);
    w.workers = 4;
    LAW("SchedRunsOnWorkers", ergo_sched_run(&w, tasks_main, NULL, NULL) == 0);
    /* Every head was dropped by its last holder: the task cells' and the
       records' references all end. */
    LAW("NoHeadOutlivesItsHolders", ergo_alloc_stats().live_blocks == live);
    return failures != 0;
}
