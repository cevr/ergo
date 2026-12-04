# Api: an operation type and its transports

An Api is an operation type with its laws in its domain package ([domain.md](../domain.md) rule 5). `ergo gen api` writes its hub (data and dispatch); transports generate over it: `ergo gen rpc` (Effect RPC over HTTP), `ergo gen cli` (CLI), `ergo gen mcp` (MCP tools) and `ergo gen llm` (LLM tools). `ergo gen schema` writes one type's JSON schema without a hub. Every transport shares `Request` and `Call`.

## ergo gen api

`ergo gen api [--check] DIR.OPTYPE` reads checked `DIR` and writes `DIR/<pkg>api/api.ergo` beside `ergo.gen` (`internal/genmark`: kind, generator, contract import path, contract digest, files digest). Every `ergo gen *` command supports `--check` (fails without writing if files differ) and writes `ergo.gen`; generated files carry no header and only public doc comments, and the formatter and `ergo fix --comments` skip folders with matching marker digests. `ergo gen api` admits `ergo gen rpc` contracts. For `type Pipeline { Submit(c SubmitRun) Receipt fails run.Closed | NoSuchRun, Board() board.View }`:

- `Request = SubmitRequest{C pipeline.SubmitRun} | BoardRequest{} | …`: call data, one variant per op with parameter fields, sent as-is by transports.
- `Op = SubmitOp{} | BoardOp{} | …`: op tag (`<Op>Op` avoids colliding with `Client` functions).
- `Reply = SubmitReply{Value pipeline.Receipt} | BoardReply{Value board.View} | …`: unit ops carry no field.
- `Failure = Closed{E run.Closed} | NoSuchRun{E pipeline.NoSuchRun} | …`: each failure type once, named by type (JSON tag). Colliding names (`run.Closed`, `board.Closed`) are refused naming both; names matching hub or op-derived names (`Rejected`, `SubmitReply`) become `<Name>Failure` (keeping tag). No-failure contracts get `NoFailure{}`, never answered.
- `Outcome = Done{Reply Reply} | Rejected{Failure Failure}`.
- `OpOf(r) Op`; `Name(op) string` (kebab-case: `RunOf` -> `run-of`, command/tool name); `Doc(op) string` (doc comment, or signature); `Schema(op) json.Value` (argument JSON schema).
- `Call(r Request) Outcome needs <pkg>.<OpType>`: invokes `r` on bound provider and returns `Reply` or `Failure`; empty failure row.
- `Client`, `NewClient(inner <pkg>.<OpType>) Client`, `ClientInForce() Client needs <pkg>.<OpType>`: direct in-process provider over concrete invokes without `Outcome` boxing.
- `CheckedClient`, `NewCheckedClient(send own func(r Request) Outcome fails rpc.Transport) CheckedClient`, `<Op>Checked`: erased `Request -> Outcome` invokes validating `Outcome` against the op, failing `rpc.Transport` on a sibling reply or undeclared failure.
- `Values` (one value per op value type), `Given { Values, Failure, Failing }`, `OutcomeOf(r, g) Outcome` (`g`'s failure if `Failing` and in `r`'s row, else `r`'s value).
- Check-time laws (via a `Client` recording requests and answering `g`):
  - `CallIsTheOperation(r, g)`: `Call(r)` calls `r`'s op once with `r`'s args and answers `OutcomeOf(r, g)`.
  - `ClientIsCall(r, g)`: `Client` and `CheckedClient` over `Call` match the bound provider.

`ergo gen rpc`, `cli`, `mcp` and `llm` also write (or `--check`) the hub beside their package.

### Std api and the law Agrees

Std `api` ([stdlib](stdlib.md#api)) provides `Output{Out, Err, Code}`, `ExitOf`, `Exit`, `ExitAs`, `Kebab`, `Shell`, `Completion`, and `Transport[C wire, O wire, F] { Carry(c C, answer own func(c C) O) O fails F }` (`F` is delivery failures, not `O`; omitting `F` = empty). `<pkg>rpc`, `<pkg>cli` and `<pkg>mcp` provide `Wire` and state:

```ergo
law Agrees(r Request, g <pkg>api.Given) { api.Agrees(Wire, r, <pkg>api.OutcomeOf(r, g)) }
```

`api.Agrees(t, c, o)` sends `c` through `t` to an answer recording `c` and returning `o`, asserting `c` arrives once and `t` returns `o` without delivery failure (JSON-compared). Each transport states the law since `Agrees` needs `wired[C]` and `Request` may not be `comparable`. `<pkg>rpc`'s `Agrees` excludes cases whose ints the wire refuses (`fits`). `Agrees` runs in `ergo test`.

## Effect RPC over HTTP

Std `rpc` serves and calls operation types over Effect RPC's HTTP protocol (`effect` 4.1.2 `RpcClient`). `ergo gen rpc` generates server and client from a checked operation type. TypeScript is an HTTP peer only: Go stays the target; no build starts Node, Bun or a TS checker.

## Package rpc

- `Answer[R](r http.Request, mount string, handle own func(tag, payload string) string fails Failed needs R) http.Response needs R | http.Streaming`
- `Serve[R](l net.Listener, limits http.Limits, mount string, handle …) fails http.InvalidLimits needs R | Scheduler`: `http.Serve` with `Answer`
- `Dial(url string) Conn needs Ambient`; `DialWith(url string, header []http.Field) Conn needs Ambient` (appends `header` after Content-Type, dropping any given Content-Type: `RequestHeaderDropsOnlyContentType`)
- `Loopback(handle own func(tag, payload string) string fails Failed) Conn`
- `Call(c Conn, tag, payload string) string fails Failed | Unrepresentable | Transport`
- `Failed { Text string }`; `Transport { Reason string }`; `Malformed`, `Envelope`; `Unrepresentable { Path string, Value string }`
- `Encode[T wire](v T) string`; `Decode[T wire](what, text string) T fails Transport`; `Tagged(tag, object string) string` (adds `"_tag"`); `TagOf(text string) string`
- `Exact`, `ExactUint`, `Under`, `Refuse` (rule 5); `Lost[T](t Transport) T` (`RpcClientError` defect with `t.Reason`); `Die[T](name, message string) T` (defect `{name, message}`)

1. **Answer and Serve.** `Answer(r, mount, handle)` answers `POST mount` and `POST mount/` inside `http.Serve`; `Serve(l, limits, mount, handle)` runs `http.Serve` with `Answer` alone (`http.Limits` required). Before calls: wrong path/method -> 404 (empty body); over `limits.MaxBodyBytes` -> 413; read error -> 400; non-RPC body (`Malformed`) -> 200 with server-wide `Defect` `{name, message}` in the body's framing (`SyntaxError` if invalid JSON, `Malformed` if non-envelope JSON). Each `Request` envelope runs `handle(tag, payload)` in a child task under the request task in `needs R`. Disconnect stops request/call tasks and ends after releases. Caller stop closes listener, stops requests/calls, and joins each.
2. **Serializations.** `Content-Type: application/json` takes one envelope or an array and returns an `Exit` array (with request ids) once all calls end. `application/x-ndjson` takes one envelope per line and streams flushed `Exit` lines via `http.Stream` ([stdlib http](stdlib.md#http) 9) as each call ends; status/header fix before the first line, and write failure stops remaining calls.
3. **Exit.** Value: `{"_tag":"Success","value":V}` (`null` for unit); `Failed{Text}`: `{"_tag":"Failure","cause":[{"_tag":"Fail","error":Text}]}`; defect: `{"_tag":"Failure","cause":[{"_tag":"Die","defect":{"name":N,"message":M}}]}`. `requestId` keeps the sent id token (number or string).
4. **Call.** `Call` posts one `Request` (`application/json`, ids from 0) and reads `Exit`: value text, `Failed` on `Fail`, `Unrepresentable` on `Die` named `Unrepresentable`, and `Transport` on unreachable/dropped connection, non-200 status, `Die` named `RpcError` (from generated `Handle` on non-contract requests), `Interrupt`, server-wide `Defect`/`ClientProtocolError`, or non-RPC body. Other `Die`s re-raise as defects. Stopping the calling task aborts the request and server call.
5. **The int rule.** JS numbers represent ints exactly within ±(2^53-1); Effect RPC refuses ints outside that range at encode/decode: `Exact` and `ExactUint` fail `Unrepresentable{Path, Value}` (`Under` prefixes path). `json` writes exact digits; full-range fields use strings. `Refuse(u)` raises `Die` `{"name":"Unrepresentable","message":…,"path":P,"value":V}`, read back by `Call` as `Unrepresentable`.
6. **Loopback.** `Loopback(handle)` serves `Answer` in memory via `http.NewRecorder()` without sockets or `Ambient`. `handle` runs on a caller child task: caller stop stops `handle` and waits for releases, `testing.VirtualClock` sees the wait ([runtime.md](runtime.md#machines-and-actors), Machines and actors 16), and stop wins over a ready end. `Client`s over `Loopback` run contract laws over the wire ([types.md, Laws](types.md#laws) 10); row-free constructors never pick providers outside `cmd/NAME/main.ergo`.

## ergo gen rpc

`ergo gen rpc [--check] DIR.OPTYPE` writes `DIR/<pkg>rpc` over the hub:

- `wire.ergo`: `Request` (`= <pkg>api.Request`), `<Op>Request` aliases, parameter fields (`key` -> `Key`, JSON key `key`), and `exact<Type>` int walkers.
- `server.ergo`: `Handle(tag string, payload string) string fails rpc.Failed needs <pkg>.<OpType>` (decodes `Request`, checks ints, calls hub `Call`, encodes `Reply` value or tagged `Failure`), `handle(tag, payload, Call)`, and `Wire` (`NewClient(rpc.Loopback(handle(answer)))`).
- `client.ergo`: `Client`, `NewClient(conn rpc.Conn) Client`, and per operation:
  - `<Op>Checked`: op row plus `rpc.Unrepresentable` (only if op carries an int in arg, value, or failure) and `rpc.Transport`. Bad args fail before send; bad returns or server refusals fail with path/value; undeclared failures, wrong-contract replies/failures, and `rpc.Call` `Transport` fail `rpc.Transport` (including server int refusals when op has no int).
  - `<Op>`: op signature (`Client` provides the operation type), turning `Unrepresentable` into `rpc.Refuse(u)` (`Die` `Unrepresentable`) and `Transport` into `rpc.Lost(t)` (`Die` `RpcClientError`).

Server provider defects stay defects in both forms. On the server, an int failure in a value or failure raises `rpc.Refuse` before answering (since `Handle` answers the contract row), read back by `Call` as `Unrepresentable` (rule 4).

TS mapper/loaders omit `<pkg>rpc` checked functions. Wire payloads stay unchanged; a refused int's `Die` adds `path`/`value` fields ignored by `Schema.Defect`.

## ergo gen cli

`ergo gen cli [--check] DIR.OPTYPE` writes `DIR/<pkg>cli/cli.ergo` over std `flag` and the hub. It admits `ergo gen rpc` contracts whose parameters have a CLI form:

- `Request`: `= <pkg>api.Request`.
- `Commands() []flag.Command[Request]`: one command per op (`Name`, `Doc`). Record fields are kebab-case flags by JSON key (`userID` -> `-user-id`); nested records prefix `field.`; multiple record params prefix `param.`. Field flags: string/int/int64 (or defined over one) required; bool switch; plain string/int/bool slice repeated; `Option` of plain string/int or `WireOmittable` (`json.Optional`) of string/int (or defined over one) optional; `WireOmittable` of plain string/int/bool slice optional `-<name>-json` (distinct from empty); fieldless union `flag.Choice` with kebab-case words (`flag.Invalid` on unknown). Non-record string/int/int64/bool params (or defined over one) are positional in order; trailing exact `[]string` is remaining words (`flag.Remaining`, `flag.Rest`; a second `[]string` beside it is refused naming both; `[]string` elsewhere uses JSON). Other params/fields (float, `Map`, union with fields, refined) use `-<name>-json` via std `json` (1 MiB, depth 64; overflow fails `flag.Invalid`) and `json.Encode`. Recursive records are refused naming parameter/field.
- Single-op Apis omit the command name; multi-op `Parse` matches the first arg to build only that command (`Commands()` builds only for help, missing/unknown commands, or completion).
- `Parse(args []string) Request fails flag.Failure` and `Print(r Request) []string` (command, `-name=value`, `--`, positionals with remaining words last). `RoundTrips(r) bool` is `Parse(Print(r)) == r` (`law ArgsRoundTrip(r Request) { RoundTrips(r) }`).
- `Policy { Code, Text, Confirm }` and `Defaults()`: `Code(f <pkg>api.Failure) int` (default 1), `Text(r <pkg>api.Reply) Option[string]` (default `None`), `Confirm(r Request) Option[string]` (default `None`).
- `Run(args []string, p Policy) Output needs <pkg>.<OpType>`: reads `[--json] [--yes] COMMAND ARGS...`, calls hub `Call`, returns `Output` (`= api.Output`). Values print via `p.Text` (absent `--json`), else basic/defined text, else JSON; `--json` forces JSON; units print nothing (`null` with `--json`); failures print tagged JSON with `p.Code` (stderr after `Tag: `, or stdout with `--json`); help exits 0; usage errors (`flag.Describe`) exit 2 ignoring policy; `Confirm` without `--yes` exits 2 naming `--yes`.
- `RunOnTerminal(args, p) Output needs <pkg>.<OpType> | term.Terminal | io.Stderr`: prompts with `prompt.Confirm` when `Confirm` applies without `--yes` (yes runs, no/cancel exits 1, `prompt.NotInteractive` exits 2).
- `Show(o, asJSON, p)` formats as `Run`. `Read(r, out) Outcome fails rpc.Transport` reads `--json` output under `Defaults()` (0: value/`null`; 1: declared failure; bad payload, undeclared failure, or other status fails `rpc.Transport`). `Wire` runs `Print`, `Run(..., --json, Defaults())`, and `Read`.
- `Completion(shell api.Shell) string`: completion script with each command's first doc line.
- Laws: `ArgsRoundTrip`, `Agrees`, `CodeIsThePolicy(r, g, k)`, `TextIsThePolicy(r, g, t)`.

## ergo gen mcp

`ergo gen mcp [--check] DIR.OPTYPE` writes `DIR/<pkg>mcp/mcp.ergo` over std `mcp`, std `rpc`'s JSON, and the hub. It declares:

- `Request`: `= <pkg>api.Request`.
- `Names`: kebab-case tool names in order (`Name`). `Description(name)`: `Doc`.
- `Input(name)`: `Schema`. Single record parameters flatten fields as args; else parameters use JSON keys. Schema follows [types](types.md#codecs) 2: string/bool/int/float -> JSON types; slice -> `items`; tuple -> `prefixItems`; `Map` -> `additionalProperties`; record -> object requiring all keys except `json.Optional`; union -> `anyOf` variants with `"_tag"` `const`; `json.Nullable[T]` -> `anyOf` `T` and `null`; `json.Value` -> any value; refined -> base; by-name pair -> `Wire`; recursive types refused.
- `Call(name, arguments) Request fails mcp.ToolError | mcp.UnknownTool`: bad args fail `ToolError` with decoder reason. `mcp` `Handle` checks `mcp.Conforms` first, returning JSON-RPC "invalid params" without running the tool (`ArgumentsOutsideTheSchemaAreRefused`).
- `Arguments(r) (string, json.Value)`.
- `Answer(r) json.Value fails mcp.ToolError needs <pkg>.<OpType>`: `Show(Call(r))`, returning JSON value (`null` for unit) or `ToolError` with tagged failure JSON. `ReadAnswer(r, called) Outcome fails rpc.Transport` checks block count, JSON, value, and failure tag.
- `Wire` (`api.Transport[Request, Outcome, rpc.Transport]`): `tools/call` via `mcp` `Handle` and `ReadAnswer`; delivery failures fail `rpc.Transport`.
- `Tools() []mcp.Tool needs <pkg>.<OpType>`: binds `Call` and `Answer` to `InForce`. Calling a tool after an enclosing resource `with` ends raises the held-context defect ([rows.md, Context](rows.md#context)); lending a resource ([resources.md, Context ownership as built](resources.md#context-ownership-as-built) 2) keeps it alive for `mcp.Serve`.
- Laws: `ArgumentsRoundTrip`, `ArgumentsFitTheSchema` (`mcp.Conforms`).

The int rule does not apply: MCP JSON writes exact int digits.

## ergo gen llm

`ergo gen llm [--check] DIR.OPTYPE` writes `DIR/<pkg>llm/llm.ergo` over std `llm`, std `jsonschema`, std `rpc`'s JSON ([stdlib.md, llm](stdlib.md#llm)), and the hub. It declares:

- `Request`: `= <pkg>api.Request`.
- `Specs() []llm.ToolSpec`: one per op in order (`Name`, `Doc`, `Schema` encoded once at start via `jsonschema.Encoded`).
- `Parse(c llm.Call) Request fails llm.UnknownTool | llm.BadArguments`: decodes argument text directly into flat parameter record or `Request` variant without intermediate `json.Value` (empty -> `{}`; unknown tool -> `UnknownTool`; bad args -> `BadArguments` with decoder reason).
- `CallOf(id, r) llm.Call`.
- `Result(c, o) llm.Message`: `llm.Result` with value JSON (`null` for unit) or tagged failure JSON with `Failed`.
- `Answer(c) llm.Message needs <pkg>.<OpType>`: `Parse`, hub `Call`, `Result`; failed `Parse` returns a failed `Result` explaining why.
- Laws: `CallRoundTrips`, `CallsFitTheirSpec` (`jsonschema.Conforms`), `SpecsNameEveryOperation`, `UnknownNameIsTyped`, `ResultNamesItsCall`.

## ergo gen fleet

`ergo gen fleet [--check] DIR.OPTYPE` writes `DIR/<pkg>fleet/fleet.ergo` over the hub and `modules/fleet/remote`. Remote actor calls use the same typed call as local calls. It declares:

- `Client`, `Local(inner <pkg>.<OpType>) Client`, `Remote(link remote.Link, cell owner.Cell) Client`.
- `<Op>(client Client, …)` per op: value and row plus `remote.PeerUnreachable | remote.OutcomeUnknown`. Omitting them fails S101; local calls never fail them; wrong-op replies or undeclared failures fail `OutcomeUnknown`.
- `Serve(text string) string fails remote.Malformed needs <pkg>.<OpType>`: decodes `Request` JSON and answers `Outcome` JSON via hub `Call`; bad text fails `Malformed` without running.
- `law Agrees(r, g, fault remote.Fault)`: over `remote.Loopback` under `fault`, matches local call and `OutcomeOf(r, g)` except `PeerUnreachable` (never ran) and `OutcomeUnknown` (ran once, answer lost), checked at check time with a counting `scripted` provider.

`remote.Call` is a resource consumed by `remote.Send` (sent once, no auto-retry); callers match `PeerUnreachable` (not run) or `OutcomeUnknown` (sent, unanswered). `remote.HTTP` routes via fleet bucket owner (`route.Publish`, `POST /call`).

## ergo gen schema

`ergo gen schema [--check] DIR.TYPE` writes `DIR/<pkg>schema/<type>.ergo` (lowercase name) over std `jsonschema` ([stdlib.md, jsonschema](stdlib.md#jsonschema)) without a hub. Its marker lists `subject PATH.TYPE` lines; generating or checking one updates/checks all listed types. Each file declares `TYPE() jsonschema.Schema` (parsed once into package `let`) and `law TYPEValuesFitTheSchema(v <pkg>.TYPE)` (derived codec JSON fits the schema). Schema matches `ergo gen mcp`'s argument mapper. Recursive, operation, generic, and unexported types are refused with reasons.

## TypeScript content mapper and loaders

`ergo tsmap` serves TS 7.1.0-beta's content mapper protocol on stdio (editor buffers as read-only overlays), sharing `internal/tsproj` with `ergo tsmap --emit-js FILE.ergo` to emit Effect RPC groups and schemas (TS `.d.ts` for checking, JS for loading). No Ergo bodies translate to JS; no `.ts` files are checked in.

[tools/ts](../../tools/ts/README.md) supplies Bun/Node/Vite/esbuild loaders and pinned TS/Effect versions. `tsc --runExternalCode` enables the mapper; a runtime loader is required since `tsc` emits no JS for mapped files. Diagnostics use `ergo` (UTF-8/UTF-16 positions); renamed fields use Alias spans, not Verbatim spans.

Field keys follow [Codecs 2](types.md#codecs): TS properties use default projected names (`NodeID` -> `nodeID`), mapped via Effect 4 `Schema.encodeKeys` to encoded keys (`"node_id"`). Colliding defaults (`ID`, `Id`) with distinct explicit keys keep source spelling. Tagged variants, failure schemas, and imported/instantiated records match.

Mapped files export operation types, codec records, and closed unions; machines and records with function/operation-type fields are omitted silently. Unsupported shapes and out-of-profile codec types emit projection diagnostics, never `any`. Reachable imports use private schemas. Cross-file watch is unsupported (restart TS watch on other-file/import edits); runtime loads do not cache.

Schemas follow std `json`: `json.Optional[T]` record fields -> `Schema.optionalKey(T)` (else Absent/Present union); `json.Nullable[T]` -> `Schema.NullOr(T)` (composes under nesting); instantiated field types select forms; `json.Value` -> `Schema.Json`; `float64` -> `Schema.Number` (keeping non-finite strings); `float32` -> projection diagnostic.

## Not yet

- Streams (`RpcSchema.Stream`, `Chunk` envelopes) are not served and stream operations are not generated. Envelopes other than `Request` (`Ack`, `Ping`, `Eof`, `Interrupt`) are skipped (HTTP client abort ends the request). Request headers are not read.
