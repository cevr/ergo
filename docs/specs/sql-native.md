# std/sql on the Native Route

Status: **spec** (SPEC-STD-SQL-ON-THE-NATIVE-ROUTE, 2026-12-15). Nothing here is built yet; [Implementation Units](#implementation-units) lists the work in order.

`std/sql`'s host provider, `Host`, is a pool over Go's `database/sql` (`runtime/v1/sql/sql.go`). Its eight externs (`hostOpen`, `hostExec`, `hostQuery`, `hostBegin`, `hostTxExec`, `hostTxQuery`, `hostCommit`, `hostRollback`, `std/sql/host.ergo`) and its four extern types (`pool`, `hostArg`, `hostResult`, `hostFailure`) have no row in `std/native.externs`, so a program that calls `sql.Open` has nothing to call on the native route. This page settles what replaces `database/sql` there:

- the seam a database engine plugs into ([Driver Seam](#driver-seam));
- the engine std ships first ([First Engine](#first-engine));
- how the engine's errors become `sql.Failure` ([Failures and SQLSTATE](#failures-and-sqlstate));
- how a transaction and a stop behave ([Transactions](#transactions));
- the units that build it ([Implementation Units](#implementation-units)).

**The bar.** Go is the floor and the first oracle (owner, 2026-12-15: "Go acts as the initial oracle, and then we can move past it if possible"). Where this page says "as Go", the oracle is `database/sql` (Go 1.25) with pgx v5's `stdlib` driver for PostgreSQL and `modernc.org/sqlite` for SQLite, the two drivers `runtime/v1/sql.hostError` already reads. A change of behaviour past Go is allowed only where it is correct and named here as such ([Failures and SQLSTATE](#failures-and-sqlstate) 5, [Transactions](#transactions) 4).

## Prior art

| Source | What it does | What Ergo takes |
| --- | --- | --- |
| Gleam `pog` | PostgreSQL client for the BEAM, a thin layer over Erlang's `pgo`, which speaks the wire protocol in Erlang over `gen_tcp`: its own pool, the extended protocol with binary parameters, SCRAM. `pog.transaction(db, fn(conn))` threads the connection explicitly and rolls back on an `Error`. Errors are a `QueryError` variant (`ConstraintViolated(message, constraint, detail)`, `PostgresqlError(code, name, message)`) read from the ErrorResponse's SQLSTATE | The protocol written in the language, over the language's own sockets, with no C library: the shape of [First Engine](#first-engine). The constraint taken from the ErrorResponse's `n` field |
| Gleam `sqlight` | SQLite through Erlang's `esqlite` NIF (C, linked into the package that asks for it). Errors are an enum of SQLite's result codes | A C-bound engine lives in the package that chooses it, never in every user build ([Driver Seam](#driver-seam) 6) |
| Elixir `Postgrex` | The wire protocol in Elixir over `:gen_tcp`/`:ssl`, behind `DBConnection`: a behaviour (`connect`, `handle_execute`, `handle_begin`, `handle_commit`, `handle_rollback`, `checkout`, `ping`, `disconnect`) that owns the pool, the checkout of a connection for a transaction and the reconnect. Errors are `%Postgrex.Error{postgres: %{code: :unique_violation, constraint: ...}}`, the SQLSTATE read to an atom | The seam: a small operation type the engine implements, with the pool and the transaction checkout written once above it ([Driver Seam](#driver-seam) 1-3). Postgrex's `commit` that finds the transaction failed returns an error, not success ([Transactions](#transactions) 3) |
| Elixir `Exqlite` | SQLite as a NIF behind the same `DBConnection` behaviour | One seam admits both a wire engine and a C-bound engine |
| ReScript | No database layer of its own: programs bind a Node driver (`pg`, `better-sqlite3`) with `@module external`, whose promises carry untyped errors | Nothing to take; it is the host-binding route Ergo is leaving |
| Go `database/sql` | The oracle. A pool (`MaxIdleConns` 2, no cap on open connections), `driver.ErrBadConn` retried on a fresh connection, `BeginTx` under a `context.Context` whose cancel rolls the transaction back, drivers registered by name in `init` | The pool's rules ([Driver Seam](#driver-seam) 3), the stop rule ([Transactions](#transactions) 5), the failure texts a program can see |

Effect's `SqlClient` stays the prior art for the transaction guarantee (`docs/spec/stdlib.md`, sql); this page changes no line of `Transaction` or of the operation types `DB`, `Conn` and `Tx`.

## Driver Seam

1. **The seam is two operation types in package `sql`, under `DB`.** `DB` and `Conn` stay the program's seam (`sqltest.Script` implements them). Below them, an engine implements:

   ```ergo
   // Engine opens sessions to one kind of database.
   type Engine {
   	Connect(dsn string) Session fails Fault needs os.Ambient,
   }

   // Session is one connection to the database.
   type Session {
   	Exec(stmt string, args []Value) Result fails Fault,
   	Query(stmt string, args []Value) []Row fails Fault,
   	Begin() fails Fault,
   	Commit() fails Fault,
   	Rollback(),
   	Alive() bool,
   	Close(),
   }

   // Fault is an engine's failure: the HostError a Dialect reads, whether
   // the handle had ended, and whether the session can no longer be used.
   type Fault { Error HostError, Closed bool, Broken bool }
   ```

   Statements take and give `Value` and `Row` directly. `hostArg` and `hostResult` exist only for the Go ABI and do not cross the seam. `Begin`, `Commit` and `Rollback` are the engine's, not `BEGIN` text the pool writes, because the engines differ there: SQLite's `_txlock=immediate` begins with `BEGIN IMMEDIATE`, and PostgreSQL's `COMMIT` of a failed transaction answers the tag `ROLLBACK` with no error ([Transactions](#transactions) 3). Savepoints stay statements (`host.ergo`'s `savepointLine`), as today.

2. **Each name is checked before it is exported.** `Engine`, `Session`, `Fault` and `Pooled` are new exports of `sql`; the first unit greps std and `modules/` for each name and its nearest surface (`sqlite.DB`, `sqltest.Script`) and records what it found in its request, as the rules of 2026-12-11 ask.

3. **`Pooled` is the pool, written once in Ergo, on both routes.** `sql.Pooled(e Engine, dsn string, dialect Dialect) Pool fails ... needs os.Ambient` connects one session (Go's `Open` + `PingContext`: a database that cannot be reached fails here) and is a `DB`. Its rules are `database/sql`'s:
   - an idle list of at most 2 sessions; no cap on open sessions;
   - a statement outside a transaction takes an idle session or connects a new one, and gives it back after;
   - a `Fault` with `Broken` set discards the session; when the statement had not reached the database (the engine says so by failing before it wrote a byte), `Pooled` retries it, at most twice on another idle session and then once on a new one, as `database/sql`'s `maxBadConnRetries` and `alwaysNewConn`;
   - `Begin` holds one session for the transaction; `Commit` and `Rollback` give it back (or discard it, when broken).

   The pool is shared by tasks; its idle list sits behind `std/sync`'s lock. `Pooled` replaces `database/sql`'s pool on the native route, and on the Go route it serves any engine written in Ergo, so the PostgreSQL engine runs on both routes and each route checks the other ([Implementation Units](#implementation-units), `STD-SQL-PG-QUERY`).

4. **The host externs get Ergo bodies that dispatch by name.** The rows follow the Ergo-bodied extern type rule of `std-externs.md`:
   - `runtime/v1/sql.SQLPool` → `sql` `nativePool`: a `Pooled` and the transactions begun on it, by id, as `SQLPool.txs` holds them;
   - `SQLArg`, `SQLResult`, `SQLHostError` → `sql` `nativeArg`, `nativeResult`, `nativeHostError`, plain records of the same fields;
   - `SQLOpen` → `sql` `openBody`, which picks the engine by the driver's name: `postgres` and `pgx` (lib/pq's and pgx's names, so a program written for either opens on the native route) are the PostgreSQL engine; every other name fails as `database/sql` does for a driver no import registered, `Message` `sql: unknown driver "NAME" (forgotten import?)`, which `Open` reads as `Other`;
   - `SQLExec`, `SQLQuery`, `SQLBegin`, `SQLTxExec`, `SQLTxQuery`, `SQLCommit`, `SQLRollback` → their `sql` bodies over `nativePool`.

   `host.ergo` does not change: `Open`, `Exec` and the rest call the same externs and read the same records on both routes.

5. **No registry.** Go's drivers register themselves in `init`; Ergo has no init and no global table. The engines `Open` knows by name are the ones std links. An engine outside std (SQLite, a test engine) is passed as a value: `sql.Pooled(engine, dsn, dialect)` is a `DB` like `Host`, and the program's entry binds it in its context. The engine is therefore in package `sql`: `openBody` must reach it, and `sql` cannot import a package that imports `sql` for `Value` and `Engine`. Its files are `std/sql/pg*.ergo`, unexported.

6. **A C library is linked only by the package that asks for it.** The PostgreSQL engine is Ergo over `std/net`; it adds no C to any build. A SQLite engine is `modules/sqlite`'s: on the native route it implements `Engine` over `c` rows to SQLite's own C (the amalgamation, carried and built by that module), so only a program that imports `modules/sqlite` links it. This is not form (c) of `std-externs.md` (C where the kernel forces it): the module chooses a C library as a dependency, as `sqlight` and `Exqlite` do, and std stays free of it.

## First Engine

1. **PostgreSQL's wire protocol, version 3.0, in Ergo over `std/net`.** `std/net` already has native bodies for TCP and Unix sockets (`std/net/native.ergo`), so the engine is plain Ergo on both routes. It is first because it adds no C library to a user build (Gleam's `pog` and Elixir's `Postgrex` made the same choice), and because `std/sql`'s `Standard` dialect is SQLSTATE, PostgreSQL's own codes. The examples that use SQL today (`examples/atlas`, `examples/board`, `examples/fleet`) go through `modules/sqlite`; they stay on the Go route until `STD-SQL-SQLITE-ENGINE` lands.

2. **Connection string.** Both forms `database/sql` users write: the URL (`postgres://user:password@host:port/db?sslmode=disable`, also `postgresql://`) and the keyword form (`host=/run/postgresql user=app dbname=app`). Unset parts come, as pgx's `ParseConfig` takes them, from `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE`, `PGSSLMODE`, `PGCONNECT_TIMEOUT` and `PGAPPNAME`, then `~/.pgpass`, then the defaults: the first of `/var/run/postgresql`, `/private/tmp` and `/tmp` that holds a socket, else `localhost`; port 5432; the OS user. A host that begins with `/` is a Unix socket directory (`.s.PGSQL.<port>` in it). A host name other than `localhost` waits on name resolution, which `std/net` does not have yet; its failure says so, as `std/net`'s does.

3. **TLS waits on std's TLS.** std has no TLS. `sslmode=disable` connects in plain text. `prefer` and `allow` (pgx's default is `prefer`) connect in plain text only to a Unix socket or a loopback address, where TLS adds nothing; to any other host they fail. `require`, `verify-ca` and `verify-full` fail. Each failure is `Other` with the text `postgres: sslmode=MODE needs TLS, which std does not have yet`. Go would encrypt here; failing is the correct floor until TLS exists, and a silent downgrade is not. TLS is `STD-SQL-PG-TLS`, after std's TLS unit.

4. **Startup.** The StartupMessage carries `user`, `database`, `application_name` when set, `client_encoding=UTF8` and `DateStyle=ISO`. Authentication: trust (`AuthenticationOk`), cleartext password (3), MD5 (5) and SCRAM-SHA-256 (10, 11, 12; PostgreSQL's default since 14). SCRAM is RFC 5802/7677 over `std/sha256`, `std/hmac` and `std/base64`, with PBKDF2 written in Ergo over `hmac.Key` and `hmac.Tag`, and the nonce from std's secure random source. SCRAM-SHA-256-PLUS (channel binding) waits on TLS. MD5 needs an MD5 digest, which std lacks: `STD-MD5` adds `std/md5`. The engine keeps `BackendKeyData` (process id and secret key) for the stop ([Transactions](#transactions) 5) and `ParameterStatus` values; it reads and ignores `NoticeResponse` and `NotificationResponse`.

5. **Statements, as pgx's defaults.**
   - `Exec` with no arguments is one simple `Query` message, so a migration of several statements runs as one, as pgx's `Exec` does; `Affected` is the count in the last `CommandComplete` tag.
   - `Exec` with arguments and every `Query` use the extended protocol on the unnamed statement: `Parse` (parameter types 0) + `Describe` statement + `Sync`, then `Bind` + `Execute` + `Sync`. Two round trips, as pgx on a statement-cache miss.
   - Placeholders are PostgreSQL's (`$1`); the engine rewrites no text, as Go's drivers do not.
   - `Affected` is the last number of the `CommandComplete` tag (`INSERT 0 3` is 3, `UPDATE 2` is 2), 0 for a tag with none (`CREATE TABLE`), as pgx's `RowsAffected`.

6. **Values in text format.** Parameters and results are in PostgreSQL's text format, encoded for the parameter type `ParameterDescription` gives: `Int` decimal, `Float` shortest round-trip (`NaN`, `Infinity`, `-Infinity`), `Bool` `t`/`f`, `Text` as is, `Bytes` as bytea hex (`\x…`) for a `bytea` parameter and as their text otherwise, `Stamp` as ISO 8601 with `+00` and microseconds (PostgreSQL's precision; nanoseconds below a microsecond are dropped by the server on both routes), `Null` as a null parameter. Results decode by the column's type OID, as pgx's `stdlib` scans them into `any`:

   | OID | Value |
   | --- | --- |
   | `int2`, `int4`, `int8`, `oid` | `Int` |
   | `float4`, `float8` | `Float` |
   | `bool` | `Bool` |
   | `bytea` | `Bytes` |
   | `timestamptz`, `timestamp` (read as UTC), `date` (midnight UTC) | `Stamp` |
   | every other type (`text`, `varchar`, `numeric`, `json`, `uuid`, …) | `Text` of the server's text |
   | NULL | `Null` |

   Binary format is faster and is a lowering of the floor, not the floor: `STD-SQL-PG-BINARY` (performance work, so a Gemini unit by the owner's rule of 2026-12-13).

7. **Not in the first engine** (each a line here, none a silent passthrough): `COPY` (a `CopyInResponse` fails the statement as `Other` with the text `postgres: COPY is not supported`, and the engine answers `CopyFail`), `LISTEN`/`NOTIFY` delivery, pipelining, a statement cache, cancel by `context` deadline other than the stop of [Transactions](#transactions) 5.

## Failures and SQLSTATE

1. **An ErrorResponse is a `HostError` with its SQLSTATE.** The engine reads the fields `C` (code) into `Code`, `n` (constraint name) into `Constraint`, and writes `Message` as pgx's `PgError.Error()` does: `SEVERITY: MESSAGE (SQLSTATE CODE)`, with `S` (or `V`) as the severity and `M` as the message. `runtime/v1/sql.hostError` gives the same three fields from pgx today, so `host.ergo`'s `read` and the program's `Dialect` see the same record on both routes. After an ErrorResponse the engine reads to `ReadyForQuery`; the session stays usable (`Broken` false).

2. **`Standard` reads the codes; it does not change.** `23505` is `Unique` (with the constraint), `40001` `Serialization`, `40P01` `Deadlock`, `57014` `Timeout` (a `statement_timeout` or a cancel), any other code `Other` with the code and text kept (laws `StandardReadsSQLState`, `StandardKeepsTheRest`, `std/sql/dialect.ergo`).

3. **Closed is what `database/sql` calls closed.** `Fault.Closed` is set for the three cases `hostError` reads as closed: a statement on a pool that was closed (`sql: database is closed`), a transaction id that has ended (`sql: transaction has already been committed or rolled back`, `ErrTxDone`), and a connection that has ended (`sql: connection is already closed`, `ErrConnDone`). The texts are Go's, so a program that matches on `Closed.Message` reads the same on both routes.

4. **A lost connection is `Other` with no code, and `Broken`.** A read or write that fails (the server went away, a reset, an end of stream inside a message, a message the protocol does not allow) sets `Broken`; `Pooled` discards the session and retries when nothing was sent ([Driver Seam](#driver-seam) 3). What the program sees is `Other{Code: "", Message: ...}`, as pgx gives it a non-`PgError` today. The engine does not invent a class 08 code the server never sent.

5. **Past Go: a failed commit says so.** PostgreSQL answers `COMMIT` in a failed transaction with the tag `ROLLBACK` and no ErrorResponse. pgx reports it as `ErrTxCommitRollback`; the engine fails `Commit` with `Other{Code: "40000", Message: "commit unexpectedly resulted in rollback"}`. `40000` is SQLSTATE's own class for a transaction rollback, so the variant is Go's (`Other`) and the code tells a program what happened where Go's is empty. This is the one change of a failure past Go's, and it is correct: the transaction did roll back.

6. **Engines outside PostgreSQL bring their dialect.** A SQLite engine fills `Code` with SQLite's decimal extended result code, as `modules/sqlite`'s `Dialect` reads it today (`2067` unique, `5`/`6` busy and locked as `Serialization`, `9` as `Timeout`); nothing in `std/sql` changes for it.

7. **The text of a value the server refuses may differ; the variant does not.** pgx refuses some arguments before it sends them (a `Bool` into an `int4` parameter: `unable to encode`); the engine sends the text and the server refuses it (`22P02`). Both are `Other`. A law compares variants and codes the server gives, never the client-side text.

## Transactions

1. **A transaction is one held session.** `hostBegin` takes a session from `Pooled` (as `BeginTx` takes a connection), calls `Session.Begin` (`BEGIN` on PostgreSQL) and gives back a new id, held in `nativePool`'s table as `SQLPool.txs` holds the Go `*Tx`. `hostTxExec` and `hostTxQuery` run on that session; an id not in the table fails `Closed` ([Failures and SQLSTATE](#failures-and-sqlstate) 3).

2. **Commit and Rollback end it on every path.** Both remove the id first, so a second `Commit` or a `Rollback` after `Commit` is `Closed`, as `ErrTxDone`. `Rollback` never fails (`hostRollback` has no failure): it sends `ROLLBACK` and, when that fails, discards the session; a server rolls back a transaction whose connection ends. A failed `COMMIT` ends the transaction and no `ROLLBACK` follows it (`CommitFailureEndsIt`, `docs/spec/stdlib.md`).

3. **A failed transaction does not commit quietly.** After a statement in the transaction failed, PostgreSQL ignores every statement up to the end (`25P02`) and answers `COMMIT` with `ROLLBACK`; `Commit` fails as [Failures and SQLSTATE](#failures-and-sqlstate) 5 says. `Transaction` already rolls back on the body's failure, so only a program that catches a statement's failure inside the body and goes on reaches this, and it learns that nothing was kept.

4. **Savepoints and `Transaction` are unchanged.** `SAVEPOINT`, `RELEASE SAVEPOINT` and `ROLLBACK TO SAVEPOINT` are statements on the held session (`host.ergo`'s `savepointLine`). `Transaction`, the savepoint names and the laws `CommitsOnce`, `RollsBackOnFailure`, `RollsBackOnInterrupt`, `NestedCommitReleases` and `NestedFailureKeepsTheOuter` hold over `sqltest.Script` as today, and over the engine through `Pooled` (`STD-SQL-PG-TX`).

5. **A stop rolls back, as Go's context cancel does.** On the Go route, `BeginTx` runs under the task's context; a stop cancels it, pgx closes the connection, and `database/sql` rolls back; `Rollback` ignores the stop so the exit action still runs. On the native route the session's statements run in the task; a stop of the task while a statement waits on the socket closes the session (`Close`, `Broken`), after sending a `CancelRequest` with the `BackendKeyData` on a new connection so the server stops the statement at once. The server rolls back the transaction of a connection that ends. `Transaction`'s exit action then calls `Rollback`, which finds the id's session closed, removes the id and returns. The stop is observed when the native runtime wakes a task blocked in `ergo_net_read`; until it can, the stop lands at the next message boundary, and `STD-SQL-PG-STOP` names the runtime unit it waits on.

6. **No transaction outlives its pool.** Closing a `Pooled` rolls back and closes every held session; their ids fail `Closed` after.

## Implementation Units

Each unit is under 90 minutes, writes its law first and shows it red at its base. Tests follow AGENTS.md "Tests": a law with the declaration it is about, or a seeded property against a reference; each new law or test names in the package's `testdata/mutants.json` the mutant it kills that nothing kills today. The scripted backend the protocol units test against is Ergo over `net.NewTestHost`'s loopback: it reads the frontend's messages and answers a script, so no PostgreSQL server is needed in any gate.

1. **`STD-SQL-HOST-HAS-NATIVE-ROWS`.** Add the seam (`Engine`, `Session`, `Fault`), `Pooled` and `nativePool`, and the rows of [Driver Seam](#driver-seam) 4 in `std/native.externs` and `std/native.laws`, with `openBody` knowing no engine yet: every name fails `sql: unknown driver "NAME" (forgotten import?)`. Laws: `sql.UnknownDriverAgreesWithGo` (the Go route's `SQLOpen` and `openBody` give the same `hostFailure` for a seeded name); `sql.PooledHoldsOneSessionPerTransaction` and `sql.PooledRetriesBrokenBeforeSend` over a scripted `Engine` in Ergo. Red: `bin/ergo build --native` of a program calling `sql.Open` reports `runtime/v1/sql.SQLOpen` unbound in its reach summary. First check: whether the build closure reaches `sql`'s row bodies when the program imports only `sql` (every existing row names its own package, so it should).
2. **`STD-SQL-PG-FRAMES`.** The frontend and backend messages of [First Engine](#first-engine) 4-5 as Ergo types, with `encode` and `decode`. Property `sql.PgFramesRoundTrip`: seeded messages decode to themselves; a truncated or overlong frame is a `Broken` fault, never a defect. Red: the property names functions that do not exist.
3. **`STD-SQL-PG-DSN`.** The connection string of [First Engine](#first-engine) 2-3: both forms, the environment, `~/.pgpass`, the defaults, the sslmode rule. Property `sql.PgDSNFormsAgree`: a seeded configuration written as a URL and as keywords parses to the same value; law `sql.PgSSLModeNeverDowngrades`: no sslmode but `disable` gives plain text to a non-loopback host. Red: no parser.
4. **`STD-MD5`.** `std/md5` in Ergo (RFC 1321). Law `md5.AgreesWithGo` against `crypto/md5` on the Go route over seeded inputs. Red: no package.
5. **`STD-SQL-PG-STARTUP-AUTH`.** Startup and the four authentications of [First Engine](#first-engine) 4; PBKDF2 over `hmac`. Laws: `sql.ScramMatchesRFC7677` (the RFC's SCRAM-SHA-256 exchange, its one test vector), `sql.Pbkdf2AgreesWithReference` (a seeded property against the definition written as a loop of `hmac.Sum`), and a scripted backend that asks for each method and checks the client's answer. Red: `sql.Open("postgres", …)` against the scripted backend fails `unknown driver`.
6. **`STD-SQL-PG-QUERY`.** `Exec` and `Query` of [First Engine](#first-engine) 5-6, the ErrorResponse of [Failures and SQLSTATE](#failures-and-sqlstate) 1, the lost connection of 4; `openBody` learns `postgres` and `pgx`. Property `sql.PgValuesRoundTrip`: a seeded `Value` encoded for its OID and decoded is itself (a `Stamp` to the microsecond); property `sql.PgEngineRoutesAgree`: the same scripted session run by the engine on the Go route and on the native route sends the same bytes and gives the same rows and failures. Red: the scripted query fails at `Open`.
7. **`STD-SQL-PG-TX`.** [Transactions](#transactions) 1-4 and 6 on the engine. The `Transaction` laws run over `Pooled`(engine, scripted backend); law `sql.PgFailedCommitFails` (the `ROLLBACK` tag is `Other{Code: "40000"}`). Red: `Commit` after a failed statement succeeds.
8. **`STD-SQL-PG-STOP`.** [Transactions](#transactions) 5: a stop while a statement waits sends `CancelRequest`, closes the session, and `Transaction`'s exit action finds it ended. Law `sql.PgStopRollsBack` over the scripted backend, which records the cancel and the closed connection; it waits on the backend's event, never a fixed time. Red: the backend sees no `CancelRequest`. If the native runtime cannot wake a task blocked in `ergo_net_read`, the unit hands back naming that runtime unit.
9. **`STD-SQL-PG-EXAMPLE`.** An example program under `examples/` (a Go layout: `cmd/<name>` binds `sql.Open("postgres", dsn)`; the domain package declares the store's operation type with its laws) that runs against a real PostgreSQL on the workbox, built on both routes; a gap it finds becomes a unit.
10. **`STD-SQL-SQLITE-ENGINE`.** `modules/sqlite` implements `Engine` on the native route over `c` rows to SQLite's C, linked only by that module ([Driver Seam](#driver-seam) 6); `sqlite.Open` becomes `sql.Pooled` of it, keeping its DSN options and dialect. Law: `modules/sqlite`'s existing dialect laws and a seeded property that the Go route (modernc) and the native route give the same rows and failure variants for seeded statements. Red: `examples/atlas` does not build native.
11. **`STD-SQL-PG-TLS`.** `sslmode` `require`, `verify-ca`, `verify-full` and SCRAM-SHA-256-PLUS, after std's TLS unit; until then the rule of [First Engine](#first-engine) 3 stands.
12. **`STD-SQL-GO-ROUTE-RETIRES`.** The Go-free twin deletes its Go counterpart: `runtime/v1/sql` goes, and `host.ergo`'s externs become plain Ergo over `Pooled` on both routes, once nothing calls `sql.Open` with a Go driver. The caller that blocks it today is `modules/sqlite`, whose Go route opens modernc through `runtime/v1/sql`; `STD-SQL-SQLITE-ENGINE` with a Go-route body, or `NB-7`, removes it.

Performance units lower the floor once the engine matches Go, each reserved for Gemini by the owner's rule of 2026-12-13 and each with a measured cost: `STD-SQL-PG-BINARY` (binary format for the OIDs of [First Engine](#first-engine) 6), `STD-SQL-PG-STATEMENT-CACHE` (named prepared statements per session, one round trip on a hit, as pgx's cache), `STD-SQL-PG-PIPELINE` (`Bind`/`Execute` sent with `Parse` when the parameter types are known).
