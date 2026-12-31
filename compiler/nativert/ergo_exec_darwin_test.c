/* ergo_exec_darwin_test.c: ergo_exec_darwin.c's laws on an Apple Silicon
   Mac, built freestanding (the Done line of NATIVERT-EXEC-HAS-A-DARWIN-ARM
   links it with the DARWIN_FREE_FLAGS units). Each law is one answer of a
   primitive against what ergo_exec.c gives on Linux for the same request:

     Run      output and status; input through a pipe; a program not
              found (kind 1), a missing file (kind 4, ENOENT), a working
              directory that is no directory (kind 3, errno 0); a
              grandchild that holds the streams ends the read at the
              deadline and its group is gone; RunIn's program writes in
              its folder and not in the parent, starts in the folder,
              and is refused with the errno Run gives
     Spawn    pid and start; Alive, Kill and Poll only for the start
              Spawn gave (a pid with another start is another process);
              Kill's SIGTERM and WaitDetached's status; the input's
              writer feeds a program whose output goes to a file
     Start    an interactive program's input written and closed, its
              chunks read back and its status; a program's input text and
              both ToCaller streams; a root's program, interactive or
              not, writes in its folder and not in the parent
     PTY      a master and its slave's name, the size set and read back,
              a byte path slave to master, dup and close

   A failed law prints its name and line, and the run exits 1. */
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

#include "ergo_rt.h"

/* ergo_task.c's, which this link does not hold: no fiber runs here, so no
   Wait is stopped; Mach-O's ld refuses it undefined, weak or not. */
void ergo_unwind_stop(void) {}

extern int64_t ergo_exec_pty_open(int64_t *master_fd, char *slave_path, int64_t slave_cap);
extern int64_t ergo_exec_pty_size(int64_t fd, int64_t *rows, int64_t *cols, int64_t *xpixels, int64_t *ypixels);
extern int64_t ergo_exec_pty_resize(int64_t fd, int64_t rows, int64_t cols, int64_t xpixels, int64_t ypixels);
extern int64_t ergo_exec_fd_read(int64_t fd, uint8_t *buf, int64_t cap, int64_t *nread);
extern int64_t ergo_exec_fd_write(int64_t fd, const uint8_t *buf, int64_t len, int64_t *nwritten);
extern int64_t ergo_exec_fd_dup(int64_t fd, int64_t *new_fd);
extern int64_t ergo_exec_fd_close(int64_t fd);

/* ergo_exec_darwin_bound_child.c, built beside this test. */
#define BOUND_CHILD "./ergo_exec_darwin_bound_child_bin"

static int failures;

#define LAW(name, cond)                                                                        \
    do {                                                                                       \
        if (!(cond)) {                                                                         \
            fprintf(stderr, "ergo_exec_darwin_test: LAW %s failed (line %d)\n", name, __LINE__); \
            failures++;                                                                        \
        }                                                                                      \
    } while (0)

/* A request: fields, each its length in decimal, ':' and its bytes. */
typedef struct {
    char p[4096];
    int64_t n;
} Req;

static void add(Req *r, const char *s) {
    r->n += snprintf(r->p + r->n, sizeof r->p - (size_t)r->n, "%zu:%s", strlen(s), s);
}

/* ergo_exec_run's fields: name, directory, input, PATH, the arguments,
   then one environment entry. */
static void cmd(Req *r, const char *name, const char *dir, const char *input, int argc, const char *const *argv) {
    char count[16];
    add(r, name);
    add(r, dir);
    add(r, input);
    add(r, "/usr/bin:/bin");
    snprintf(count, sizeof count, "%d", argc);
    add(r, count);
    for (int i = 0; i < argc; i++) {
        add(r, argv[i]);
    }
    add(r, "PATH=/usr/bin:/bin");
}

/* Spawn's and Start's sinks: each its kind, its path, "1" to append. */
static void sinks(Req *r, const char *out, const char *path, const char *err) {
    add(r, out);
    add(r, path);
    add(r, "0");
    add(r, err);
    add(r, "");
    add(r, "0");
}

