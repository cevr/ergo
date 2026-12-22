# qualify

This program says whether a backend is supported. `qualify CONTRACT ADDRESS` runs a contract's laws against the provider at an address and prints the report as JSON: each law held, failed with its smallest failing case, or not runnable with its reason, and the measured facts the laws rely on. It exits 1 when a law did not hold. `qualify mcp` serves the same Api as MCP tools. See [supported backends](../../docs/specs/supported-backends.md).

Tag: `default`. It is an original program, the command of module qualify (`modules/qualify`).

## Layout

| package | what it holds |
| --- | --- |
| `s3fake` | An S3-compatible service: the REST answers of `modules/aws/memory` with a listing page of 3 keys and a `Fault` in front: `faithful`, `ignores-if-match`, `lists-stale`, `drops-acked-write` or `first-page-only`. |
| `providers` | `Open`, the in-process providers by contract and address, and the laws `InProcessQualifies` and `EachFaultIsNamed`. |
| `cmd/qualify/` | The binary, the only place that chooses a host provider: `file:DIR`, `s3+http://HOST:PORT/BUCKET[?page=N]` (unsigned, over std http) and `local:DIR`. It also runs `serve-s3 FAULT` and `against FAULT`. |
| `cmd/qualify-server/` | The Api over HTTP: the generated Effect RPC server (`qualifyrpc`) at `/rpc` and `/health`, with the law `RouteServesTheReport`. It opens only the in-process providers, never one on its host. |

## Addresses

- `objstore`: `memory`, `s3-fake`, `gcs-fake`, `s3-fake:FAULT`, `file:DIR`, and `s3+http://HOST:PORT/BUCKET`. `s3://` and `s3+https://` are refused until AWS-CORE signs requests.
- `infra`: `memory`, `local` (a file system in memory), and `local:DIR`.

## Cases

- `objstore-memory`, `objstore-s3-fake`, `objstore-gcs-fake`, `infra-memory`, `infra-local`, `infra-local-dir`: providers that hold every law.
- `ignores-if-match`, `lists-stale`, `drops-acked-write`, `first-page-only`: each fault fails qualification, naming the law it breaks with its smallest case.
- `lists-stale-process`: `qualify against lists-stale` starts `qualify serve-s3 lists-stale` as a process of its own and qualifies it over the network. It prints the report a law per line, without the port, and then stops the server. This case uses a real process because qualification must reach a store the way it reaches a real one, through the client's requests and the endpoint's answers. Only a separate process shares nothing with the qualifier but the wire.
- `unknown-contract` and `cloud-bucket`: refused, each with its reason.

## Run it

```sh
CGO_ENABLED=0 go build -o bin/ergo ./cmd/ergo
./bin/ergo run examples/qualify/cmd/qualify -- objstore s3-fake:ignores-if-match   # exits 1
./bin/ergo run examples/qualify/cmd/qualify -- serve-s3 faithful                   # then, in another shell:
./bin/ergo run examples/qualify/cmd/qualify -- objstore 's3+http://127.0.0.1:PORT/bk?page=3'
```
