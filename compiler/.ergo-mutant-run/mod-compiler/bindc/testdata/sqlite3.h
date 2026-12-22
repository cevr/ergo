/* sqlite3.h: a trimmed fixture for the extern c binding writer. It declares
 * the status type and codes, an ABI probe, the opaque sqlite3 handle, and
 * the three calls a driver needs: sqlite3_open, sqlite3_exec and
 * sqlite3_close. The SQL text parameters carry an explicit byte length so
 * the binding maps them through the (ptr, len) in_buffer rule, and exec has
 * no callback parameter: a raw callback pointer is refused, so the contract
 * declares exec without one (callers bind a NULL callback). */
#ifndef SQLITE3_H
#define SQLITE3_H

#include <stdint.h>

#define SQLITE_ABI_VERSION UINT32_C(1)
#define SQLITE_OK INT32_C(0)
#define SQLITE_ERROR INT32_C(1)
#define SQLITE_BUSY INT32_C(5)
#define SQLITE_NOMEM INT32_C(7)

typedef int32_t sqlite3_status;

typedef struct sqlite3 sqlite3;

uint32_t sqlite3_abi_version(void);
sqlite3_status sqlite3_open(const uint8_t *filename, uint64_t filename_len, sqlite3 **ppDb);
sqlite3_status sqlite3_exec(sqlite3 *db, const uint8_t *sql, uint64_t sql_len);
sqlite3_status sqlite3_close(sqlite3 *db);

#endif