static bool text_is(ErgoStr s, const char *want) {
    return s.len == (int64_t)strlen(want) && memcmp(s.ptr, want, (size_t)s.len) == 0;
}

static void drop(ErgoStr s) {
    if (s.ptr != NULL) {
        ergo_rc_drop((void *)(uintptr_t)s.ptr, NULL);
    }
}

static void drop_run(ErgoExecRun r) {
    drop(r.out);
    drop(r.err);
}

/* The folder of the sandbox laws, "in" of a fresh folder that is its
   parent; the script writes x in the folder and out in the parent. */
static char box_parent[64], box_root[80];
static const char box_script[] = "printf x > x && { printf x > ../out; } 2>/dev/null || printf refused > ../in/no; cat no";

static bool box_open(void) {
    snprintf(box_parent, sizeof box_parent, "/tmp/ergo-exec-box-XXXXXX"); /* a link: /private/tmp */
    if (mkdtemp(box_parent) == NULL) {
        return false;
    }
    snprintf(box_root, sizeof box_root, "%s/in", box_parent);
    return mkdir(box_root, 0700) == 0;
}

static const char *box_path(const char *dir, const char *name) {
    static char p[128];
    snprintf(p, sizeof p, "%s/%s", dir, name);
    return p;
}

/* Whether the script wrote in the folder; it takes its files away. */
static bool box_wrote(void) {
    bool in = unlink(box_path(box_root, "x")) == 0;
    (void)unlink(box_path(box_root, "no"));
    return in;
}

/* Whether the parent stayed as it was. */
static bool box_kept(void) {
    return unlink(box_path(box_parent, "out")) != 0 && errno == ENOENT;
}

static void box_close(void) {
    LAW("box-folder-removed", rmdir(box_root) == 0 && rmdir(box_parent) == 0);
}

static void box_file(const char *name, const char *text, mode_t mode) {
    FILE *f = fopen(box_path(box_root, name), "w");
    LAW("box-file", f != NULL && fputs(text, f) >= 0 && fclose(f) == 0 && chmod(box_path(box_root, name), mode) == 0);
}

static void laws_run_in(void) {
    if (!box_open()) {
        LAW("run-in-folder-made", false);
        return;
    }
    const uint8_t *root = (const uint8_t *)box_root;
    int64_t rn = (int64_t)strlen(box_root);
    Req q = {{0}, 0};
    const char *a1[] = {"-c", box_script};
    cmd(&q, "sh", "", "", 2, a1); /* no directory: the folder is entered */
    ErgoExecRun r = ergo_exec_run_in(root, rn, (const uint8_t *)q.p, q.n);
    LAW("run-in-writes-in-its-folder", box_wrote());
    LAW("run-in-parent-is-refused", box_kept() && r.kind == 0 && r.status == 0 && text_is(r.out, "refused"));
    drop_run(r);

    q.n = 0;
    const char *a2[] = {"-c", "cat; printf e >&2; printf no > /dev/null; exit 7"};
    cmd(&q, "sh", box_root, "in", 2, a2);
    r = ergo_exec_run_in(root, rn, (const uint8_t *)q.p, q.n);
    LAW("run-in-status-and-streams", r.kind == 0 && r.status == 7 && text_is(r.out, "in") && text_is(r.err, "e"));
    drop_run(r);

    box_file("plain", "echo ran\n", 0700);
    box_file("empty", "", 0700);
    box_file("closed", "#!/bin/sh\n", 0600);
    box_file("lost", "#!/nonexistent/loop-probe-x\n", 0700);
    box_file("bare", "#!\n", 0700);
    box_file("script", "#! /bin/sh -e\nexit 4\n", 0700);
    box_file("nested", "#!./script\n", 0700);
    static const char *const names[] = {"plain", "empty", "closed", "lost", "bare", "script", "nested", "none", "plain/x", "."};
    for (size_t i = 0; i < sizeof names / sizeof names[0]; i++) {
        char rel[64];
        snprintf(rel, sizeof rel, "./%s", names[i]);
        q.n = 0;
        cmd(&q, rel, box_root, "", 0, NULL);
        ErgoExecRun h = ergo_exec_run((const uint8_t *)q.p, q.n);
        r = ergo_exec_run_in(root, rn, (const uint8_t *)q.p, q.n);
        if (h.kind != r.kind || h.errnum != r.errnum || h.status != r.status) {
            fprintf(stderr, "%s: run %lld/%lld/%lld, run-in %lld/%lld/%lld\n", rel, (long long)h.kind, (long long)h.errnum,
                    (long long)h.status, (long long)r.kind, (long long)r.errnum, (long long)r.status);
            LAW("run-in-refuses-as-run", false);
        }
        drop_run(h);
        drop_run(r);
        if (i < 7) {
            (void)unlink(box_path(box_root, names[i]));
        }
    }

    q.n = 0;
    cmd(&q, "sh", "", "", 0, NULL);
    r = ergo_exec_run_in((const uint8_t *)"/nonexistent/loop-probe-x", 25, (const uint8_t *)q.p, q.n);
    LAW("run-in-no-folder-is-the-bind-step", r.kind == 5 && r.status == 5 * 256 && r.errnum == ENOENT);
    drop_run(r);
    box_close();
}

