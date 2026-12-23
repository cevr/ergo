# Native window host (Wayland on Linux, desktop driver everywhere)

Status: **specified** (contracts and laws committed; providers come with the units listed under Order). Decided by the owner's GUI-NATIVE answers (q403 "Our own renderer", q404 "Linux first, with the Mac backend units in parallel as places free.", q405 "Our own", 2026-12-01) and the 2026-12-14 direction in [decisions](../decisions.md) ("Go UI hosts leave main at tag `go-hosts-final`"). The stdlib text is `docs/spec/stdlib.md`, "UI window host" 1 to 4; this file is its design and its law list. It carries the 2026-12-04 unit spec UI-WAYLAND-WINDOW forward to the tree of 2026-12-14.

Go is the floor: the MyGo host (MyGo over `purego`, Pango and GL) is the oracle the native host must match in pixels and beat in cost. It left `main` on 2026-12-22 at the tag `go-hosts-final` by the owner's decision of 2026-12-11; a comparison with it builds it from that tag.

## 1. Goal

`std/ui` programs open native windows with no widget toolkit, no foreign layout engine and no foreign text engine:

- one 2D scene and pixel reference, `ui/scene` painted by `ui/raster` (premultiplied RGBA8, tile- and damage-exact), shared with `modules/render`;
- our own text, `ui/font` (TrueType outlines, GPOS pair kerning, an A8 shelf atlas, typed refusals and never a tofu box);
- one desktop driver, `modules/desktop`, over the `driver.Screen` contract;
- one provider per platform: `modules/wayland` on Linux (the Wayland wire protocol in pure Ergo), `modules/appkit` on macOS (outbound `extern c` `objc_msgSend`).

## 2. What changed under the 2026-12-04 spec

The wire and protocol rules of UI-WAYLAND-WINDOW all hold. Five things changed:

1. **Unframed socket I/O.** `net.UnixConn.SendFDs`/`RecvFDs` put a 4-byte length before each message, which a compositor reads as a bogus object id. The client uses unframed `UnixConn.SendMsg(data, fds)` and `RecvMsg(maxBytes, maxFDs)` (stdlib.md, net), over the `sendmsg`/`recvmsg` rows the native runtime already has.
2. **No handle-kind edit.** The native backend lowers every Ergo-bodied extern type as a handle, so `FD`, `UnixConn` and `Shm` need no compiler change.
3. **Writable shared memory is `fs.Shm`.** `memfd_create` + `ftruncate` + `mmap(MAP_SHARED)`, an owned resource (`..Closer`) with a fused `WriteBGRA` that swizzles only the damaged rectangles of a `raster.Frame` into the mapping (stdlib.md, fs).
4. **Typed failures and owned resources (2026-12-14 yardstick).** `Transport.Recv` returned `(Packet, closed bool)`; the peer's end is now the failure `TransportClosed` in `fails TransportClosed | TransportFailed`. `Transport`, `ShmBuffer` and the window include `..core.Closer`.
5. **The desktop driver left the MyGo host.** The MyGo host's `desktop` package held the whole driver (kept layout, damage paint, hit test, focus, virtual rows, canvas) and the laws `CountIsLines` and `FitIsBroken`. It moved to pure-Ergo `modules/desktop` over `driver.Screen`, so the Wayland window, the AppKit window and an in-memory screen share one driver. Native `std/ui` execution waits on W1214D/UI-GROUP-ARGS and STD-ACTOR-IS-A-NATIVE-HANDLE-WITH-START-SEND-STOP, not on the retired UI-ON-NATIVE.

## 3. Packages

Go layout: a package per responsibility, files named by concept, each law inside the operation type it is about (S115). The contracts sit in `contracts.ergo`; the providers come in sibling files.

```text
modules/wayland/            module github.com/cevr/ergo/modules/wayland (no go.mod, no trust go)
  wire/contracts.ergo       Fixed, ArgKind, Arg, Message, wire failures; Codec; IdAlloc
  proto/contracts.ergo      SurfaceProtocol; ShmPoolProtocol
  client/contracts.ergo     Packet; ShmBuffer (..Closer); Transport (..Closer)
  screen/contracts.ergo     Input, WindowFailure, Scripted, Committed; WindowScreen (..Closer)
  fake/                     FakeCompositor and the memory transport (later unit)
modules/desktop/            module github.com/cevr/ergo/modules/desktop
  driver/contracts.ergo     Input, Screen (..Closer); Edit, Repaint, DesktopLayout
  memory/                   MemoryScreen over ui/raster (later unit)
examples/wayland-box/       the static native slice: a clickable box; a module is a library and has
  cmd/wayland-box/          no cmd/, so the binary that chooses the providers is an example
```

## 4. Contracts and laws

### wire

