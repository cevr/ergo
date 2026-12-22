# jsonv

A JSON pretty-printer and a small JSON Schema validator. `jsonv fmt` prints a document indented (two spaces per level, `[]` and `{}` for empty containers), `jsonv min` prints it on one line, `jsonv check SCHEMA [FILE]` names every violation of a schema with its path (`$.tags[2]: want a string, got null`), and `jsonv infer [FILE]` prints the narrowest schema the document keeps. A missing file or `-` reads standard input.

Tag: `default`. It is an original program, not a port. Its goldens were made by running the program and checked by hand; the `fmt`, `fmt-indent-4` and `fmt-tab-stdin` goldens hold one member or element a line, indented by two spaces, four spaces or a tab per level, with `": "` after a key and `[]` and `{}` for empty containers; `min` has no white space at all. A number keeps its text (`1E9` stays `1E9`). The `malformed` case fails at line 3, column 30 (`3:30`).

## Layout

The program is a module of packages (`ergo.mod`: `module jsonv`), in the Go layout:

| folder | what it holds |
| --- | --- |
| `json/` | The JSON layer over std `json`. `value.ergo` (`Kind`, `Get` over std's `json.Value`), `parse.ergo` (`Parse`, std's `Decode` of a `Value` with the depth limit `MaxDepth`, and `Locate`), `print.ergo` (`Compact`, `Indent`, `Quoted`: compact or indented two spaces per level), `laws.ergo` (the drawn `Tree`, `Lawful`, the laws), `tests.ergo`. Pure. The package is named `json` and imports std `json` in its own files as `json`, as a Go package may; the other packages import both, std as `import stdjson json`. |
| `schema/` | The schema language. `schema.ergo` (the union `Schema`, `Infer`, `Join`), `validate.ergo` (`Validate`, `Check`, the union `Violation`, `Describe`, paths), `codec.ergo` (`FromJSON`, `ToJSON`, `BadSchema`), `laws.ergo`, `tests.ergo`. Pure. |
| `app/` | The commands. `documents.ergo` (the contract `Documents`, an operation type with the law `ReadIsRepeatable`, and its failures), `commands.ergo` (the union `Cmd`, the flags, `Parse`), `run.ergo` (`Load`, `Answer`, `Run`). |
| `memory/` | `Shelf`, the in-memory `Documents` for tests. |
| `files/` | `Disk`, the host's `Documents`: a path is read through the `fs.Files` value it holds, `-` through its `io.Stdin` value, kept after the first read. `tests.ergo` drives it over an in-memory file system and a standard input that drains. |
| `cmd/jsonv/` | The binary. `main.ergo` binds the host's `os.Process`, `io.Stdout` and a `files.Disk`, and is the only place that chooses them. Its tests run `app.Run` over a `memory.Shelf`. |

## What it shows

- **A std union for the data, exhaustive `match` for every rule.** std's `json.Value = Null | Boolean | Num | Str | Array | Object` keeps member order, repeated keys and each number's spelling, and is compared with `==`. `Kind`, the printers, `Infer`, `Validate` and the schema codec match its six kinds. `Schema` and `Violation` are unions too, and `Describe` and `PathOf` name every variant, with no `case _`.
- **Typed failures with positions and paths.** `Parse` fails std's `json.Malformed{Offset, Reason}`; `Locate` makes a line and a column from the offset, and `app.Load` turns it into `Malformed{Name, Line, Col, Reason}`. A schema violation carries a path from `$` (`$.home.zip`, `$["a b"]`), and a bad schema names the path in the schema (`$.properties.when.type`). `app.Run` catches each failure by name and turns it into an exit status.
- **Laws.** `json` states five laws (`CompactRoundTrips`, `IndentRoundTrips`, `IndentIsIdempotent`, `CompactIgnoresLayout`, `FailuresPointIntoTheText`), `schema` nine (`AnythingAcceptsAll`, `InferredAccepts`, `JoinAcceptsBoth`, `SchemaRoundTrips`, `OtherKindsAreRejected`, `PathsAreRooted`, `MissingAndBounds`, `IntegersAsJSONSchemaCountsThem`, `BoundsRoundTrip`), and `app.Documents` one, `ReadIsRepeatable`, which `files.Disk` keeps by remembering standard input in a `sync.Ref` its copies share. `ergo test` runs the `json` and `schema` laws over drawn `json.Tree`s, whose strings hold quotes, backslashes, control bytes and invalid UTF-8, and whose numbers are drawn as parts that spell only valid numbers (a std `Num` is made only by `ParseNum` or `IntNumber`, so a law cannot draw one field by field); `json.Lawful` builds the std `Value`. `ergo test` runs `ReadIsRepeatable` over a `files.Disk` whose standard input drains as the host's does; that `check` accepts what `infer` prints follows from `InferredAccepts`, `SchemaRoundTrips` and `IndentRoundTrips`.
- **A contract in the domain, providers named after their dependency.** `app` declares `Documents`; `memory.Shelf` and `files.Disk` provide it; `main` chooses `files.Disk`.

## Run it

```sh
sh scripts/build-ergo.sh
./bin/ergo run examples/jsonv/cmd/jsonv -- fmt examples/jsonv/testdata/kitchen.json
./bin/ergo test examples/jsonv/json
./bin/ergo test ./examples/jsonv/cmd/jsonv --cases examples/jsonv/cases
```

## Cases

`fmt`, `fmt-indent-4`, `fmt-tab-stdin`, `min` (the layouts), `check-ok`, `check-violations`, `check-stdin` (every kind of violation, from a file and from standard input), `bad-schema`, `malformed`, `missing`, `infer`, `usage`, `bad-indent` and `help`.

## Limits found

Each is written up with a repro in the lane's gap file (`gaps-ex-d.md`).

- **G-ex-d-6** (half closed in wf10 J1): the scanner and the `Value` union are std json's now. `schema/codec.ergo` stays a hand codec over std's `Value`: a schema's JSON form is JSON Schema's (`"type"` names the kind), not the derived codec's `"_tag"` form.
- **G-ex-d-8** `jsonv min` of 8 MB is slower and larger than a native JSON tool (`docs/receipts/jsonv.md`); the Go control is pending.
- A required positional argument's `Get` is an `Option` (std-strengths F1, S5a).
- **G-exup-1** (closed in batch 13): `app.Documents.ReadIsRepeatable` runs against `memory.Shelf`. Since fu7a it runs on `files.Disk` too, built field by field: its `fs.Files` is an `fstest.Memory`, its `io.Stdin` an `io.Input` and its `sync.Ref` a new cell. `files/tests.ergo` restates it with a standard input that drains, as the host's does.

Closed in batch 12: G-ex-d-1 (S3: `utf8.RuneText`; the `\U` spelling and `strconv.Unquote` are gone), G-ex-d-2 (L2: `Parse` and its four helpers fail the named row `SyntaxError`), G-ex-d-3 (S1/S3/U: std `strconv.FormatInt`, `utf8.ValidString`, `strings.ToValidUTF8`, `math.Trunc`; the four user externs are gone), G-ex-d-4 (T4: generated strings hold the escapes; `spice` is gone, `QuotedEscapes` keeps the one DEL case the round trip cannot see), G-ex-d-5 (W3: `json.Equal`, `schema.Equal` gone), G-ex-d-7 (`ergo fmt --check DIR`), G-ex-b-3 here (the value rule: `Disk` keeps standard input in a `sync.Ref`, where a copied `Map` no longer shares), and the property tests that restated the laws (V1). Surrogate bounds are hex literals (L1).