/* In a process that stands in a seatbelt itself (this program again, from
   laws_nested): macOS applies no second one, and nothing runs. */
static int nested(void) {
    Req q = {{0}, 0};
    const char *a[] = {"-c", "echo ran"};
    cmd(&q, "sh", "", "", 2, a);
    ErgoExecRun r = ergo_exec_run_in((const uint8_t *)"/tmp", 4, (const uint8_t *)q.p, q.n);
    LAW("nested-run-in-is-eperm", r.kind == 5 && r.status == 256 && r.errnum == EPERM && r.out.len == 0);
    drop_run(r);
    q.n = 0;
    sinks(&q, "1", "", "1");
    cmd(&q, "sh", "", "", 2, a);
    ErgoStr req = {(const uint8_t *)q.p, q.n};
    ErgoExecStart s = ergo_exec_start((const uint8_t *)"/tmp", 4, false, 0, req);
    LAW("nested-start-is-eperm", s.kind == 8 && s.which == 256 && s.errnum == EPERM);
    drop(s.text);
    ergo_rc_drop(s.h, ergo_exec_running_drop_payload);
    return failures == 0 ? 0 : 1;
}

static void laws_nested(const char *self) {
    Req q = {{0}, 0};
    const char *a[] = {"-p", "(version 1)(allow default)", self, "nested"};
    cmd(&q, "/usr/bin/sandbox-exec", "", "", 4, a);
    ErgoExecRun r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("nested-seatbelt-is-refused", r.kind == 0 && r.status == 0);
    if (r.err.len > 0) {
        fprintf(stderr, "%.*s", (int)r.err.len, (const char *)r.err.ptr);
    }
    drop_run(r);
}

static void laws_run(void) {
    Req q = {{0}, 0};
    const char *a1[] = {"-c", "printf out; printf err >&2; exit 3"};
    cmd(&q, "sh", "", "", 2, a1);
    ErgoExecRun r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("run-status-and-streams", r.kind == 0 && r.status == 3 && text_is(r.out, "out") && text_is(r.err, "err"));
    drop_run(r);

    q.n = 0;
    cmd(&q, "cat", "", "piped input", 0, NULL);
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("run-input-through-a-pipe", r.kind == 0 && r.status == 0 && text_is(r.out, "piped input"));
    drop_run(r);

    q.n = 0;
    cmd(&q, "ergo-exec-darwin-no-such-program", "", "", 0, NULL);
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("run-not-found-is-kind-1", r.kind == 1);
    drop_run(r);

    q.n = 0;
    cmd(&q, "/nonexistent/loop-probe-x", "", "", 0, NULL);
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("run-missing-file-is-enoent", r.kind == 4 && r.errnum == ENOENT);
    drop_run(r);

    q.n = 0;
    cmd(&q, "sh", "/etc/hosts", "", 0, NULL);
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("run-dir-not-a-directory-is-kind-3", r.kind == 3 && r.errnum == 0);
    drop_run(r);

    /* The leader prints its group and exits; its child holds both streams. */
    q.n = 0;
    const char *a2[] = {"-c", "echo $$; sleep 600 &"};
    cmd(&q, "sh", "", "", 2, a2);
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    long group = r.out.len > 0 ? strtol((const char *)r.out.ptr, NULL, 10) : 0;
    LAW("run-grandchild-ends-at-the-deadline", r.kind == 0 && r.status == 0 && group > 0);
    LAW("run-grandchild-group-killed", group > 0 && kill((pid_t)-group, 0) < 0);
    drop_run(r);
}

