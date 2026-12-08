# aws

An Ergo module of this repository (`modules/`): clients of AWS services, generated from AWS's published Smithy models by `modules/clientgen` (wf10 GEN-EMIT).

| Package | What |
| --- | --- |
| `aws/aws` | The protocol runtime the generated clients call, written by hand: the `Signer` contract (`Unsigned` is its one provider here; SigV4 is AWS-CORE's), the shared failures `Failed` and `Malformed`, `ErrorOf` (S3's `<Error>` body over std `xml`'s Parser, or the status's name for a body-less HEAD), and the wire rules of Smithy's HTTP bindings: header numbers, flags and timestamps (http-date, date-time, epoch seconds), prefix headers, header lists (`PutList`), and restXml bodies (`body.ergo`: `Tree`, `Read`, `ReadList` for flattened and wrapped lists, `Document`, `Element`, `Optional`, `List`; text escaped by std xml's `Escape`). Law `ListsReadBack`. `Label` (greedy `{Key+}` keeping its `/`) and `SameOutcome` are the shared `modules/cloud/wire` helpers. |
| `aws/s3` | **Generated; do not edit.** The S3 client for HeadObject, GetObject (its body streamed to a sink), PutObject (a string body), DeleteObject and ListObjectsV2 (prefix, delimiter, continuation token, max keys; its listing decoded from the `<ListBucketResult>` body by `DecodeListObjectsV2Output`, and written for a provider by `EncodeListObjectsV2Output`): the `S3` operation type with its method laws, `Api` over `http.Net` and a `Signer`, the records, errors and enums. Regenerate with `clientgen emit s3 modules/clientgen/testdata/models/s3.json modules/aws/s3` (examples/clientgen). |
| `aws/memory` | The fake: `Memory` implements `s3.S3` over buckets in memory; `Handler` serves S3's REST answers from one for `http.InMemory` (`GET /bucket?list-type=2` lists keys in byte order, its continuation token the page's last key or prefix, query-escaped; `encoding-type=url` escapes the listed keys and prefixes). PutObject keeps S3's conditional writes, `If-None-Match: *` and `If-Match`, refused 412 PreconditionFailed (404 NoSuchKey for If-Match on no object), checked and written in one step; GetObject reads a one-span `Range` (206 with Content-Range, 416 InvalidRange past the end). `Seen` is a test signer that marks and keeps each request it was given. Its contexts `lawMemory` and `lawApi` run s3's laws over the fake and over the Api in front of it. |

A static key (an API key, a bearer token) is an `http.Credential` the Net holds (std http's `ForOrigin`, over a `config.Redacted[string]`): `Api` has no field for one, so no request it builds carries it. `Signer` is for what is computed from each request (SigV4, AWS-CORE).

## Laws

- `S3.<Op>IsRepeatable` (HEAD, GET) and `S3.<Op>IsIdempotent` (PUT, DELETE), generated: the second call's outcome is the first's. The S3 model marks none of these operations readonly or idempotent, so the laws come from RFC 9110's method semantics. They run over `Memory` and, in package memory, under `lawApi`.
- `ApiIsTheFake`: the Api over `http.InMemory(Handler(fake))` answers each drawn call as the fake does: output, failure (NotFound, NoSuchKey, InvalidObjectState) and body.
- `PutThenGetIsThePayload`: what PutObject stores GetObject gives back, metadata by lower-cased name, over the fake and over the Api.
- `KeyOnlyInTheNet`: a key bound to the Net reaches the server on every request and is in none the Api or its signer hands on; each request the server gets went through the signer once.
- `SlashesStayInThePath`: a key's "/" is sent as a separator, each segment escaped once.
- `ListingRoundTrips`: a drawn listing is what `DecodeListObjectsV2Output` reads from the body `EncodeListObjectsV2Output` writes of it.
- `PagesListEveryKeyOnce`: paging a bucket of drawn keys through the Api over the fake, by drawn page sizes and continuation tokens, lists every key once, in order.
- `UrlEncodedKeysListBack`: keys with control characters, which XML 1.0 cannot carry, listed through the Api with `encoding-type=url` a key a page, unescape to the bucket's keys in order.
- `ConditionalPutRefuses`: over the fake and the Api, an `If-None-Match: *` put writes a new key and is refused 412 once it is there; an `If-Match` put writes on the object's ETag, is refused 412 on another and 404 on no object.
- `RangeIsTheSlice`: over the fake and the Api, a GetObject with `Range: bytes=FIRST-LAST` is those bytes of the body, cut at its end, with their Content-Range; a first byte past the end is 416 InvalidRange.

The conditions and ranges are what `modules/objstore/s3` builds its compare-and-swap store on; its laws run over this fake too.

The generated `Api` laws run under `memory.lawApi`, which builds the client over the in-memory HTTP provider. The mutant ledger is `testdata/mutants.json`.
