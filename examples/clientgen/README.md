# clientgen

The command line of module clientgen's `Api` (`modules/clientgen/api`), generated from it (`api/apicli`): it cuts committed slices of a provider's Smithy model and writes provider clients from them. `cmd/clientgen/main.ergo` holds the context and the policy: each failure's sentence and exit code. `--json` before the command answers as data.

`slice` keeps the named operations and the shapes they reach, with a named list of traits dropped and the provenance written into the slice's metadata. The slices under `modules/clientgen/testdata/models` are made by this binary and no other tool.

```text
$ clientgen slice s3-2006-03-01.json s3.json <source URL> <note> drop:smithy.rules#endpointTests drop:smithy.rules#endpointBdd com.amazonaws.s3#GetObject com.amazonaws.s3#PutObject com.amazonaws.s3#DeleteObject com.amazonaws.s3#ListObjectsV2 com.amazonaws.s3#HeadObject
s3.json: 131 of 828 shapes
```

`emit` writes the client package of a provider it names (`s3`: HeadObject, GetObject, PutObject, DeleteObject, ListObjectsV2, through Emit; `r2`: CreateBucket, GetBucket, DeleteBucket, ListBuckets; `dns`: CreateRecord, ListRecords, DeleteRecord, through EmitCloudflare) into a folder; `--check` writes nothing and fails when the folder's files are not what the target writes. The cases `s3-current`, `r2-current` and `dns-current` run it over the committed slices and `modules/aws/s3` and `modules/cloudflare/{r2,dns}`, the drift guard until a gen line can run an Ergo program. Case `s3-list` writes the client with ListObjectsV2's XML body; case `s3-union` turns a body structure of the slice into a union, which emit refuses by the shape's name.

```text
$ clientgen emit s3 modules/clientgen/testdata/models/s3.json modules/aws/s3
modules/aws/s3: wrote 1 files
$ clientgen emit r2 modules/clientgen/testdata/models/r2.json modules/cloudflare/r2
modules/cloudflare/r2: wrote 1 files
```
