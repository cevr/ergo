module github.com/cevr/ergo/modules/sqlmap
trust go github.com/cevr/ergo/modules/sqlite
map sqlite/queries/*.sql github.com/cevr/ergo/modules/sqlmap/sqlmap.MapSQLite sqlite/migrations/*.sql
