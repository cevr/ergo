# objstore

An Ergo module of this repository (`modules/`): a typed object store with conditional create and compare-and-swap, the coordinator the fleet protocol (models/fleet) rests on, its providers, and `qualify`, which says whether a store keeps the conditions (wf10 OBJSTORE-CAS).

| Package | What |
| --- | --- |
| `objstore/objstore` | The contract. `Objects`: `Get(key, range)` (the bytes and the tag), `CreateIfAbsent`, `PutIfMatch(tag)`, `Delete`; `Store` adds `List(prefix)`. Failures `NotFound`, `Exists`, `Stale`, `Unavailable` (the store and why). `Key` (1 to 1024 bytes), `Tag`, `Range` (`Whole` or `Span`). Each law calls an exported check (`…Holds`, a `Verdict`: `Held` or `Broke` with what the store did), which `qualify` runs too. |
| `objstore/memory` | In memory; a tag is the count of the store's writes. |
| `objstore/file` | A directory of the host: a kernel lock on `.lock` around each write, a create linked (link(2)) from `.tmp/` so it never replaces an object, a put written whole and renamed over it, the tag a store-wide count in `.writes`. Its guarantees hold between processes on one local file system with flock (not NFS); without fsync it survives a process's death, not the host's crash. |
| `objstore/s3` | Any S3-compatible service (S3, R2, MinIO) through the generated client of `modules/aws/s3`: `If-None-Match: *`, `If-Match` on the ETag, 412 as the refusal, `Range`, ListObjectsV2 with `encoding-type=url`. A 409 ConditionalRequestConflict is `Unavailable`. |
| `objstore/gcs` | Cloud Storage: the XML API with `x-goog-if-generation-match` (0 for create), the generation as the tag; List over the JSON API's listing, read with std json. |
| `objstore/fakegcs` | Cloud Storage's answers in memory for `http.InMemory`, as much as `gcs` sends; the precondition checked and written in one step. |
| `objstore/fault` | An S3-compatible service that drops If-None-Match and If-Match, and the laws that the contract's checks refute it. |
| `objstore/qualify` | `Qualifier`, an Api: `Qualify(address)` runs create, reject-create, update, reject-stale and a ranged read and fails `Unqualified` naming the store, the step and the law. `qualifycli` and `qualifymcp` are generated from it (`ergo gen cli`, `ergo gen mcp`). |

The command is `examples/objstore`: `objstore qualify ADDRESS`, `objstore mcp`, and the two-process race on the file store.

No provider reaches a live bucket here: S3's requests need SigV4 (AWS-CORE) and Cloud Storage's a bearer token on the Net, so `qualify` refuses `s3://` and `gcs://` addresses as `BadAddress`.

## Laws

On `Objects`, run over every provider (memory, file, s3 over the aws fake and over the generated Api in front of it, gcs over fakegcs):

- `CreateIfAbsentRefusesSecond`: a second create of a key is `Exists` and leaves the first's bytes and tag.
- `PutIfMatchRefusesStale`: a put on the current tag writes; one on a replaced tag (or on no object) is `Stale` and changes nothing.
- `ReadAfterWrite`: a read gives what the last write wrote, under the tag it returned.
- `RangeIsTheBytes`: a span is those bytes of the object, cut at its end.
- `CreateHasOneWinner`, `PutIfMatchHasOneWinner`: of 2 to 6 concurrent creates of a key, or puts on one tag, exactly one wins, and the object reads as its bytes. Explore their schedules with `ergo verify explore pct ./memory -k OneWinner`.

On `Store`: `ListAfterWrite`: List names exactly the keys written under its prefix and not deleted.

`fault`'s `BreaksCreateIfAbsentRefusesSecond` and `BreaksPutIfMatchRefusesStale` hold that the checks see a store that ignores the conditions; `qualify`'s `FakesQualify` and `IgnoredConditionIsNamed` that every in-process store that keeps them qualifies and the fault is named. The mutant ledger is `testdata/mutants.json`.