/* The process wrapper markers (runtime/v1/process's wrapper init): a
   marker failure exits with its line and Linux's code, a valid wrapper
   strips the three markers, makes the target argv[0] and execs it, and a
   memory bound bounds a child's allocation. */
static void laws_wrapper(void) {
    Req q = {{0}, 0};
    cmd(&q, "sh", "", "", 0, NULL);
    add(&q, "__ERGO_PROCESS_WRAP=1");
    ErgoExecRun r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("wrapper-missing-target-is-127",
        r.kind == 0 && r.status == 127 && text_is(r.err, "ergo process wrapper: missing target binary\n"));
    drop_run(r);

    q.n = 0;
    cmd(&q, "sh", "", "", 0, NULL);
    add(&q, "__ERGO_PROCESS_WRAP=1");
    add(&q, "__ERGO_PROCESS_TARGET=sh");
    add(&q, "__ERGO_PROCESS_BYTES=1\t2");
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("wrapper-invalid-limit-is-126",
        r.kind == 0 && r.status == 126 &&
            text_is(r.err, "ergo process wrapper: invalid memory limit \"1\\t2\"\n"));
    drop_run(r);

    q.n = 0;
    cmd(&q, "sh", "", "", 0, NULL);
    add(&q, "__ERGO_PROCESS_WRAP=1");
    add(&q, "__ERGO_PROCESS_TARGET=ergo-exec-darwin-no-such-target");
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("wrapper-target-not-on-path-is-127",
        r.kind == 0 && r.status == 127 && text_is(r.err, "ergo process wrapper: target not found on PATH\n"));
    drop_run(r);

    q.n = 0;
    const char *a1[] = {"-c", "printf '%s|%s|%s|%s' \"$0\" \"${__ERGO_PROCESS_WRAP-unset}\" \"${__ERGO_PROCESS_TARGET-unset}\" \"${__ERGO_PROCESS_BYTES-unset}\""};
    cmd(&q, "/bin/sh", "", "", 2, a1);
    add(&q, "__ERGO_PROCESS_WRAP=1");
    add(&q, "__ERGO_PROCESS_TARGET=sh");
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("wrapper-execs-target-with-markers-stripped",
        r.kind == 0 && r.status == 0 && text_is(r.out, "sh|unset|unset|unset") && text_is(r.err, ""));
    drop_run(r);

    q.n = 0;
    const char *a2[] = {"-c", "printf '%s' \"${__ERGO_PROCESS_BYTES-unset}\""};
    cmd(&q, "sh", "", "", 2, a2);
    add(&q, "__ERGO_PROCESS_BYTES=134217728");
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("limit-marker-alone-is-stripped", r.kind == 0 && r.status == 0 && text_is(r.out, "unset") && text_is(r.err, ""));
    drop_run(r);

    q.n = 0;
    cmd(&q, "sh", "", "", 0, NULL);
    add(&q, "__ERGO_PROCESS_WRAP=1");
    add(&q, "__ERGO_PROCESS_TARGET=" BOUND_CHILD);
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    LAW("wrapper-without-a-bound-allocates",
        r.kind == 0 && r.status == 0 && text_is(r.out, "") && text_is(r.err, ""));
    drop_run(r);

    q.n = 0;
    cmd(&q, "sh", "", "", 0, NULL);
    add(&q, "__ERGO_PROCESS_WRAP=1");
    add(&q, "__ERGO_PROCESS_TARGET=" BOUND_CHILD);
    add(&q, "__ERGO_PROCESS_BYTES=134217728");
    alarm(20);
    r = ergo_exec_run((const uint8_t *)q.p, q.n);
    alarm(0);
    LAW("wrapper-memory-bound-ends-allocation-with-7",
        r.kind == 0 && r.status == 7 && text_is(r.out, "") && text_is(r.err, ""));
    drop_run(r);
}

