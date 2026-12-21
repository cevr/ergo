# Stage0 bump

The Go `ergo` binary links Go generated from Ergo (`internal/linked`, [tooling](../tooling.md#linked-ergo-packages)). That linked Go is the parser and formatter behind every command that reads Ergo (check, lint, fmt, test, build, run, lib, gen, the LSP). It also provides `ergo record`, `query`, `replay`, `bench` and `ps` (`obs`), `ergo code`, `inspect` and `fix` planning (`code`), and `ergo graph` with lint's graph and ratchet (`graph`).

The checked-in generation is the **pinned stage0**. It was generated from `compiler/` and `std/` as they were at the last bump, and it may lag them.

- An edit of `compiler/**` or `std/**` Ergo changes neither `internal/linked` nor its stamp `internal/linked/generated.sum`. It needs no regeneration and no rebuild of the linked Go. `linked.Lags` names the inputs that may lag, and `TestErgoEditsKeepTheStage0Pin` is the law.
- `ergo test ./compiler/...` still runs the tree's compiler code, because stage0 compiles it from the disk sources. Only the parse of those sources goes through the pin.

A **stage0 bump** regenerates the pin from the tree. It is one command, run at the repository root and committed with its output:

    go run ./scripts/linked            # -bootstrap when the pinned parser cannot read the tree

The stamp's generator digest hashes the generator's closure for linux/amd64, the one target, on every host, so the same tree has the same digest on linux and macOS. `go run ./scripts/linked -digest` prints it and changes nothing.

A bump is required when any of these holds:

1. **The generator's Go changed.** This covers the stage0 checker and lowering, `internal/linked`, a linked module kept under `internal/linked/<name>/ergo`, std's Go source, `go.mod` and the Go version. `TestLinkedGoIsFresh` fails until the bump.
2. **New syntax is used in the tree.** The pinned parser refuses it (S001), so `ergo` cannot read the tree until the bump. This is the `-bootstrap` case.
3. **Go code calls a new or changed export** of a linked package. The Go does not compile until the bump.
4. **A formatter change** in `compiler/format` must reach `ergo fmt` and the fmt gate, or **a lint rule's reach** in `compiler/lint` must reach the Go linter.

Otherwise, a bump lands every eight landings or so, as an ordinary landing. Between bumps, the background check generates the pin of each main head in a scratch copy. It then runs the self-hosted agreement tests (`internal/selfhostcheck`, `internal/stage0/syntax`) and `dodfloor` on that generation, so a compiler change that breaks the generation, the agreement or a floor is named at the landing that made it, not at the next bump. The background check runs this one command:

    sh scripts/linked/background.sh
