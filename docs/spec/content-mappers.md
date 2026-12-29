# Content mappers

Status: **implemented**: `std/content` defines the pure capability-free `ContentInput -> MappedErgo` contract (`SourceSpanMap`, `MapperDiag`, `Plan`), unifying `ergo.mod` `map` file-asset imports and inline `type T derive E` expansions via `internal/stage0/contentmap` and `internal/stage0front`; `lawcache` keys inputs + canonical mapper semantic digests without origin line shifts, `SourceSpanMap` remaps asset/companion/inline diagnostics cleanly, `std/regex` dogfoods the contract with zero compiler privilege, and `ergo inspect mappers` prints generated declarations and spans.

A **content mapper** is a pure, capability-free Ergo function evaluated at check time that maps `ContentInput` bytes into in-memory Ergo declarations (`MappedErgo`), a byte-span `SourceSpanMap`, and `MapperDiag` diagnostics. One contract serves both **file-level asset imports** and **inline derived types** (`type T derive <mapper>(...)`), stored only in memory and `lawcache`, compiled via standard `syntax`/`check`/`facts`/`lower`, with zero privilege difference between `std` and user packages.

## Core contract

Every content mapper implements one pure contract over closed inputs and total outputs.

```ergo
type AssetOrigin =
	| FileAsset{Path string, Package string}
	| InlineDerive{Package string, File string, Target string, Line uint32, Col uint32}

type CompanionAsset {
	Path  string,
	Bytes []byte,
}

type ContentInput {
	Target     string,
	Origin     AssetOrigin,
	MediaKind  string,
	Bytes      []byte,
	Companions []CompanionAsset,
}

type SourceSpan {
	Start uint32,
	End   uint32,
}

type SpanMapping {
	Generated SourceSpan,
	Companion Option[uint32],
	Source    SourceSpan,
	Label     string,
}

type SourceSpanMap {
	Entries []SpanMapping,
}

type DiagSeverity = Error{} | Warning{}

type MapperDiag {
	Severity  DiagSeverity,
	Companion Option[uint32],
	Span      SourceSpan,
	Code      string,
	Message   string,
	Hint      string,
}

type MappedErgo {
	Source   string,
	Spans    SourceSpanMap,
	Diags    []MapperDiag,
	Digest   []byte,
}

type Mapper = func(ContentInput) MappedErgo
```

1. **Mapper signature.** Ordinary exported or unexported function `func(ContentInput) MappedErgo` (or registered `Mapper` value); requires no macro syntax, plugin binary, or special keyword.
2. **Closed companions over ambient discovery.** Mappers receive only `ContentInput`; required companion files arrive explicitly in `Companions`, sorted canonically by path (`compiler/driver/discover.ergo`, law `DiscoverAssetSortsCompanionsCanonically`). Directory scans and ambient host reads are forbidden.
3. **Total span bounds and monotonicity.** Every `SourceSpanMap.Entries` element satisfies `0 <= Generated.Start <= Generated.End <= len(Source)` and `0 <= Source.Start <= Source.End <= len(OriginBytes)` (`ContentInput.Bytes` when `Companion` is `None`, else `Companions[i].Bytes` for `Some{Value: i}`). Entries are sorted by `Generated.Start` and disjoint (`prev.Generated.End <= next.Generated.Start`). Out-of-bounds spans or companion indices fail check at the mapper binding or derive site.
4. **Error termination before frontend parsing.** If `MappedErgo.Diags` contains any `Error`, the compiler reports them at their mapped `SourceSpan` and skips parsing `MappedErgo.Source` (`One mistake, one diagnostic`).
5. **In-memory synthesis only.** Mapped declarations exist only in compiler memory and `lawcache`; builds never write generated `.ergo` or `.go` files to package directories.
6. **Inspection through `ergo inspect`.** `ergo inspect` (text and JSON) prints synthesized declarations, signatures, `fails`/`needs`/`given`/`gives`/`keeps`/`where` contracts, derived laws, active `lawcache` key, and `SourceSpanMap` provenance.

## Registration and invocation

File-level asset imports and inline `type T derive <mapper>(...)` use the same check-time evaluator over `ContentInput`.

```ergo
import "./queries/users.sql"
import "std/regex"
import "acme/ids"
import "acme/sql"

type Date derive regex.Pattern("^(?P<year>[0-9]{4})-(?P<month>[0-9]{2})-(?P<day>[0-9]{2})$")
type Ticket derive ids.Fixed("TK", 6)
type ActiveUser derive sql.Query("SELECT id, email FROM users WHERE id = $1 AND bio IS NOT NULL")
```