static void laws_spawn(void) {
    Req q = {{0}, 0};
    sinks(&q, "1", "", "1");
    const char *a1[] = {"600"};
    cmd(&q, "sleep", "", "", 1, a1);
    ErgoExecSpawn s = ergo_exec_spawn((const uint8_t *)q.p, q.n);
    LAW("spawn-gives-pid-and-start", s.kind == 0 && s.pid > 0 && s.start > 0);
    if (s.pid <= 0) {
        return;
    }
    LAW("alive-at-its-start", ergo_exec_alive(s.pid, s.start) == 1);
    LAW("alive-not-at-another-start", ergo_exec_alive(s.pid, s.start + 1) == 0);
    ergo_exec_kill(s.pid, s.start + 1, 0);
    LAW("kill-at-another-start-leaves-it", ergo_exec_alive(s.pid, s.start) == 1);
    ErgoExecOutcome o = ergo_exec_poll_detached(s.pid, s.start);
    LAW("poll-running", o.kind == 0);
    drop(o.reason);
    ergo_exec_kill(s.pid, s.start, 5000000000);
    LAW("kill-ends-it", ergo_exec_alive(s.pid, s.start) == 0);
    o = ergo_exec_wait_detached(s.pid, s.start);
    LAW("wait-gives-sigterm", o.kind == 1 && o.status == 128 + SIGTERM && o.signal == SIGTERM);
    drop(o.reason);

    char dir[] = "/tmp/ergo-exec-darwin-XXXXXX";
    const char *base = getenv("TMPDIR");
    char tmpl[1024];
    snprintf(tmpl, sizeof tmpl, "%s/ergo-exec-darwin-XXXXXX", base != NULL ? base : "/tmp");
    char *d = mkdtemp(base != NULL ? tmpl : dir);
    LAW("scratch-dir", d != NULL);
    if (d == NULL) {
        return;
    }
    char file[1100];
    snprintf(file, sizeof file, "%s/out", d);
    q.n = 0;
    sinks(&q, "2", file, "1");
    cmd(&q, "cat", "", "written by the helper", 0, NULL);
    s = ergo_exec_spawn((const uint8_t *)q.p, q.n);
    LAW("spawn-to-file", s.kind == 0 && s.pid > 0);
    o = ergo_exec_wait_detached(s.pid, s.start);
    LAW("spawn-to-file-exits-0", o.kind == 1 && o.status == 0);
    drop(o.reason);
    char got[64] = {0};
    int fd = open(file, O_RDONLY);
    ssize_t k = fd < 0 ? -1 : read(fd, got, sizeof got - 1);
    if (fd >= 0) {
        close(fd);
    }
    LAW("spawn-input-writer-feeds-it", k == 21 && strcmp(got, "written by the helper") == 0);
    unlink(file);
    rmdir(d);
}

/* Every chunk of h to the end: stdout's bytes into out, stderr's into err. */
static void drain(void *h, char *out, char *err, size_t cap) {
    size_t on = 0, en = 0;
    for (;;) {
        ErgoExecNext c = ergo_exec_running_next(h);
        if (!c.ok) {
            drop(c.text);
            break;
        }
        char *to = c.stderr_ ? err : out;
        size_t *at = c.stderr_ ? &en : &on;
        if (*at + (size_t)c.text.len < cap) {
            memcpy(to + *at, c.text.ptr, (size_t)c.text.len);
            *at += (size_t)c.text.len;
        }
        drop(c.text);
    }
    out[on] = 0;
    err[en] = 0;
}

