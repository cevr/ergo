# objstore

Qualifies an object store for the fleet protocol (models/fleet): the bucket is the fleet's only coordinator, so a store must refuse a second create of a key and a write on a replaced version. `objstore qualify ADDRESS` runs five steps against the store an address names, create, reject-create, update, reject-stale and a ranged read, each the check of the module objstore law it is named by, and exits 1 naming the store, the step and the law when the store breaks one. `objstore mcp` serves the same Api as MCP tools on standard input and output.

Tag: `default`. It is an original program, the command of module objstore (`modules/objstore`).

## Layout

The program is one binary over module objstore (`go.mod` replaces it and module aws with their folders):

| package | what it holds |
| --- | --- |
| `objstore/objstore` | The contract: `Objects` (Get by range, CreateIfAbsent, PutIfMatch, Delete) and `Store` (and List), their failures and laws, and the checks the laws and qualify share. |
| `objstore/memory`, `objstore/file`, `objstore/s3`, `objstore/gcs` | The providers: in memory, a directory of the host, any S3-compatible service through `modules/aws/s3`, Cloud Storage's generation preconditions. |
| `objstore/fakegcs`, `aws/memory` | The services' fakes, in memory, that keep the conditional rules. |
| `objstore/fault` | A service that ignores If-None-Match and If-Match, and the laws that it breaks the contract's checks. |
| `objstore/qualify` | `Qualifier`, the Api; `qualifycli` and `qualifymcp` are generated from it. |
| `cmd/objstore/` | The binary, the only place that chooses a provider: `file:DIR` is the file store on the host's disk; every other address is `qualify.InProcess`'s. |

## Addresses

`memory`, `s3-fake`, `gcs-fake` (the providers over their fakes), `s3-ignores-conditions` (the fault: it fails qualify at reject-create) and `file:DIR`. A live `s3://` or `gcs://` bucket is a `BadAddress` until AWS-CORE signs requests. The s3 provider has no List yet: its report names `Store.ListAfterWrite` as waiting on CLIENTGEN-XML-LIST (the generated client has no ListObjectsV2).

## Cases

- `qualify-memory`, `qualify-s3-fake`, `qualify-gcs-fake`, `qualify-file`: stores that keep the contract qualify.
- `qualify-ignores-conditions`: the fault store fails, named.
- `bad-address`: a live bucket is refused with its reason.
- `two-processes`: `objstore race DIR` writes 100 keys into a file store, then runs two `racer` processes of the binary at once: each creates `race/0..99` and puts on `cas/0..99` with the tags read before. Of the two, exactly one wins each key, and each object reads back as its winner's bytes. It is a real-process case because the file store's guarantee rests on what the host shares between processes (the kernel's lock and link(2)): two tasks in one process share its memory too, so a store with a process-local lock would pass a race of tasks and still lose updates between two nodes on one directory.

## Run it

```sh
CGO_ENABLED=0 go build -o bin/ergo ./cmd/ergo
./bin/ergo run examples/objstore/cmd/objstore -- qualify s3-ignores-conditions   # exits 1
./bin/ergo test modules/objstore/memory modules/objstore/file modules/objstore/s3 modules/objstore/gcs
```
