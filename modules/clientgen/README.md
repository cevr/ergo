# clientgen

An Ergo module of this repository (`modules/`). It generates provider clients from the providers' own API descriptions (wf10 DISTILLED, route C). It reads Smithy 2.0 JSON AST models: AWS's published models, and the patched models distilled's converter writes for other providers.

| Package | What |
| --- | --- |
| `clientgen/smithy` | `Read` a model into typed records (`Model`, `Shape`, `Kind`, `Member`, `Trait`); `Prune` it to named operations and the shapes they reach, leaving out a named list of trait ids; `Write` it back as JSON; `WithProvenance` records where a slice came from in its metadata; `Refusals` lists the trait ids and shape keys it does not read. |
| `clientgen/emit` | `Emit(model, provider)` writes a client package's source: request and output records (with `New<Shape>` constructors, every optional member `None`), an operation type with a law per operation from its HTTP method (GET and HEAD repeatable, PUT and DELETE idempotent), an `Api` over `http.Net` that hands each request to a signer just before it is sent, the model's errors as failure records and its enums as unions with an `Other` variant. `PlanOf` is the binding plan the text is written from. An output read from an XML body (restXml: ListObjectsV2) gets an exported `Decode<Output>(headers, body)` the client calls and `Encode<Output>` for a provider, with its structures as records holding `read<Name>` and `write<Name>`, lists flattened or wrapped as `xmlFlattened` and the list member's `xmlName` say, over the rules in `aws/aws`'s `body.ergo`; a header list is its items joined by ",". An operation it cannot write yet is a typed `Refused` naming the shape, never a skip: a request body, an intEnum or union, a map or blob in a body, a list of lists, an `xmlAttribute` or `xmlNamespace` member, a required body member. `EmitCloudflare` is the second target (`cloudflare.ergo`): a Cloudflare REST-JSON (v4Json) client over `modules/cloudflare/cf`'s `Transport` and `cf.DecodeResult`, with JSON bodies from the model's member keys, path labels escaped by `wire.Label`, query and header puts, deep-query members sent as `member.field`, unions as one-member objects and enums as text, every output record carrying the answer's `result_info` as `Info`, and cf's closed failure union (`cf.AuthError | … | http.RequestFailed`) as the operation's failure row; an operation it cannot write yet is a typed `Refused` (an output header binding, a payload, prefix headers, a timestamp, a blob, a map, an intEnum, a list of lists, a non-structure union variant). |
| `clientgen/api` | `Api`, the module's contract: `Slice` cuts a model file to named operations and writes the slice with its provenance; `Emit` writes a provider's client (`s3`, `r2`, `dns`) into a folder, or with `Mode{Check: true}` compares it. Each failure is typed. `New()` is its provider over the files in force. |
| `clientgen/api/apitest` | The disk in memory the `Api`'s laws run over, at `Generator`, at the hub's client and at the RPC client. |
| `clientgen/api/apiapi`, `apicli`, `apimcp`, `apirpc` | **Generated; do not edit.** The hub, the command line, the MCP tools and Effect RPC over HTTP, by `ergo gen api`, `cli`, `mcp` and `rpc` of `api.Api`. |

Import `clientgen/api` and call `api.Api.Slice` and `api.Api.Emit` under `with context { api.Api: api.New() }`, or run the same calls from the command line below.

The committed slices (`testdata/models`: S3, R2, DNS) are cut by `examples/clientgen` (`clientgen slice <model.json> <out.json> <source> <note> [drop:<trait id>]... <operation id>...`), the one tool for it. That binary is the host of `api/apicli`: it stays in `examples/clientgen/cmd`, chooses the host's files and words each failure. The same binary writes the clients (`clientgen emit [--check] <provider> <slice.json> <dir>`): the S3 client in `modules/aws/s3` is its output, and its case `s3-current` fails when the committed file is not what emit writes (the drift guard until a gen line can run an Ergo program, GEN-TASK).

The emitter writes text from one names table (`write.ergo`), not through std `code`, which reads declarations and has no writer yet (CODE-WRITER). Every std and runtime name is written qualified through its import; `Option`, `Some` and `None` are written bare from that table until a std `option` package exists.

Only pruned model slices for ergo's own infra drivers are committed (owner, 2026-11-20). Each carries its provenance under `metadata["clientgen.provenance"]`: source address and commit, the sha256 of the whole model, the operations kept, the traits dropped, and a note.

## Laws

- `Api.CheckAcceptsWhatEmitWrote`: once `Emit` writes a client, a check of the same folder matches it, file for file.
- `EveryTraitReadOrRefused`: every trait is read (`Known`) or kept by name (`Refused`), never dropped.
- `PruneKeepsClosure`: each kept operation reaches the same shapes in the pruned model as in the whole one, less the dropped traits. A dropped trait appears nowhere, nothing else is kept, and the slice round-trips through Write and Read.
- `WriteReadRoundTrips`: `Read(Write(m)) == m`.
- `EveryMemberIsBound`: each member of a drawn operation's input lands in exactly one place (label, query, header, prefix headers, payload), and each output member is read from exactly one.
- `EmitIsDeterministic`: a drawn model emits the same files twice.
- `BodyListsAreWritten`: a drawn body list is planned flattened exactly when it carries `xmlFlattened`, its items named by the list member's `xmlName` (else `member`), and the client reads and writes it so.
- Tests: `UnionInBodyIsRefused` (a body member of a shape it does not write refuses the operation, naming the shape), `RequiredIsPlain` (a required non-label member is its type, not an Option), `GreedyLabelIsGreedy`.
- `CloudflareEmissionShapes`: a Cloudflare plan writes a body member under the model's JSON key, calls `wire.Label` on a path label's raw path (greedy keeps `/`), sends a deep-query member as `member.field` in the query and never in the body, and writes a required body member with `cf.Field` (an optional one with `cf.Add`).
- `CloudflareEmitIsDeterministic`: `EmitCloudflare` writes the same files twice for one model.
- `CloudflareRefusesUnwritten`: an operation whose output is a header binding (or a payload, a prefix header, a timestamp, a blob, a map, an intEnum, a list of lists, or a non-structure union variant) is a typed `Refused` naming the shape.

The mutant ledger is `testdata/mutants.json`.
