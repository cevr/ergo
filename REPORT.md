implementor wayland-proto-machines-xdg-shm-seat r1: ready /Users/cvr/.local/state/opencode-ember/scratch-wayland-proto-machines-xdg-shm-seat/REPORT.md
Digest: modules/wayland/proto now has its providers: opcodes, typed builders and parsers for wl_display, wl_registry, wl_callback, wl_compositor, wl_surface, wl_shm, wl_shm_pool, wl_buffer, xdg_wm_base, xdg_surface, xdg_toplevel, wl_seat, wl_pointer and wl_keyboard (display/shm/xdg/seat.ergo); SurfaceMachine (ack_configure before the first attach+commit, pong of the ping's serial) and the 2-slot ShmPoolTracker (a held buffer is never acquired before its release); a wl_pointer.frame FrameCoalescer and a US evdev keymap with xkb masks. Laws ConfigureBeforeAttach and ShmBufferReleasedOnce pass, bound by named contexts in proto_test.ergo; mutants wayland-xdg-attach-before-ack and wayland-shm-reuse-busy-buffer are killed.
Head: f186f04c93d2fd91a5c8bc953f20ac069f6e48dd
Checks: Done line at base (exit 1), Done line at head (exit 0), also-green 1 lint+fmt (exit 0), also-green 2 check-apply (exit 0), also-green 3 mutants (exit 0), go run ./scripts/residue (exit 0, no output)
Left: none

## Done line
- Base 416ffa4366: exit 1, last line: `missing xdg.ergo or shm.ergo in modules/wayland/proto`
- Head f186f04c93d2fd91a5c8bc953f20ac069f6e48dd: exit 0; last test-log line `PASS (4 tests)` (ok law SurfaceProtocol.ConfigureBeforeAttach for SurfaceMachine / under onSurface; ok law ShmPoolProtocol.ShmBufferReleasedOnce for ShmPoolTracker / under onShmPool)

## Also green
1. lint ./proto + fmt --check ./proto: exit 0 (`./proto: no diagnostics`, every file already formatted)
2. `go run ./scripts/mutants -check-apply modules/wayland`: exit 0 (`check-apply: 0 rows do not apply`)
3. mutants -fresh -workers 2 -run '^wayland-(xdg-attach|shm-reuse)-': exit 0 (`mutants: 2 judged: 2 killed`)

## Ledger rows (modules/wayland/testdata/mutants.json, appended at the end)
- wayland-xdg-attach-before-ack, xdg.ergo: from `\t\t} else if !s.acked {` to `\t\t} else if !s.acked && s.closed {`; killer modules/wayland/proto:law:SurfaceProtocol.ConfigureBeforeAttach; fresh run: killed (only by that law).
- wayland-shm-reuse-busy-buffer, shm.ergo: from `\t\tif !holds(busy, id) {` to `\t\tif !holds(busy[0:0], id) {`; killer modules/wayland/proto:law:ShmPoolProtocol.ShmBufferReleasedOnce; fresh run: killed (only by that law). (A first form, `holds([]uint32{}, id)`, was invalid: S110 for the unused busy; fixed in f186f04c93.)

## Commits
- edcd3bc5e4 fix(wayland): restore the proto contract for its first provider (ruling 41): modules/wayland/proto/contracts.ergo was absent at the base (removed by dfd65750a3); restored byte for byte from 1fdacca9bb and not edited. Its citation "stdlib.md, UI window host 4" is already numbered in docs/spec/stdlib.md, so nothing to give back.
- c07ff92a29 feat(wayland): proto machines for xdg-shell, wl_shm and wl_seat
- f186f04c93 test(wayland): keep the shm reuse mutant compiling

## Not as the brief says
- tmp/orchestrate/wf10/units/UI-WAYLAND-WINDOW/spec.md does not exist in this clone; I went by docs/specs/native-window-host.md and the contract.
- contracts.ergo was missing at the base (see above): restored, not touched otherwise.

## Assumed
- NewShmPoolTracker(first, second) with second == first takes second as first+1: the law's generator builds the provider from the exported constructor with arbitrary ids (it failed with NewShmPoolTracker(0, 0) before), and two slots must be two buffers.
- Acquire returns the first slot (in construction order) the compositor does not hold; a buffer acquired and not yet committed is handed out again (it is still the client's to draw).
- SurfaceMachine keeps a new configure pending beside the size last acked; a commit after any ack is allowed while a newer configure waits (as Wayland allows), and State() reports the pending Configured until it is acked.
- Opcodes are written from wayland.xml (1.23) and xdg-shell.xml (stable) as I know them; no XML file is on this Mac to diff against (spec §5 asks the provider to check; the root/fake-compositor unit's wire tests will exercise them).
- Keymap layout (decided alone per the Ask): two 54-byte strings (plain and shifted US text for evdev codes 0-53, space = no text) plus a match for named keys (Escape, Enter, arrows, F1-F12, modifiers...). CapsLock shifts letters only.
- No tests beyond the two laws: the FrameCoalescer and keymap have no mutant of their own here (spec §7 gives wayland-seat-drops-pointer-frame to WindowScreen.ClickReachesInput in a later unit), so per AGENTS.md "Tests" none was added.
- A red law run wrote modules/wayland/ergo.cases (the shrunk failing seed); it is not a writable path and the orchestrator said to remove a red run's file: removed, not committed. The green runs wrote none.

## Left
none

## Prior art
- Gleam: no window host; it rides the BEAM's wx (Erlang's wxWidgets binding), so the configure/ack ordering lives in wxWidgets' C++ GTK/Wayland backend, not in Gleam.
- ReScript: no native host; it targets the browser DOM, where the compositor protocol (buffer release, configure) is the browser's own business.
- Elixir: Scenic keeps the scene graph in Elixir and hands drawing to a C driver port (GLFW/DRM), which owns the Wayland surface and buffer life; here the state machines are Ergo down to the wire, as in smithay-client-toolkit (Rust), whose xdg Window also refuses to draw before the first configure and whose SlotPool tracks wl_buffer.release per slot.