1. **File-level asset imports.** `ergo.mod` binds a file extension/pattern to a pure mapper and ordered companion patterns (e.g. `*.sql` -> `sql.MapFile` with `schema/*.sql`). Importing by relative or module path validates in-module resolution, builds `ContentInput` with `Origin = FileAsset{...}`, runs the mapper, and checks the output as an imported Ergo package named after the file stem unless aliased.
2. **Inline derived mapping.** In `type T derive E`, `E` evaluates as a closed check-time constant returning a plan pairing a `Mapper` with its payload (`Target: "T"`, `Origin: InlineDerive{...}`, `MediaKind`, `Bytes`, plus module companions), executing the same evaluator and binding declarations in `T`'s package.
3. **One pipeline for both forms.** `FileAsset` and `InlineDerive` share one evaluator, budget checker, `lawcache` store, frontend pass (`syntax`, `check`, `facts`, `lower`), and `SourceSpanMap` resolver.
4. **Package namespace and name hygiene.** File-level imports use a synthetic module namespace obeying capitalization visibility ([grammar.md](grammar.md#visibility)). Inline `type T derive E` binds in `T`'s package, must declare `T` (plus `T`-prefixed helpers like `ParseT`, `FindT`, `TMatches`, `TAccepts`), and participates in package name collision checks.
5. **Reproducible origin offsets.** For inline string literals, `SourceSpan` covers the decoded UTF-8 byte range inside the literal so diagnostic columns land directly on the offending character with related info on the `derive` declaration.

## Pure evaluation, budgets, and hermeticity

1. **Zero capabilities at check time.** A mapper and its transitive callees must have an empty `needs` row (`pure`). Accessing `fs`, sockets, clock, randomness, env, processes, or actors fails check naming the mapper and disallowed callee.
2. **No foreign Go escape hatches.** Mappers cannot call `import go` at check time, and they reach an `extern` only where the deterministic pure Ergo check-time evaluator runs it: a std extern the evaluator has a native for, or one whose `native.externs` row names an Ergo body (form (a) of [std-externs](../specs/native-backend/std-externs.md)), which the evaluator runs from the rows the check read once from std's table. An extern with a `c` or `t` row, an acquire row, no row and no native, or one that needs a capability fails check naming the mapper and the extern. A file asset's mapper is walked for purity before it runs: the walk takes an extern with a row through its Ergo body, under the same rule, so a body that reaches a refused declaration refuses the extern at the mapper, naming the chain. Importing a std package is never refused by itself; only the declarations the mapper reaches are judged.
3. **Deterministic semantics across hosts.** Map iteration follows insertion order, integer arithmetic has fixed widths (unsigned wraps, signed past its type is a defect that fails the mapper: [types.md, Integer overflow](types.md#integer-overflow), designed; it wraps today), string indexing/slicing uses UTF-8 bytes, and no pointer addresses or nondeterministic order may enter `MappedErgo.Source` or `Digest`. Outputs are byte-identical across hosts.
4. **Finite resource budgets.** Every invocation enforces wall-clock-independent compile-time limits:
   - **Step budget**: max evaluator operations (default `1_000_000` steps).
   - **Recursion depth**: max call stack frames (default `128` frames).
   - **Input and output byte budgets**: bounded `ContentInput` size and `MappedErgo.Source` length (default `2 MiB` each).
   - **Artifact budget**: bounded `SourceSpanMap.Entries` and `Diags` counts.
   Exhaustion stops cleanly, reports the limit and active frame at the import/derive site, and never falls back to host execution.
5. **Stratified dependency order and cycle detection.** Package and asset edges resolve first: a mapper's package cannot transitively import an asset or derived type it evaluates, nor may derives/assets depend recursively on themselves. Cycles fail with a diagnostic listing every edge (`A -> B -> A`).

## Caching and incremental invalidation

1. **Content-addressed cache key.** Valid runs compute `MapperCacheKey` in `lawcache` (`laws/v1/`) from: `CompilerBuild` (frontend/evaluator identity), `MapperSemanticDigest` (structural hash of canonical checked IR of the mapper and transitive pure callees, ignoring comments/whitespace/positions), `Target`, `MediaKind`, `BytesDigest` (`ContentInput.Bytes` hash), and `CompanionDigests` (ordered `(Path, BytesDigest)` hashes).
2. **Rebasing origin metadata.** `SourceSpanMap` stores offsets relative to `ContentInput.Bytes` and `Companion` indices; `AssetOrigin` attaches at binding time. Editing lines/comments above an inline `derive` keeps the cache key unchanged and reuses cached `MappedErgo.Source` and IR while updating reported line/column.
3. **Precise invalidation.** Changing asset bytes, companions, mapper/callee semantics, or compiler build invalidates the key; comment or formatting edits inside the mapper keep `MapperSemanticDigest`.
4. **Never cache non-deterministic or aborted runs.** Budget exhaustion, cycles, invalid `SourceSpanMap` bounds, or evaluator rejections never enter `lawcache`; only complete, bounds-verified `MappedErgo` outputs (including valid asset `MapperDiag`) are cached.
5. **Export cutoff propagation.** Once `MappedErgo.Source` passes typechecking, identical package exports stop downstream invalidation at export cutoff.

## Source-mapped compiler pipeline and diagnostics

1. **Ordinary frontend compilation.** When `MappedErgo.Diags` has no errors, `MappedErgo.Source` runs verbatim through `syntax.Parse`, `check` (records, unions, `fails`/`needs`, borrows, exhaustive `match`, `derive Provider(...)`), `facts` (`given`/`gives`/`keeps`/`where`, [facts.md](facts.md#facts), [facts.md](facts.md#record-invariants)), and `lower` (native Go with `ERGO_FALLBACK=off`, no text fallback).
2. **One mistake, one diagnostic.**
   - **Asset error (`MapperDiag`)**: Reported at the mapped asset byte range (e.g. `queries/users.sql:14:9`) or UTF-8 column of an inline literal, with one related frame at the `import`/`derive` site; `MappedErgo.Source` is not parsed.
   - **Generated-code error (mapper defect)**: Ill-typed/invalid generated code maps its AST span via `SourceSpanMap` to the asset span, blames the mapper declaration, and shows the synthetic snippet in `ergo inspect`.
   - **Caller misuse**: Caller type, capability, or unhandled-`fails` errors point at the caller with one related location via `SourceSpanMap` to the defining parameter, column, or capture.
3. **End-to-end provenance.** Lowered panic/defect traces, law counterexamples, and `ergo inspect` preserve resolved `FileAsset` or `InlineDerive` origins.

## Zero std privilege and separation from Provider derives

1. **Zero privilege for `std/regex`.** `regex.Pattern` uses the identical public `ContentInput -> MappedErgo` contract and evaluator as user mappers (`sql`, `ids`, `graphql`, `csv`, `route`); no compiler pass checks `"std/regex"` or `"Pattern"`.
2. **Retirement of privileged pattern plans.** Special-cased `internal/stage0/regexpplan`, `derive.Native` IR bypasses, and `TypePlan` constructors (`Record`, `Union`, `Optional`, `List`, `Refine`) are retired in favor of mappers emitting real `type`, `where`, `func`, and `law` declarations ([facts.md](facts.md#record-invariants)).
3. **Equal optimization and diagnostic rights.** User mappers emit ordinary Ergo compiled via standard `lower`, yielding identical native code quality, `ergo test` law execution, and source-mapped diagnostics as `std/regex`.
4. **Separation from `Provider(...)` capability derives.** `type T[S] derive Provider(Of[S](), Of[F](), Of[N]())` (e.g. `testing.Script[S]`, `testing.Faulty[S]`, `testing.FuncProvider[S]`) inspects capability operations inside the checker ([patterns.md](patterns.md#provider-plans)) rather than mapping external bytes to Ergo text.

## Concrete examples

### Example 1: SQL-first typed query compilation (Reylo style)

Companion schema `db/schema.sql` (`users` with `id`, `email`, nullable `bio`, `role CHECK (role IN ('member', 'admin'))`) and primary asset `queries/users.sql` (`GetUser :one`, `CreateUser :exec`):

```ergo
// Synthesized in-memory MappedErgo.Source from sql.MapFile:
type Role = Member{} | Admin{}
type QueryErr = NotFound{} | ConstraintViolation{Detail string} | DecodeErr{Column string}
type UserRow { Id int64, Email string, Bio Option[string], Role Role }
type DB capability {
	QueryOne(sql string, id int64) Option[UserRow] fails QueryErr
	Exec(sql string, email string, bio Option[string], role Role) () fails QueryErr
}
func GetUser(id int64) Option[UserRow] fails QueryErr needs {DB} {
	return DB.QueryOne("SELECT id, email, bio, role\nFROM users\nWHERE id = $1;", id)
}
func CreateUser(email string, bio Option[string], role Role) () fails QueryErr needs {DB} {
	return DB.Exec("INSERT INTO users (email, bio, role)\nVALUES ($1, $2, $3);", email, bio, role)
}

// Inline derive with checked non-null predicate:
type ActiveUser derive sql.Query("SELECT id, email, bio FROM users WHERE id = $1 AND bio IS NOT NULL")
```

Selecting a missing `bogus_col` emits one `MapperDiag` at `queries/users.sql:2:12` ("column bogus_col does not exist on table users; companion db/schema.sql:1:1") with related site at the `import`, skipping parsing.

### Example 2: Zero-privilege `regex.Pattern` and userland `ids.Fixed`

```ergo
import "std/regex"
import "acme/ids"
type Date derive regex.Pattern("^(?P<year>[0-9]{4})-(?P<month>[0-9]{2})-(?P<day>[0-9]{2})$")
type Ticket derive ids.Fixed("TK", 6)
```

Both run the identical evaluator: `regex.Pattern` emits `Date`, `ParseDate`, `FindDate`, `DateMatches`, `DateAccepts` laws with literal byte-offset errors; `ids.Fixed` emits `type Ticket { raw string }`, `where ValidTicket(it)`, `ParseTicket`, `FormatTicket`, and `law TicketRoundTrip`.

## Data files

`std/datafile` types a data file as a package of declarations ([stdlib](stdlib.md#datafile)). A module binds a format to its mapper with a map line that names the std function as an import names a std package: `map *.json datafile.JSON` (`examples/datafiles`). The core is format-free: a format's mapper reads its bytes with its codec's Reader, `datafile.TreeOf` walks any Reader the prelude declares into a `Tree`, and `datafile.Emit` writes the source. JSON is the first format; YAML and TOML read through their own Readers into the same walk.

1. **Value.** The file's package declares `Value`, a package-level `let` of the whole file: `config.Value.Listen.Port`. A mapped package admits a `let`, so no function call stands between a use and the value.
2. **Kinds.** Ergo has no literal types, so Motherload's "as const" becomes the nearest closed Ergo type. A string is `string`, a boolean `bool`; a number with no fraction or exponent that fits int64 is `int`, any other number `float64`, and an int joined with a float `float64`. A number past float64 is an Error at its path.
3. **Objects.** An object is a record whose fields are the keys in file order, named from the file stem and the path of keys: `Config`, `ConfigListen`, a list's elements `ConfigRoutesItem`. A name a type already has gets the least number from 2 after it. A key's field name (`datafile.FieldName`) is its ASCII letters and digits with each run begun in upper case (kebab, snake and spaces become CamelCase), `F` before a leading digit, and `Field` for a key with neither; the key's own text stays in the field's doc comment. Two keys of one object shape that give one field name, a key repeated in one object among them, are one Error each (code `datafile-field`) naming both keys, at the second key's first spelling in the file.
4. **Lists and joins.** A list is a slice of the join of its elements (`datafile.Join`, a semilattice up to the order of the fields: `ShapeJoinIsIdempotentCommutativeAndAssociative`). Objects join field by field; a key absent or null in some element is an `Option` of the field's type, and a null anywhere makes the value an `Option`. Kinds that do not join (a string with a number, an object with a list) are a generated union with one variant record per kind present: `ConfigRetryItem = ConfigRetryItemText | ConfigRetryItemInt`, each variant `{ Value T }`, a list's `{ Items []E }`, and the object's the record itself.
5. **No kind.** Null alone and the empty list have no element type: they are `datafile.Nothing`, a unit-like record (a key only ever null is `Option[datafile.Nothing]`, `[]` is `[]datafile.Nothing`), and the generated source imports `datafile` only then. An Error was the other choice; it would refuse `"tags": []`, which a config holds every day, so every value maps (`EveryValueFitsItsShape`, which also holds that every value fits its own shape; `FitsSurvivesAJoin` that it fits any join of it).
6. **Syntax errors.** A text that is not one JSON value is one Error (code `datafile-syntax`) whose span starts at the byte where std json's reader failed, a byte long or empty at the end of the file, with the line and the byte column in its message (`not JSON at line 3, column 14: no comma or closing bracket`), and `MappedErgo.Source` is empty. A UTF-8 byte order mark is passed over.
7. **Spans.** The generated source maps as one entry onto the whole file; a declaration is not yet mapped to its key.
8. **Cost.** Mapping is check-time evaluation under the mapper budget of 1,000,000 steps. Measured on the Go route on 2026-12-20 (`ERGO_LAWCACHE=off ergo inspect mappers`, a cache miss), the files of `examples/datafiles/testdata`: `config.json` (15 lines) 39,460 steps, `secrets.env` (4 lines, 2 names) 19,405, `service.toml` (16 lines) 15,687, `pipeline.yaml` (10 lines) 32,175, `stages.yaml` (3 documents, 9 lines) 25,399, `hosts.csv` (4 rows) 10,268, `owners.tsv` (4 rows) 10,847, `motd.txt` (2 lines) 1,489, `release.md` (frontmatter of 7 lines) 25,604, `health.jsonc` (7 lines) 9,485, `backoff.json5` (7 lines) 14,888; a generated 200-line JSON file of 39 objects 274,442.

The formats and their mappers, each bound by a map line `map *.EXT datafile.MAPPER` (`examples/datafiles/ergo.mod` has one of each, and the example imports a file through each):

| Extension | Mapper | Read by | The mapped package declares |
| --- | --- | --- | --- |
| `.json` | `datafile.JSON` | std json's Reader | `Value`, the whole file, and a record per object shape (items 1 to 5) |
| `.jsonc` | `datafile.JSONC` | std json's `ParseJSONC` (comments, trailing commas) to strict JSON | as `.json` |
| `.json5` | `datafile.JSON5` | std json's `ParseJSON5` to strict JSON | as `.json`; `Infinity`, `-Infinity` and `NaN` are the strings std json writes for them |
| `.toml` | `datafile.TOML` | std toml's Reader | as `.json`; a table's keys in the reader's sorted order, a date or time the string std toml writes |
| `.yaml` | `datafile.YAML` | std yaml's Reader | as `.json`; a file of several documents is the list of them, a stream of none `Null` |
| `.csv` | `datafile.CSV` | std csv's `ReadAllWith`, a comma | `Value`, a slice of one record whose fields are the header's names, each a `string`; a row of another field count than the header's is one Error at its first byte |
| `.tsv` | `datafile.TSV` | as `.csv`, a tab | as `.csv` |
| `.txt` | `datafile.TXT` | the bytes as written | `Value`, the whole text as one `string` |
| `.md` | `datafile.Markdown` | std markdown's `SplitFrontmatter`, the frontmatter by `datafile.YAML` | `Md`, the body as one `string`, and `Frontmatter`, typed as YAML, when the file has frontmatter |
| `.env` | `datafile.Env` | std config's `ParseEnvFile` | the record of the names (one `string` field each, in file order), `Names`, `Missing` and `Load() … fails Missing needs os.Process`, which reads each name from the environment; no value of the file |

Where Ergo differs from [Motherload](https://github.com/colinhacks/motherload): Ergo has no literal types, so a value is a record of closed types, not an `as const` literal type (item 2); a multi-document YAML file is a list of its documents' joined shape, where Motherload gives a tuple (Ergo has no tuple type of a file's length); a `.env` import in Motherload loads the file's values into `process.env` at run time, where Ergo's values never reach the generated source, which names the variables and reads them from the process's environment through `os.Process` (a `.env` file holds secrets), and a name repeated in the file is refused; JSON5's non-finite numbers are strings, since a JSON number and `float64` text cannot spell them.

## Required laws and verification properties

1. **Determinism.** Equal `(CompilerBuild, MapperSemanticDigest, Target, MediaKind, Bytes, CompanionDigests)` always yields byte-identical `MappedErgo.Source`, equal `SourceSpanMap`, and equal `MapperDiag` across OS/architectures.
2. **Cache soundness and exact invalidation.** `lawcache` hits iff all key fields match; mutating bytes, companions, mapper/callee semantics, or compiler build invalidates, while unrelated edits preserve hits; aborted/invalid runs never cache.
3. **Span bounds and origin round-trip.** Every `SourceSpanMap` entry lies within `[0, len(Source))` and `[0, len(OriginBytes))`; generated-code diagnostics resolve monotonically back to the asset/companion span with the import/derive as related site.
4. **Cycle termination.** Cycles across file imports, inline derives, and companions always terminate with a cycle diagnostic before emission or caching.
5. **Zero-privilege equivalence.** `std/regex` runs under identical capability checks, budgets, cache keys, frontend passes, and diagnostics as userland mappers.

## Prior art

Adopts TypeScript 7.1's in-memory mapped assets without host plugins, Reylo/`sqlc`'s schema-typed SQL generation without live DB probes (`sqlx`) or unsafe native proc-macros (Rust), and unifies DSL literals (Elixir sigils, Effect Schema) into pure, source-mapped, law-generating Ergo. Data files follow [Motherload](https://github.com/colinhacks/motherload) (TypeScript 7.1 content mappers for JSON, YAML, TOML and more, read at `46ef67e`): a data file parsed at check time imports as typed declarations, and its syntax error stands at the data file's position in UTF-8 bytes; Ergo has no literal types, so a value is a record of closed types rather than an `as const` literal type.
