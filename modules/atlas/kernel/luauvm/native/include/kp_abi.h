#ifndef KP_ABI_H
#define KP_ABI_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct kp_engine kp_engine;

// kp_tool_cb invokes a bound host tool in Go.
// Return values:
//   0  -> completed (*out_json holds {"value": ...})
//   1  -> unfinished (*out_json holds {"handle": ...}; VM must stop without running later lines when !start_async)
//   2  -> cut requested externally
//  -1  -> error (*out_json holds {"kind": "...", "message": "..."})
typedef int (*kp_tool_cb)(uintptr_t ctx_id, const char* tool_name, const char* args_json, int start_async, char** out_json);
typedef void (*kp_free_cb)(char* p);

kp_engine* kp_new(kp_tool_cb cb, kp_free_cb free_cb, uintptr_t ctx_id);
void kp_destroy(kp_engine* e);
char* kp_eval(kp_engine* e, const char* req_json);
char* kp_restore(kp_engine* e, const char* snap_json);
char* kp_snapshot(kp_engine* e);
char* kp_cut(kp_engine* e, const char* reason);
void kp_kill(kp_engine* e);
void kp_free(char* s);

// The session entries: one VM held for a process, a cell is a coroutine of
// it, and a host call never re-enters the host. A cell starts calls (each a
// number of the session) and waits on them by yielding. kp_cell_start and
// kp_cell_resume run a cell until it stops and return how, as JSON the caller
// frees with kp_free:
//   {"state":"ended","status":"ok","value":V,"values":[V...],"bindings":[NAME...],"output":[TEXT...]}
//   {"state":"ended","status":"error","message":M,"bindings":[...],"output":[...]}
//   {"state":"waiting","calls":[{"n":N,"name":TOOL,"args":ARGS,"mode":"await"|"start"}...],"output":[...]}
//   {"state":"cut"|"unknown"|"refused","output":[]}
// "values" are every value the cell returned, in order (nil as null), and
// "value" the first (null for none); "calls" are the calls the cell started
// since it last stopped; "bindings" the
// globals the cell wrote. kp_cell_settle records call n's result (ok) or its
// error (value a JSON string) without running anything; the next resume of
// the call's cell sees it.
typedef struct kp_session kp_session;

// heap_bytes is the session's heap limit: the most bytes its VM may hold (0
// or less: 512 MiB). A cell whose allocation would pass it ends with status
// error and the message "HeapLimit: the session's VM is at its N MiB limit",
// and the VM collects before the next cell; a snapshot omits a binding it
// has no room to read as "too-large", and a restore skips one it has no room
// to build. NULL when the VM cannot be made under the limit.
kp_session* kp_session_new(const char* session_id, int64_t clock_ms, int64_t seed, int64_t heap_bytes);
void kp_session_free(kp_session* s);
// code is code_len bytes, which may hold a NUL (a Luau string may).
// given_json is what the host gives the cell, one JSON object (a member the
// ABI does not know is ignored): {"computeMs":N}, the milliseconds of compute
// the cell may use, charged only while it runs, never while it waits on its
// calls; absent, or not a whole number above 0, is no bound. A cell past its
// bound ends with status error and the message "ComputeLimit: the cell used
// its N ms of compute"; no pcall keeps it running, and the session goes on.
char* kp_cell_start(kp_session* s, const char* cell, const char* code, size_t code_len, const char* given_json);
void kp_cell_settle(kp_session* s, int64_t call, int ok, const char* value_json);
// kp_cell_settle_held records that call n of tool failed as still running:
// the host keeps it going as handle, and message is what it answered. The
// cell's await of it raises a StillRunning error whose handle is a call
// handle for handle.
void kp_cell_settle_held(kp_session* s, int64_t call, const char* handle, const char* tool, const char* message);
char* kp_cell_resume(kp_session* s, const char* cell);
char* kp_cell_cut(kp_session* s, const char* cell);
// kp_session_snapshot is the session's globals (the store the cells write),
// each once: {"bindings":[{"name":N,"value":V}...],"omitted":[{"name":N,
// "reason":"function"|"live"|"unsupported"|"too-deep"|"too-large"}...]}, V in
// the snapshot codec luau_c.cpp describes (lossless for every data kind),
// then "same":[N...]. With delta nonzero, a kept global whose text has the
// length and digest of the text this session last answered for it (in a
// snapshot of either kind, since it was made or last restored) is named in
// same and left out of bindings; with delta 0, same is empty.
// kp_session_restore defines each binding of such a list (the JSON text of
// its "bindings") whose value it can read, and answers {"names":[N...]}, the
// names it defined. Either answers {"state":"refused"} while a cell runs.
char* kp_session_snapshot(kp_session* s, int delta);
char* kp_session_restore(kp_session* s, const char* bindings_json);
// kp_interrupt asks the VM to stop the cell named cell at its next interrupt
// point, from any thread, while a cell runs or not; an empty cell (or NULL)
// says the host is gone, and the process then exits 0 at the running cell's
// next interrupt point. A cell that can yield there stops, open, and its
// kp_cell_start or kp_cell_resume answers {"state":"interrupted"} (a
// kp_cell_resume of it answers so again at once, running no step) until
// kp_cell_cut drops it; one that cannot ends with an "Interrupted:" error.
// Each cut it hears stands until a kp_cell_cut of that cell answers it. It
// takes no session: what it heard is the process's.
void kp_interrupt(const char* cell);
// kp_process_session is the session kp_process_set last stored (NULL
// before the first), for a host that keeps no state of its own; storing one
// frees nothing, so the caller frees the session it replaces.
kp_session* kp_process_session(void);
void kp_process_set(kp_session* s);

#ifdef __cplusplus
}
#endif

#endif