- `Codec`: `Encode(Message) []byte fails BadSize`, `DecodeOne([]byte) Decoded fails ShortHeader | BadSize | Truncated`, `Split([]byte) Stream fails BadSize` (the whole messages at the front of a buffer and the rest: the socket reader), `EncodeArgs`, `DecodeArgs` (typed `BadString`, `MissingFD`, `TrailingBytes`, `ArgMismatch`).
  - `WireRoundTrips`: a message decodes to itself, nothing left.
  - `ArgsRoundTrip`: every argument kind, strings of every padding included, decodes to the values written and takes the descriptors they sent.
  - `ConcatenatedMessagesStream`: messages read in chunks cut anywhere come out whole, in order.
  - `EveryCutFails`: every proper prefix is `ShortHeader` (under 8 bytes) or `Truncated`, never a message.
  - `BadHeaderSizeRejected`: size below 8 or not a multiple of 4 is `BadSize`, past the bytes given is `Truncated`, any other is read.
- `IdAlloc`: `Alloc() uint32 fails Exhausted`, `Retire`, `DeleteId`.
  - `IdDeletedOnlyAfterAck`: ids are in `[1, 0xFEFFFFFF]`, live ids differ, a retired id is not handed out before its `wl_display.delete_id`.

### proto

- `SurfaceProtocol`: `State` (`Unconfigured`, `Configured`, `Acked`, `Presented`, `Closed`), `Configure`, `Ack fails StaleSerial | SurfaceClosed`, `Commit fails NotConfigured | SurfaceClosed`, `Ping`, `Close`.
  - `ConfigureBeforeAttach`: a commit is refused until a configure is acked; an ack of a serial not sent is refused; the acked size is the one presented; a ping is answered with its own serial.
- `ShmPoolProtocol`: two buffers over one pool; `Acquire fails NoFreeBuffer`, `Commit fails BufferBusy | UnknownBuffer`, `Release fails NotCommitted | UnknownBuffer`, `Busy`.
  - `ShmBufferReleasedOnce`: a held buffer is never the next drawn into; a release frees it once and a second is refused; a freed buffer is reused before any other.

### client

- `Transport` (`..Closer`): `Send(bytes, fds) fails TransportClosed | TransportFailed`, `Recv(maxBytes, maxFDs) Packet fails TransportClosed | TransportFailed`, `CreateShm(size) ShmBuffer fails ShmFailed`. Never `(Packet, bool)`.
  - `ClosedTransportFailsClosed`: after `Close`, a send and a read are each `TransportClosed`.
- `ShmBuffer` (`..Closer`): `Size`, `DupFD`, `Resize`, `WriteBGRA(offset, stride, frame, area)`, `Read`, each `fails ShmFailed`. Providers: the fake compositor's byte arenas, and `fs.Shm`.

### screen

- `WindowScreen` (`..Closer`): `Next fails SurfaceLost | ProtocolError`, `Poll`, `Size`, `Frames`, `Wake`, `Present(scene, assets, damage) fails SurfaceLost | ProtocolError | ShmError`, and the fake compositor's side, `Script(events)` and `LastCommit()`, which a live window refuses with `NotScripted` (its laws then hold vacuously, and the live check is a headless compositor's).
  - `WindowOpensAndPresentsDamage`: a whole frame and then a damaged one each commit exactly the pixels `ui/raster` paints of their scene, R and B swapped, with their damage rectangles. Double buffering must carry the older buffer's stale pixels forward.
  - `ClickReachesInput`: enter, motion to a point, left press and release are `Move`, `Down`, `Up` at that point, in order, flushed on `wl_pointer.frame`.
  - `KeyAndModifiersMapToInput`: a key under xkb modifier masks is one `Key` with those modifiers; its text is the letter, upper case under Shift, none under Control, Alt or Meta; a release is no input.
  - `ResizeUpdatesSizeAndReallocatesShm`: a configure is a `Resize` input, `Size` says it, and the next commit is a buffer of that size.
  - `CloseEndsWindow`: `xdg_toplevel.close` is `Closed`, and then `Present` and `Next` are `SurfaceLost`.

### desktop/driver

- `Screen` (`..Closer`): `Next`, `Poll`, `Wake`, `Size`, `Frames`, `Present(scene, assets, damage)`, each failing `ScreenLost` where it can. It has no law of its own: each provider's laws (`WindowScreen` above, `MemoryScreen`'s) hold it.
- `DesktopLayout`: `Apply(Edit)`, `Boxes`, `FreshBoxes`, `Extent`, `Assets`, `Repaint`, `Whole`, `Width`, `LineHeight`, `Lines`, `Height`.
  - `KeptLayoutEqualsFresh`: after every edit the kept boxes are a fresh layout's.
  - `DamageSceneEqualsFullScene`: each damaged scene painted over the frame before equals the whole scene painted from nothing.
  - `CountIsLines`: a text's height is its `Lines`, one line height each.
  - `FitIsBroken`: `Lines` is the greedy breaker run by run, for any separators and width.

