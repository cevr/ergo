# cloudflare

An Ergo module of this repository (`modules/`): the distilled Cloudflare REST-JSON v4 envelope codec, typed error-code dispatch, cursor pagination extraction, and bearer-token `http` transport foundation; the generated R2 bucket and DNS record clients over it; and an in-memory account the clients' laws run over.

| Package | What |
| --- | --- |
| `cf` | `ApiError`, `ResultInfo`, `Envelope[T]`, the closed failure union (`AuthError | RateLimited | NotFound | Conflict | ValidationError | ServerError | MalformedEnvelope`), `DecodeEnvelope[T]`, `EncodeEnvelope` (a result string), `EncodeErrorEnvelope`, `NextCursor`, `BearerHeader`, `BearerCredential`, `BearerTransport`, `NetTransport`, and the `Transport` operation type with its `BearerHeaderAndEnvelopeRoundTrip` law. `body.ergo` is the v4Json body reader and writer (`Body`, `Object`, `Pair`, `Text`/`Int`/`Float`/`Bool`/`Value`, `Add`/`AddList`/`Field`/`ListField`, `MemberOf`/`FieldOf`/`ListMemberOf`/`RequiredListOf`, `Single` for a union value, `DecodeResult` and `EncodeResult`/`EncodeCursor`/`EncodeResultInfo`) and `request.ergo` the query and header putters and `Label`; `outcome.ergo` is `SameOutcome`, the comparison the generated clients' repeatable and idempotent laws use. |
| `r2` | Generated: the R2 bucket client (`CreateBucket`, `GetBucket`, `DeleteBucket`, `ListBuckets`) over a `cf.Transport`, from `modules/clientgen/testdata/models/r2.json` by `clientgen/emit`'s `EmitCloudflare`. Its output records carry `Info`, the answer's `result_info` (the list's next cursor). |
| `dns` | Generated: the DNS record client (`CreateRecord`, `ListRecords`, `DeleteRecord`) the same way, from `testdata/models/dns.json`: a record is the union arm of its type (`ARecord`, `TXTRecord`, ...), a listing is an array of such arms and a page (`page`/`per_page` in `Info`). |
| `memory` | In-memory `cf.Transport` provider (`Memory`), `Handler` middleware checking `Authorization: Bearer <token>`, request recording (`Requests`), and `onMemory` law context. `cloud.ergo` is an in-memory account (`Cloud`) answering the R2 bucket and DNS record routes as v4Json envelopes, with Cloudflare's refusals (404 `NotFound`, 409 `Conflict`, 400 `ValidationError`); `clients.ergo` binds `onClients` for the generated clients' own laws and holds the laws that drive each operation's wire path. |

## Generated files

`r2/r2.ergo` and `dns/dns.ergo` are written by `emit.EmitCloudflare` and by nothing else; `gencf`, the harness that names the two providers and runs it, is the emitter's caller and is not in the repository yet (its home is the clientgen binary's provider table and a drift case per client, the follow-up to this module's wave). Their header names the model slice and its sha256.

## Laws

- `Transport.BearerHeaderAndEnvelopeRoundTrip`: sending an encoded envelope payload through any `Transport` provider delivers the `Authorization: Bearer <token>` header to the server and decodes the response envelope and `result_info.cursor` back unchanged.
- `DecodeEnvelopeSuccessRoundTrips`: encoding and decoding a typed result and optional `ResultInfo` round-trips identically.
- `DecodeEnvelopeSuccessFalseFails`: an HTTP 200 response with `success: false` never succeeds and dispatches a typed failure.
- `DecodeEnvelopeErrorDispatch`: HTTP status codes and Cloudflare numeric error codes map deterministically to `AuthError`, `RateLimited`, `NotFound`, `Conflict`, `ValidationError`, `ServerError`, or `MalformedEnvelope`.
- `DecodeEnvelopeEmptyErrorsFallback`: non-2xx responses with empty `errors` arrays or empty bodies produce a non-empty fallback message without panicking.
- `NextCursorExtractsNonEmpty`: `NextCursor` yields `None` when `result_info` or `cursor` is absent or empty, and `Some{cursor}` otherwise.
- `BearerTransportAttachesAuthAndForwards`: `BearerTransport` attaches `Authorization: Bearer <token>`, `Accept: application/json`, and JSON `Content-Type`, while `BearerCredential` binds the bearer header on `http.Net`.
- `MemoryRecordsAuthorizedRequests`: `memory.Memory` records every authorized request and rejects unauthenticated requests with HTTP 401 `AuthError`.
- `EncodeResultDecodes`, `EncodeCursorKeepsTheCursor`: a `cf.Body` read from an `EncodeResult` (or `EncodeCursor`) envelope is the body written, and its `result_info` carries the cursor.
- `LabelDecodes`, `PutIsOrdered`, `DeepWithSkipsNone`, `SameOutcomeChecksEquality`: the path label escapes and unescapes, a put appends only a set member in model order, a deep query member is present only when the member and its field are, and `SameOutcome` compares two calls' outcomes.
- `R2BucketLives`: a bucket created with a location hint and a jurisdiction is read back with them, is the one bucket a filtered listing finds, and is gone (404 `NotFound`, code 10006) after it is deleted.
- `R2PagesFollowTheCursor`: three buckets listed one at a time give three pages, each page's next cursor the previous page's last name, the last page no cursor; a name filter finds one of the three.
- `DnsRecordLives`: an A record created in a zone is the record the create answer carries (its union arm, name, content, type and ttl), is the one record a listing finds, and is gone after delete.
- `DnsListPages`: three A records and one TXT record list two a page with the answer's page and total pages, and a type filter finds only its type.

The mutant ledger is `testdata/mutants.json`.
