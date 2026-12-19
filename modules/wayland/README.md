# wayland

A Wayland client in pure Ergo (GUI-NATIVE, NATIVE-HOSTS): the wire codec, the xdg-shell and `wl_shm` protocol state, the transport to the compositor, and the window that implements the desktop driver's `Screen` on Linux. No `import go`. The spec is [docs/specs/native-window-host.md](../../docs/specs/native-window-host.md); the stdlib text is `docs/spec/stdlib.md`, "UI window host" 4.

## Layout

| folder | what it holds |
| --- | --- |
| `wire/` | `contracts.ergo`: `Fixed`, `ArgKind`, `Arg`, `Message`, the typed wire failures; `Codec` with laws `WireRoundTrips`, `ArgsRoundTrip`, `ConcatenatedMessagesStream`, `EveryCutFails`, `BadHeaderSizeRejected`; `IdAlloc` with `IdDeletedOnlyAfterAck`. |
| `proto/` | `contracts.ergo`: `SurfaceProtocol` (configure, ack, commit, ping) with `ConfigureBeforeAttach`; `ShmPoolProtocol` (two buffers, release tracking) with `ShmBufferReleasedOnce`. |
| `client/` | `contracts.ergo`: `Packet`, `ShmBuffer` and `Transport` (both `..core.Closer`); the peer's end is the typed failure `TransportClosed`; law `ClosedTransportFailsClosed`. |
| `screen/` | `wayland.ergo`: `WaylandWindow` (`implements driver.Screen`), the screen provider over `client.Client`; its Wayland laws `WindowOpensAndPresentsDamage`, `ClickReachesInput`, `KeyAndModifiersMapToInput`, `ResizeUpdatesSizeAndReallocatesShm`, `CloseEndsWindow` run over the fake compositor. `Scripted` and `Committed` are `fake/`'s, the window's input and extent are `driver`'s, and its modifiers `input`'s. |

The providers come with the units after the spec: the codec and allocator (WAYLAND-WIRE-CODEC-AND-OBJECT-IDS), the protocol machines (WAYLAND-PROTO-MACHINES-XDG-SHM-SEAT), `fake/` with `FakeCompositor` and the memory transport (WAYLAND-FAKE-COMPOSITOR-AND-MEMORY-TRANSPORT), and the socket transport and `WaylandWindow` (WAYLAND-CLIENT-SOCKET-TRANSPORT-AND-SCREEN). Until then no law has a binding, and `ergo check` reports each as skipped.

The binary that opens a window on a live display, the static native slice, is the example [examples/wayland-box](../../examples/wayland-box/README.md): a module is a library and has no `cmd/`, so the example's `cmd/wayland-box/main.ergo` is the only place that chooses the socket transport and the Wayland window.

## Choices

- The window's laws run over the fake compositor. `Script` and `LastCommit` are its side of the window, typed with `fake`'s `Scripted` and `Committed`; a window on a live display refuses them with `NotScripted`, and there the live check (a headless `weston` or `sway` where one is installed) is the proof. `driver.Screen`'s own law runs on the Wayland provider under `onFakeCompositor`.
- Pixels go to the compositor as `ARGB8888`, whose little-endian bytes are B, G, R, A; `ui/raster` paints premultiplied R, G, B, A, so the copy swaps R and B (`fs.Shm`'s `WriteBGRA`, one pass over the damage).
- Every opcode and constant is checked against `wayland.xml` and `xdg-shell.xml` when its provider is written; neither file is on the workbox.
