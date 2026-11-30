#ifndef ERGO_ACTOR_TEST_H
#define ERGO_ACTOR_TEST_H

/* What the actors' test files share (actor_test.c, actor_surface_test.c). */

#include <stdio.h>
#include <string.h>

#include "actor.h"

extern _Atomic int failures;

#define CHECK(cond)                                                                                \
    do {                                                                                           \
        if (!(cond)) {                                                                             \
            fprintf(stderr, "actor_test: %s:%d: check failed: %s\n", __FILE__, __LINE__, #cond);  \
            atomic_fetch_add(&failures, 1);                                                        \
        }                                                                                          \
    } while (0)

static inline ErgoSchedConfig config(uint32_t workers) {
    ErgoSchedConfig c;
    memset(&c, 0, sizeof c);
    c.workers = workers;
    return c;
}

void check_drained(const char *what);

/* actor_surface_test.c: Ask, State, Drain, After, Work, Feed, the fair
   bounded mailbox, supervision and supervisors; and --play, the
   agreement's second player. */
void surface_tests(void);
int run_play(int argc, char **argv);
int run_conform(const char *mode, uint64_t seed);
/* --bench ask|state|drain|timer|restart|sup N: 2 for another mode. */
int surface_bench(const char *what, uint64_t n);

#endif
