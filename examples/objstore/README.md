# objstore

Races two processes on one file store for the fleet protocol (models/fleet). The bucket is the fleet's only coordinator, so of two nodes on one store exactly one may win each create and each compare-and-swap. `objstore race DIR` shows it with two processes on the host's disk. Whether a store keeps objstore's laws at all is answered by [qualify](../qualify) (`qualify objstore ADDRESS`).

Tag: `default`. It is an original program over module objstore (`modules/objstore`).

## Layout

The program is one binary over module objstore (`go.mod` replaces it and module aws with their folders):

| package | what it holds |
| --- | --- |
| `cmd/objstore/` | The binary, the only place that chooses a provider: the file store on the host's disk. |

## Cases

- `two-processes`: `objstore race DIR` writes 100 keys into a file store, then runs two `racer` processes of the binary at once. Each creates `race/0..99` and puts on `cas/0..99` with the tags read before. Exactly one of the two wins each key, and each object reads back as its winner's bytes. It is a real-process case because the file store's guarantee rests on what the host shares between processes: the kernel's lock and link(2). Two tasks in one process also share its memory, so a store with a process-local lock would pass a race of tasks and still lose updates between two nodes on one directory.

## Run it

```sh
CGO_ENABLED=0 go build -o bin/ergo ./cmd/ergo
mkdir -p /tmp/store && ./bin/ergo run examples/objstore/cmd/objstore -- race /tmp/store
./bin/ergo test modules/objstore/memory modules/objstore/file modules/objstore/s3 modules/objstore/gcs
```
