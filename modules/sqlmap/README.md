# sqlmap

A content mapper, written in Ergo, that types SQLite statements at compile
time against a schema. The schema is the `CREATE TABLE` statements of the
migration steps; the statement is a string literal in the derive. Each
query becomes a record of its parameters, a row type and a `Run` function
that needs `sql.DB`.

```ergo
let steps = []migrate.Step{migrate.Step{Name: "001_users", Stmts: []string{"CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL, bio TEXT)"}}}

type GetUser derive sqlmap.SQLite(steps, "SELECT id, email, bio FROM users WHERE id = :id")

let user = try GetUser{Id: 1}.Run() // Option[GetUserRow]; Bio is Option[string]
```

## The subset

- Schema: `CREATE TABLE t (col TYPE [NOT NULL] [PRIMARY KEY], ...)` with
  `INTEGER`, `REAL`, `TEXT` and `BLOB` columns, on rowid tables.
- `SELECT col, ... FROM t [WHERE col = :p [AND col = :q ...]]`. A query
  that compares the primary key with a parameter gives `Option` of a row,
  any other a slice of rows.
- `INSERT INTO t (col, ...) VALUES (:p, ...)`, which gives nothing. Every
  `NOT NULL` column without a key must be written.
- Parameters are `:name`. A parameter takes the type of the column it is
  compared with or written into; a nullable column makes it an `Option`.

Everything else (another statement, an unknown table or column, a type
outside the four, a `?` or `$` parameter, `STRICT`, `WITHOUT ROWID`, a
table constraint) is a diagnostic at the bytes it is about, inside the
string literal or the migration step. Nothing is passed to SQLite unchecked.

`modules/sqlmap/sqlite` proves the mapped queries on an in-memory SQLite
through `modules/sqlite`: what an insert writes reads back by key and by a
plain column, `NULL` and every byte value included.
