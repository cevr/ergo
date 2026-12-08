#ifndef KP_ABI_H
#define KP_ABI_H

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
// it, and a host call is a yield, never a callback. kp_cell_start and
// kp_cell_resume return how the cell stopped, as JSON the caller frees with
// kp_free:
//   {"state":"ended","status":"ok","value":V,"output":[TEXT...]}
//   {"state":"ended","status":"error","error":{"kind":K,"message":M},"output":[...]}
//   {"state":"call","name":TOOL,"args":ARGS,"output":[...]}  (the cell waits for kp_cell_resume)
//   {"state":"cut"|"unknown"|"refused","output":[]}
// kp_cell_resume's ok=0 raises value (a JSON string) as an error at the call.
typedef struct kp_session kp_session;

kp_session* kp_session_new(const char* session_id, int64_t clock_ms, int64_t seed);
void kp_session_free(kp_session* s);
char* kp_cell_start(kp_session* s, const char* cell, const char* code);
char* kp_cell_resume(kp_session* s, const char* cell, int ok, const char* value_json);
char* kp_cell_cut(kp_session* s, const char* cell);

#ifdef __cplusplus
}
#endif

#endif
