# datafiles

A relay whose settings live in `data/config.json`. The module's `ergo.mod` binds every `.json` file to std datafile's mapper (`map *.json datafile.JSON`), so the check reads the file and `import ../data/config.json` is a package of typed declarations: a record per object (`Config`, `ConfigListen`, `ConfigRoutesItem`), an `Option` for a key that is null or missing in some route, a generated union for the retry list that mixes a word and a count, and `Value`, the whole file. A key the code reads that the file lacks is a check error, not a failure at run time.

- `relay` reads the settings into its own domain: a route's upstream is `Named` or `Dropped` (null in the file), the retry list is matched over the union's variants into `Fixed` or `Never` (law `RetryReadsTheWordAndTheCount`).
- `cmd/datafiles` prints the settings; `datafiles check < FILE.json` runs the same mapper on standard input and prints each Error with its line and column (case `malformed`).