static void laws_start(void) {
    Req q = {{0}, 0};
    sinks(&q, "3", "", "1");
    cmd(&q, "cat", "", "", 0, NULL);
    ErgoStr req = {(const uint8_t *)q.p, q.n};
    ErgoExecStart s = ergo_exec_start(NULL, 0, true, 0, req);
    LAW("start-interactive", s.kind == 0 && ergo_exec_running_pid(s.h) > 0);
    ErgoExecStdin w = ergo_exec_running_write_stdin(s.h, (const uint8_t *)"hello\n", 6);
    LAW("write-stdin", w.kind == 0);
    drop(w.name);
    drop(w.reason);
    w = ergo_exec_running_close_stdin(s.h);
    LAW("close-stdin", w.kind == 0);
    drop(w.name);
    drop(w.reason);
    char out[256], err[256];
    drain(s.h, out, err, sizeof out);
    LAW("next-reads-the-echo", strcmp(out, "hello\n") == 0 && err[0] == 0);
    LAW("running-wait-status", ergo_exec_running_wait(s.h) == 0);
    w = ergo_exec_running_write_stdin(s.h, (const uint8_t *)"x", 1);
    LAW("write-after-close-is-kind-1", w.kind == 1);
    drop(w.name);
    drop(w.reason);
    drop(s.text);
    ergo_rc_drop(s.h, ergo_exec_running_drop_payload);

    q.n = 0;
    sinks(&q, "3", "", "3");
    const char *a1[] = {"-c", "cat; echo e >&2; exit 5"};
    cmd(&q, "sh", "", "xyz", 2, a1);
    req.ptr = (const uint8_t *)q.p;
    req.len = q.n;
    s = ergo_exec_start(NULL, 0, false, 0, req);
    LAW("start-with-input", s.kind == 0);
    drain(s.h, out, err, sizeof out);
    LAW("next-reads-both-streams", strcmp(out, "xyz") == 0 && strcmp(err, "e\n") == 0);
    LAW("running-wait-status-5", ergo_exec_running_wait(s.h) == 5);
    drop(s.text);
    ergo_rc_drop(s.h, ergo_exec_running_drop_payload);

    /* A program that never ends: Stop's grace ends it with SIGTERM. */
    q.n = 0;
    sinks(&q, "1", "", "1");
    const char *a2[] = {"600"};
    cmd(&q, "sleep", "", "", 1, a2);
    req.ptr = (const uint8_t *)q.p;
    req.len = q.n;
    s = ergo_exec_start(NULL, 0, false, 5000000000, req);
    LAW("start-sleep", s.kind == 0);
    LAW("stop-ends-with-sigterm", ergo_exec_running_stop(s.h) == 128 + SIGTERM);
    drop(s.text);
    ergo_rc_drop(s.h, ergo_exec_running_drop_payload);

    /* exited: 0 for a live program, whose bytes stay unread, and it
       returns for one that always writes; 1 once the program ended. */
    q.n = 0;
    sinks(&q, "3", "", "1");
    cmd(&q, "yes", "", "", 0, NULL);
    req.ptr = (const uint8_t *)q.p;
    req.len = q.n;
    s = ergo_exec_start(NULL, 0, false, 0, req);
    for (int k = 0; k < 1000; k++) {
        LAW("exited-of-a-writer", ergo_exec_running_exited(s.h) == 0);
    }
    ErgoExecNext c = ergo_exec_running_next(s.h);
    LAW("exited-keeps-the-unread-bytes", c.ok && !c.stderr_ && c.text.len >= 2 && memcmp(c.text.ptr, "y\n", 2) == 0);
    drop(c.text);
    LAW("stop-of-a-writer", ergo_exec_running_stop(s.h) == 137);
    LAW("exited-after-stop", ergo_exec_running_exited(s.h) == 1);
    drop(s.text);
    ergo_rc_drop(s.h, ergo_exec_running_drop_payload);

    if (!box_open()) {
        LAW("start-in-folder-made", false);
        return;
    }
    for (int i = 0; i < 2; i++) { /* Start, then StartInteractive */
        q.n = 0;
        sinks(&q, "3", "", "1");
        const char *a3[] = {"-c", box_script};
        cmd(&q, "sh", "", "", 2, a3);
        req.ptr = (const uint8_t *)q.p;
        req.len = q.n;
        s = ergo_exec_start((const uint8_t *)box_root, (int64_t)strlen(box_root), i == 1, 0, req);
        LAW("start-in-starts", s.kind == 0);
        drain(s.h, out, err, sizeof out);
        LAW("start-in-status", ergo_exec_running_wait(s.h) == 0);
        LAW("start-in-writes-in-its-folder", box_wrote());
        LAW("start-in-parent-is-refused", box_kept() && strcmp(out, "refused") == 0);
        drop(s.text);
        ergo_rc_drop(s.h, ergo_exec_running_drop_payload);
    }
    box_close();
}

