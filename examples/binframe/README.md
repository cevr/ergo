# binframe

Length-prefixed, IEEE CRC-32 checked binary frame codec and incremental stream decoder state machine.

## Wire format

```
magic(4) = "BFRM" | kind(1) | length(4, big-endian) | payload(length) | crc32(4, big-endian)
```

- **Magic**: `"BFRM"` checked immediately as header bytes arrive.
- **Kind**: `Data` (`1`), `Ping` (`2`), `Ack` (`3`), or `Close` (`4`).
- **Length**: unsigned big-endian byte count bounded by `MaxPayload`.
- **CRC-32**: IEEE CRC-32 over magic, kind, length, and payload.

## What it shows

- **Incremental machine decoder.** `frame.Decoder` (`machine[State, Chunk]`) buffers partial frames across arbitrary chunk splits in `Open{Buf}`, emits decoded `[]Frame` batches as complete frames arrive, transitions to `Closed` on a `Close` frame, and rejects trailing `Bytes` chunks after `Close`.
- **Typed failures.** Every malformed input produces a typed failure (`BadMagic`, `Truncated`, `ChecksumMismatch`, `FrameTooLarge`, or `BadKind`) matched exhaustively by `frame.Explain`.
- **Laws beside declarations.** Codec round-trips, checksum corruption detection, invalid-frame refusal, chunk-split invariance, `Close` transition semantics, and `frame.Source` repeatability live directly beside the functions, machine, and operation type they specify.
- **Dependency contract.** `frame.Source` abstracts named streams; `memory.Store` implements it in memory; `cmd/binframe` is the only place that binds them in `Live`.

## Layout

- `frame/`: protocol format, encoder/decoder, `Decoder` state machine, and `Source` contract.
- `memory/`: in-memory `frame.Source` provider with sample streams.
- `cmd/binframe/`: CLI binary (`encode`, `decode`, `corrupt`, `replay`).

## CLI

```sh
../../bin/ergo test ./...
../../bin/ergo run ./cmd/binframe -- encode data hello
../../bin/ergo run ./cmd/binframe -- replay session
```