## 5. Wire format (check every constant against wayland.xml and xdg-shell.xml)

Neither XML file is installed on the workbox; each provider unit checks its constants against them before it lands.

- Header: object id (u32), then `size << 16 | opcode` (u32), host byte order; `8 <= size <= 0xFFFF`, `size % 4 == 0`.
- Strings: u32 length including the NUL, bytes, NUL, zero padding to 4; arrays alike without the NUL. Fixed: signed 24.8. Fds travel by `SCM_RIGHTS` and take no byte.
- Ids: client `1..0xFEFFFFFF`, compositor `0xFF000000..`; `wl_display` is 1.
- `wl_shm` formats: `ARGB8888 = 0`, `XRGB8888 = 1`; buttons by evdev (`BTN_LEFT = 0x110`); keys by evdev (`KEY_A = 30`); xkb default masks Shift 1, Control 4, Mod1 8, Mod4 64.
- Order: `get_registry`, binds, `create_surface`, `get_xdg_surface`, `get_toplevel`, commit, wait for `configure`, `ack_configure`, then the first `attach` + `damage_buffer` + `commit`; answer every `ping` with `pong` of its serial.

## 6. Fake compositor

`wayland/fake.FakeCompositor` is a deterministic in-memory Wayland server speaking the real wire bytes (no sockets, no clock): it validates every message, answers `sync`, sends configures, refuses an attach before the ack with `wl_display.error`, snapshots committed buffers and their damage, releases the previous buffer, and scripts pointer, keyboard, configure and close events. It drives `WindowScreen`'s laws, as `Script` and `LastCommit`. The same server over a real `AF_UNIX` socket with `memfd` buffers checks the socket transport. Where `weston` or `sway` is installed, a headless live run is a further check, never assumed passed where they are missing.

## 7. Mutants the laws kill (rows come with the provider units)

`wayland-wire-bad-size-unaligned` (`Codec.BadHeaderSizeRejected`), `wayland-wire-no-nul-check` and `wayland-wire-padding-skipped` (`Codec.ArgsRoundTrip`), `wayland-wire-id-reused-before-delete` (`IdAlloc.IdDeletedOnlyAfterAck`), `wayland-xdg-attach-before-ack` and `wayland-xdg-pong-wrong-serial` (`SurfaceProtocol.ConfigureBeforeAttach`), `wayland-shm-reuse-busy-buffer` (`ShmPoolProtocol.ShmBufferReleasedOnce`), `wayland-shm-drops-rb-swap` (`WindowScreen.WindowOpensAndPresentsDamage`), `wayland-seat-drops-pointer-frame` (`WindowScreen.ClickReachesInput`), `desktop-keep-skips-dirty-ancestor` (`DesktopLayout.KeptLayoutEqualsFresh`), `desktop-damage-reuses-moved-node` (`DesktopLayout.DamageSceneEqualsFullScene`).

## 8. Order

STD-UI-FONT-TRUETYPE-AND-ATLAS, then UI-RASTER-MYGO-ORACLE-AND-FONT-ASSET (pixel agreement with the MyGo host, from the tag `go-hosts-final`), then DESKTOP-DRIVER-PURE-ERGO-OVER-SCREEN. In parallel: WAYLAND-WIRE-CODEC-AND-OBJECT-IDS, WAYLAND-PROTO-MACHINES-XDG-SHM-SEAT, WAYLAND-FAKE-COMPOSITOR-AND-MEMORY-TRANSPORT. Then WAYLAND-CLIENT-SOCKET-TRANSPORT-AND-SCREEN (needs the std host externs: `SendMsg`/`RecvMsg`, `fs.Shm`), the live GUI examples, and BENCH-WINDOW-HOST-AGAINST-MYGO-FLOOR (the Go floor, measured). MAC-APPKIT-WINDOW-SCREEN-PROVIDER follows the Mach-O and direct `extern c` units.

## 9. Out of scope

GPU backends (they must agree with `ui/raster` when they come), complex shaping, IME and accessibility bridges (additive providers behind `Screen`), X11, Windows and mobile hosts.

*Prior art:* Gleam and ReScript have no window host of their own (they ride the BEAM's wx and the browser's DOM); Elixir's Scenic keeps a scene graph in Elixir and draws through a C driver port, as our `ui/scene` keeps the scene in Ergo, but our driver is Ergo down to the wire. Wayland's own `wayland-client` is C over `libffi`-style closures; `smithay-client-toolkit` (Rust) and `wl` crates speak the wire natively, as we do.
