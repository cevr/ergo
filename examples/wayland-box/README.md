# wayland-box

A window with a box in it, on the Wayland compositor `WAYLAND_DISPLAY` names: a click inside the box turns it the other colour, and closing the window ends the program. It is the static native slice of [modules/wayland](../../modules/wayland/README.md): the wire, the protocol and the window in Ergo, the bytes over `net.UnixConn`'s `SendMsg` and `RecvMsg`, the pixels through `fs.Shm`, no libc and no Go package of its own.

Tag: `default`. The cases need no compositor: each runs where none listens and checks the refusal.

## Layout

The program is a module of packages (`ergo.mod`: `module github.com/cevr/ergo/examples/waylandbox`) that requires `modules/wayland` and `modules/desktop` (`go.mod`, with a `replace` to each local folder, as [cells](../cells) requires `modules/cells`):

- `cmd/wayland-box/main.ergo`: the binary, and the only place that chooses the providers: `screen.OpenDisplay` dials the socket transport (`client.DialDisplay`) and opens the Wayland window over it. The box's geometry, its colours, `Hit` and the scene it presents live here too.

A module of `modules/` is a library and has no `cmd/` (examples/README.md, "Module leg"), so the binary lives here and not under `modules/wayland`.

## Rules

- No compositor socket: `WAYLAND_DISPLAY` (`wayland-0` when unset) is relative and `XDG_RUNTIME_DIR` is not set, or nothing listens at the path. The program prints `wayland-box: no display: REASON` on stderr and exits 1 (`cases/nodisplay`, `cases/nosocket`).
- A protocol error from the compositor, a lost surface while opening, or a shared-memory failure ends the program with status 1 and a line that names it; the window's close (or a lost surface after it opened) ends it with status 0.
- The window shows the box in its first colour; each press inside the box flips the colour and repaints only the box's damage; a resize repaints the whole window.

## Cases

- `nodisplay`: the case's environment has neither `WAYLAND_DISPLAY` nor `XDG_RUNTIME_DIR`.
- `nosocket`: `WAYLAND_DISPLAY` names an absolute path where nothing listens.

A case past the refusal needs a compositor on a socket. `modules/wayland/fake`'s `FakeCompositor` is an in-memory server that the window's laws drive through `Open` over a memory transport; the binary chooses the socket transport, and nothing serves the fake over a socket for a case to name, so the clicks and the close are proved by the Wayland window's laws (`ClickReachesInput`, `CloseEndsWindow`) in the module, and by a headless `weston` or `sway` where one is installed.

## Run it

```sh
sh scripts/build-ergo.sh
./bin/ergo run examples/wayland-box/cmd/wayland-box
./bin/ergo test ./examples/wayland-box/cmd/wayland-box --cases examples/wayland-box/cases
```