static void laws_pty(void) {
    int64_t m = -1;
    char path[128];
    LAW("pty-open", ergo_exec_pty_open(&m, path, sizeof path) == 0 && m >= 0 && strncmp(path, "/dev/tty", 8) == 0);
    char tiny[4];
    int64_t m2 = -1;
    LAW("pty-open-short-name-is-erange", ergo_exec_pty_open(&m2, tiny, sizeof tiny) == ERANGE && m2 == -1);
    if (m < 0) {
        return;
    }
    LAW("pty-master-cloexec", (fcntl((int)m, F_GETFD) & FD_CLOEXEC) != 0);
    /* Before any slave of the caller's is open, as Linux allows. */
    LAW("pty-resize", ergo_exec_pty_resize(m, 40, 100, 0, 0) == 0);
    int64_t rows = 0, cols = 0, xp = -1, yp = -1;
    LAW("pty-size", ergo_exec_pty_size(m, &rows, &cols, &xp, &yp) == 0 && rows == 40 && cols == 100 && xp == 0 && yp == 0);
    LAW("pty-resize-zero-is-einval", ergo_exec_pty_resize(m, 0, 100, 0, 0) == EINVAL);
    int s = open(path, O_RDWR | O_NOCTTY);
    LAW("pty-slave-opens", s >= 0);
    int64_t srows = 0, scols = 0;
    LAW("pty-slave-sees-the-size", s >= 0 && ergo_exec_pty_size(s, &srows, &scols, NULL, NULL) == 0 && srows == 40 && scols == 100);
    if (s >= 0) {
        int64_t wn = 0, rn = 0, dup = -1;
        LAW("fd-write", ergo_exec_fd_write(s, (const uint8_t *)"ping\n", 5, &wn) == 0 && wn == 5);
        uint8_t buf[64] = {0};
        LAW("fd-read", ergo_exec_fd_read(m, buf, sizeof buf - 1, &rn) == 0 && rn > 0 && memmem(buf, (size_t)rn, "ping", 4) != NULL);
        LAW("fd-dup", ergo_exec_fd_dup(s, &dup) == 0 && dup > 2 && (fcntl((int)dup, F_GETFD) & FD_CLOEXEC) != 0);
        LAW("fd-close", ergo_exec_fd_close(dup) == 0 && ergo_exec_fd_close(s) == 0);
        LAW("fd-close-closed-is-ebadf", ergo_exec_fd_close(dup) == EBADF);
    }
    LAW("pty-close", ergo_exec_fd_close(m) == 0);
}

int main(int argc, char **argv) {
    if (argc == 2) {
        return nested();
    }
    laws_run();
    laws_run_in();
    laws_nested(argv[0]);
    laws_wrapper();
    laws_spawn();
    laws_start();
    laws_pty();
    if (failures != 0) {
        fprintf(stderr, "ergo_exec_darwin_test: %d laws failed\n", failures);
        return 1;
    }
    printf("ergo_exec_darwin_test: all laws hold\n");
    return 0;
}
