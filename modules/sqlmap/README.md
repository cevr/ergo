# sqlmap

A content mapper, written in Ergo, that types SQLite statements at compile
time against a schema. The schema is the `CREATE TABLE` statements of the
module's migration files (or inline `migrate.Step` values); each query
becomes a record of its parameters, a row type and a `Run` function that
needs `sql.DB`.

## File form

An `ergo.mod` map line names the query files, `sqlmap.MapSQLite`, and the
migration files as companions:

```
map sqlite/queries/*.sql github.com/cevr/ergo/modules/sqlmap/sqlmap.MapSQLite sqlite/migrations/*.sql
```

In `sqlite/queries/users.sql`, each query is headed by `-- name: Name`:

```sql
-- name: AddUser
INSERT INTO users (email, bio) VALUES (:email, :bio);

-- name: GetUser
SELECT id, email, bio FROM users WHERE id = :id;
```

Importing the file gives a package with those queries and `Migrations []migrate.Step`
built from the same migration files:

```ergo
import ./queries/users.sql

let user = try users.GetUser{Id: 1}.Run() // Option[users.GetUserRow]; Bio is Option[string]
```

## Inline form

An inline derive types one SQL string literal against `[]migrate.Step`
(such as `users.Migrations`):

```ergo
type GetUser derive sqlmap.SQLite(users.Migrations, "SELECT id, email, bio FROM users WHERE id = :id")

let user = try GetUser{Id: 1}.Run() // Option[GetUserRow]; Bio is Option[string]
```

## The subset

- Schema: `CREATE TABLE t (col TYPE [NOT NULL] [PRIMARY KEY], ...)` with
  `INTEGER`, `REAL`, `TEXT` and `BLOB` columns, on rowid tables. Down
  migration markers (`-- migrate:down`, `-- +goose Down`, `-- +migrate Down`)
  are refused.
- `SELECT col, ... FROM t [WHERE col = :p [AND col = :q ...]]`. A query
  that compares the primary key with a parameter gives `Option` of a row,
  any other a slice of rows.
- `INSERT INTO t (col, ...) VALUES (:p, ...)`, which gives nothing. Every
  `NOT NULL` column without a key must be written.
- Parameters are `:name`. A parameter takes the type of the column it is
  compared with or written into; a nullable column makes it an `Option`.

Everything else (another statement, an unknown table or column, a type
outside the four, a `?` or `$` parameter, `STRICT`, `WITHOUT ROWID`, a
table constraint, an unnamed or duplicate query, a cardinality marker on
`-- name:`) is a diagnostic at the bytes it is about, inside the `.sql`
file, the string literal or the migration file. Nothing is passed to SQLite
unchecked.

`modules/sqlmap/sqlite` proves the mapped queries on an in-memory SQLite
through `modules/sqlite`: what an insert writes reads back by key and by a
plain column, `NULL` and every byte value included.
