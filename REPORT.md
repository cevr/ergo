# wayland-fake-compositor-and-memory-transport — hand-back

Digest: modules/wayland/client now provides FakeTransport (in-order byte+descriptor queues, typed TransportClosed at a closed peer, owned Closer) and MemoryShmBuffer (shared memory named by the descriptor its DupFD hands out), and modules/wayland/fake provides a deterministic wire-level FakeCompositor passing all five fake laws. A window host can now be proved against real Wayland bytes in memory, with no socket and no clock. The pong-serial mutant is killed.
Head: 064b96e01509cdab237d91a4704b5cc1f4f4b311
Branch: ember/wayland-fake-compositor-and-memory-transport (pushed after each green commit)
Base: 473b5373179ee454d391d348b44fdd7e3ff809ec

## Commits
- 9b11b2ea86 feat(wayland): in-memory FakeTransport and MemoryShmBuffer — restored client contract byte-for-byte (blob 13a55a3f5f9d38da1317cad87916af9aac49b9ac, verified against 1fdacca9bb) plus memory.ergo.
- 1e706a5978 feat(wayland): deterministic FakeCompositor over FakeTransport — compositor.ergo + compositor_test.ergo (5 tests).
- 15ea6734b3 test(wayland): add wayland-xdg-pong-wrong-serial mutant row.
- 064b96e015 docs(spec): name the fake compositor laws in stdlib UI window host — one sentence in docs/spec/stdlib.md item 4.

## Done law
- At base 473b5373: exit 1, last line "missing fake/compositor.ergo or client/memory.ergo" (recorded before implementation; red as expected).
- At head 064b96e0: exit 0. Last lines: "ok ProtocolViolationFailsTyped" / "PASS (5 tests)". All five laws ok: HandshakeAdvertisesGlobalsAndConfigures, PingPongAlwaysReplies, CommitWritesPixelsAndReleasesOldBuffer, PointerAndKeyEventsMapToInput, ProtocolViolationFailsTyped.
  Adaptations to the printed line, semantics unchanged: mktemp dir is under the scratch directory, the log is kept at scratch done-log.txt instead of being removed, and Go builds carry GOMAXPROCS=4. Every heavy command ran through slot.sh, one at a time.

## Also green (each quoted with its exit code)
1. Build + lint + fmt --check (client and fake, one path at a time): exit 0. Output: "./client: no diagnostics", "./fake: no diagnostics", all four files already formatted.
2. go run ./scripts/mutants -check-apply modules/wayland: exit 0. Output: "check-apply: 0 rows do not apply".
3. Fresh mutant run ^wayland-xdg-pong-: exit 0. Output: "mutants: 1 judged: 1 killed" — "wayland-xdg-pong-wrong-serial: killed modules/wayland/fake:PingPongAlwaysReplies fail".

## Ledger row
- name: wayland-xdg-pong-wrong-serial
- file: modules/wayland/fake/compositor.ergo
- from: "lastPing: v.Serial, pingPend: true"
- to: "lastPing: v.Serial + uint32(1), pingPend: true"
- killer: modules/wayland/fake:PingPongAlwaysReplies
- fresh run: above (1 judged, 1 killed, ALSO3 exit 0).

## Other checks run
- bin/ergo check ./client: exit 0 (diagnostics empty). The Transport law is reported skipped at check time because the package initializer (nettest pipe) cannot run at check time; exit stays 0.
- bin/ergo check ./fake: exit 0 (diagnostics empty).
- bin/ergo test ./client: exit 0, "PASS (0 tests)"; the runner notes the Transport law runs where Transport has a provider and none is in this package or its imports.
- bin/ergo fmt on every touched .ergo file: exit 0 (formatted).
- go run ./scripts/residue after commits: exit 0, silent.
- No ergo.cases files were generated in client/ or fake/ (verified by listing), so none are committed or restored.

## Assumed
- Pushes follow the orchestrator hand-back instruction for this unit (branch pushed per green commit; report pushed as the orphan ref below), over the brief template's generic never-push line.
- Screen contract not restored: this unit provides only the client contract; a contract with no provider stays out.
- Descriptor identity in memory: Send dup-copies each descriptor into a package transit queue tagged with the sender's number, and DupFD/Send register every dup number as an alias of the same memory, so ShmForFDNum resolves at every hop. Measured during development: a MappedShm view's Close originally closed the shared memory (stage code 11: second WriteBGRA failed), so MappedShm.Close now releases nothing — dropping a mapping is not closing the memfd; only the owning MemoryShmBuffer.Close ends the memory.
- FakeCompositor holds received descriptors in plain fdCell queues (waiting / peeked front / held pool descriptors) because []net.FD cannot live in a sync.Ref or Concat under the ownership rules; consumed pool descriptors stay held so their numbers stay named.
- Laws are test declarations in compositor_test.ergo; handshake() is a plain func returning a status struct because assert stands only in test/law bodies.

## Left
- Transport.ClosedTransportFailsClosed (client contracts law) is not executed by ergo test ./client in this layout (PASS 0 tests; check-time skip due to the nettest initializer). Exit 0 both ways; the five fake tests exercise the transport end to end, including closed-peer handling. Follow-up for the client package owner if the law must run here.
- Round 1 flag RETRACTED in round 2: proto/xdg.ergo OpToplevelSetMaxSize=7 / OpToplevelSetMinSize=8 agree with xdg-shell.xml (see Round 2); the disagreement was in this report's table, and the fake's either-numbering acceptance it described is removed in round 2.
- Same at the base (recorded during planning, not re-run here, outside Also-green): TestCompilerCheckAgrees, the examples/lookup layout check, TestSelfHostedLintHoldsCeilings, and 19 scripts/gate tests are red at the base and are not this unit's.

## Prior art
- Gleam: no mocking framework in the core; tests hand-write fake records of callbacks and assert with gleeunit in test bodies — closest to this unit's scripted Script events, minus the wire bytes.
- ReScript: ReScript Test with hand-rolled stub objects; module implementations are swapped at build time — fakes are plain values, which matches FakeTransport being a plain struct of queues here.
- Elixir: Bypass is the wire-level analogue, a real HTTP server on a port driven by the test; Mox injects behaviour mocks instead. This fake is Bypass-shaped but socket-free and synchronous (Step), so laws never wait.

## Round 2

Correction, measured by the root from xdg-shell.xml (stable): xdg_toplevel requests in order are 0 destroy, 1 set_parent, 2 set_title, 3 set_app_id, 4 show_window_menu, 5 move, 6 resize, 7 set_max_size, 8 set_min_size, 9 set_maximized, 10 unset_maximized, 11 set_fullscreen, 12 unset_fullscreen, 13 set_minimized. proto/xdg.ergo (OpToplevelSetMaxSize=7, OpToplevelSetMinSize=8) agrees with the XML; round 1's Left flag above was wrong and is retracted.

Change (writable: modules/wayland/fake, modules/wayland/testdata/mutants.json): the fake decodes xdg_toplevel size requests by proto's constants only — opcode 7 set_max_size, opcode 8 set_min_size — recording each request's two size words as the toplevel's max/min limits (new minW/minH/maxW/maxH fields on the toplevel object). Removed: the zero-argument acceptance at 7/8 and the two-size-words acceptance at 11/12; the requests share an arity, so the branches are told apart by opcode alone and a swapped client now lands in the wrong limit (or, for 11/12, an unknown-request violation).

Law: ToplevelLimitsKept (modules/wayland/fake/compositor_test.ergo) sends proto.SetMinSize(topId, 320, 240) then proto.SetMaxSize(topId, 1920, 1080), steps, and asserts no violation and limits [320, 240, 1920, 1080].
- RED against the round-1 decode at 064b96e015 (law compiled with only the new limit fields added; decode untouched): exit 1, last line "error: 1 of 6 tests failed"; failure line "FAIL ToplevelLimitsKept: assert failed at compositor_test.ergo:735:2: limitsOf(r.f) == []int{320, 240, 1920, 1080}: left []int{0, 0, 0, 0}, right []int{320, 240, 1920, 1080}".
- GREEN at head b1e6ee5d: PASS (6 tests), exit 0.

Ledger row (appended at END of the array): wayland-xdg-size-opcodes-swapped — from "\tif m.Opcode == opToplevelSetMaxSize {" to "\tif m.Opcode == opToplevelSetMinSize {" in modules/wayland/fake/compositor.ergo, killer modules/wayland/fake:ToplevelLimitsKept. Fresh run ^wayland-xdg-size-: exit 0, "mutants: 1 judged: 1 killed" (killed by ToplevelLimitsKept).

Round 1 lines re-run at head b1e6ee5d2c16b6ccb30c67410e150da4ba69e561:
- Done line: exit 0, last lines "ok ToplevelLimitsKept" / "PASS (6 tests)".
- Also-green 1 (build, lint client+fake, fmt --check): exit 0, no diagnostics.
- Also-green 2 (mutants -check-apply): exit 0, "check-apply: 0 rows do not apply".
- Also-green 3 (fresh ^wayland-xdg-pong-): exit 0, "mutants: 1 judged: 1 killed".
- go run ./scripts/residue: exit 0, silent.

Commits: a4c60b761f feat(wayland): decode toplevel size limits by opcode only; b1e6ee5d2c test(wayland): add wayland-xdg-size-opcodes-swapped mutant row. Branch pushed after each green commit.

HANDED BACK wayland-fake-compositor-and-memory-transport b1e6ee5d2c16b6ccb30c67410e150da4ba69e561 report at refs/ember-report/wayland-fake-compositor-and-memory-transport

## Round 3

Ruling applied: the fake accepts every request proto declares. onToplevel now decodes xdg_toplevel 0..13 by proto-mirroring named constants (opToplevelSetParent=1 ... opToplevelSetMinimized=13) with the XML's argument shapes: set_parent one nullable object; show_window_menu seat/serial/x/y; move seat/serial; resize seat/serial/edges; set_max_size/set_min_size two size words recorded as limits (round 2, unchanged); set_fullscreen one nullable output object; unset_fullscreen, set_maximized, unset_maximized, set_minimized none. The toplevel object records maximized/fullscreen/minimized bools beside min/max limits. Only opcode 14+ falls through to the unknown-xdg_toplevel-request violation. (Round 2's decode had 9 with the wrong shape [Object,Int,Int] and 11/12 falling through to the violation.)

Sweep: xdg_wm_base 0..3 (destroy, create_positioner, get_xdg_surface, pong) and xdg_surface 0..4 (destroy, get_toplevel, get_popup, set_window_geometry, ack_configure) were ALL already accepted by the fake before round 3; nothing was missing there. Only toplevel 11/12 were missing (and 9 had the wrong shape). The new law covers all three interfaces anyway.

Law: AllDeclaredRequestsAccepted (modules/wayland/fake/compositor_test.ergo) sends toplevel 1-8, then 9/11/13 with intermediate flagsOf asserts, then 10/12, asserting the limits stay [320, 240, 1920, 1080] and flags track [maximized, fullscreen, minimized]; then wm_base 1/2/3(pong serial 42)/0 and xdg_surface 3/4(ack)/1(get_toplevel 42)/2(get_popup 43)/0 plus destroys of 42 — no violation anywhere — and finally raw opcode 14 on the toplevel, asserting the typed violation (errInvalidMethod=1). Requests proto has no builder for are sent as raw words.
- RED against the round-2 decode at b1e6ee5d2c (law compiled with only the new flag fields added; decode untouched): exit 1, last line "error: 1 of 7 tests failed"; failure line "FAIL AllDeclaredRequestsAccepted: assert failed at compositor_test.ergo:799:2: flagsOf(r.f) == []bool{true, false, false}: left []bool{false, false, false}, right []bool{true, false, false}".
- GREEN at head c9b3e1ac77: PASS (7 tests), exit 0.

Ledger row (appended at END of the array): wayland-xdg-set-fullscreen-unhandled — from "\tif m.Opcode == opToplevelSetFullscreen {" to "\tif m.Opcode == uint16(99) {" in modules/wayland/fake/compositor.ergo, killer modules/wayland/fake:AllDeclaredRequestsAccepted. Fresh run ^wayland-xdg-set-fullscreen-: exit 0, "mutants: 1 judged: 1 killed" (killed by AllDeclaredRequestsAccepted).

Round 1 lines re-run at head c9b3e1ac77f53901388af0d23d4cd769fc31a965:
- Done line: exit 0, last lines "ok AllDeclaredRequestsAccepted" / "PASS (7 tests)".
- Also-green 1 (build, lint client+fake, fmt --check): exit 0, no diagnostics.
- Also-green 2 (mutants -check-apply): exit 0, "check-apply: 0 rows do not apply".
- Also-green 3 (fresh ^wayland-xdg-pong-): exit 0, "mutants: 1 judged: 1 killed".
- Fresh ^wayland-xdg-size- (round 2): exit 0, "mutants: 1 judged: 1 killed".
- go run ./scripts/residue: exit 0, silent.

Commits: ae11b1ec79 feat(wayland): accept every proto-declared xdg request; c9b3e1ac77 test(wayland): add wayland-xdg-set-fullscreen-unhandled mutant row. Branch pushed after each green commit.

HANDED BACK wayland-fake-compositor-and-memory-transport c9b3e1ac77f53901388af0d23d4cd769fc31a965 report at refs/ember-report/wayland-fake-compositor-and-memory-transport

## Round 4

Merge of old head c9b3e1ac77 with trial tip d72ca8a5224c2c7346da1e2179fb58e3ce20f543: merge commit 273d7a7a4a (no conflicts). internal/linked and prebuilt files carry the trial's content from the merge; nothing under internal/linked or prebuilt_darwin_arm64_live.ergo was committed from this Mac; linked is stale. Fix commit 1ac4fec3d02b066af6d6a56eb46ba9ee863d55d9 pushed to ember/wayland-fake-compositor-and-memory-transport (fast-forward, no force).

S108 refusal reproduced at the merge of the old head (273d7a7a4a):
- `cd modules/wayland && ../../bin/ergo check ./...`: exit 1; last output line "github.com/cevr/ergo/modules/wayland/client: check failed"; diagnostic: `client/memory.ergo: S108: law Transport.ClosedTransportFailsClosed, declared at contracts.ergo:64:6, cannot run at FakeTransport: its values have no generator: queue.Queue[[]uint8] is an operation type with no builder: neither queue nor queuetest, as this package sees them, declares a New<X> with no row whose X provides it; bind one in a named context of a test file, let Name = context { Transport: … }, and the law runs under it; no named context of a package of module github.com/cevr/ergo/modules/wayland builds one (types.md, Laws 10)`.
- The same from the repo root: `./bin/ergo check ./modules/wayland/...`: exit 1, same S108 and "check failed" line.
- Also at the merge: `ergo check --strict ./client` exited 1 with "check --strict: not decided: law Transport.ClosedTransportFailsClosed (skipped: the package initializer at memory.ergo:45:5 cannot run at check time: check-time evaluation does not run a Go function (newPipeNet), even a pure one)" (non-strict check exited 0 with that obligation skipped).

Fix at its cause (writable: modules/wayland/client/**):
- New `modules/wayland/client/memory_test.ergo`: named context `let onMemoryTransport = context { Transport: freshEnd() }`; `freshEnd()` builds a fresh `FakeTransport` from `NewPair()` and closes its unused peer (`b.Close()`), so each law case gets a fresh open memory transport and releases the peer. The module judgment now sees a named context of a package of module wayland feeding Transport on FakeTransport: no S108, and the law runs under onMemoryTransport.
- `modules/wayland/client/memory.ergo`: the package initializer's `let shmNet = nettest.NewPipe()` became `let shmNetRef = sync.NewRef[option.Option[nettest.Pipe]](option.None)` plus `func shmNet() nettest.Pipe`, which makes the pipe once on first use (`NewMemoryShmBuffer` calls `shmNet()` for `ListenUnix`/`DialUnix`). The package initializer no longer calls the Go extern `nettest.NewPipe`, so check-time evaluation decides the law instead of skipping it.

At new head 1ac4fec3d02b066af6d6a56eb46ba9ee863d55d9:
- S108 gone: `cd modules/wayland && ../../bin/ergo check ./...`: exit 0; client JSON "checked":true, "diagnostics":[], obligation "name":"law Transport.ClosedTransportFailsClosed under onMemoryTransport","status":"passed","cases":100,"evidence":"tested"; final lines "ergo check: github.com/cevr/ergo/modules/wayland/client: no proof of it is kept" ... "ergo check: 1 of 4 packages proved and skipped, 3 checked" (last line before the appended exit record).
- Check-time decision: `ergo check --strict ./client`: exit 0 (law Transport.ClosedTransportFailsClosed under onMemoryTransport passed, 100 cases).
- Client law in test build: `ergo test ./client --fresh`: exit 0; "ok law Transport.ClosedTransportFailsClosed under onMemoryTransport (100 cases) (evaluated)" / "PASS (1 tests)".
- BRIEF Done line at new head: exit 0 (BUILDTEST_RC=0, DONE_RC=0), last line "PASS (7 tests)" (HandshakeAdvertisesGlobalsAndConfigures, PingPongAlwaysReplies, CommitWritesPixelsAndReleasesOldBuffer, PointerAndKeyEventsMapToInput, ProtocolViolationFailsTyped, ToplevelLimitsKept, AllDeclaredRequestsAccepted).
- Also-green 1 (build; lint client and fake; fmt --check client and fake): exit 0, no diagnostics, client/contracts, client/memory, client/memory_test, fake/compositor, fake/compositor_test all formatted.
- Also-green 2 (`go run ./scripts/mutants -check-apply modules/wayland`): exit 0, "check-apply: 0 rows do not apply".
- Also-green 3 (fresh `-run '^wayland-xdg-pong-' modules/wayland`): exit 0, "mutants: 1 judged: 1 killed" (wayland-xdg-pong-wrong-serial killed by modules/wayland/fake:PingPongAlwaysReplies).
- Both earlier mutants still killed at new head: fresh `^wayland-xdg-size-`: exit 0, "mutants: 1 judged: 1 killed" (ToplevelLimitsKept); fresh `^wayland-xdg-set-fullscreen-`: exit 0, "mutants: 1 judged: 1 killed" (AllDeclaredRequestsAccepted).
- `go run ./scripts/residue`: exit 0, silent.
- Round 1's Left item (Transport.ClosedTransportFailsClosed not executed by ergo test ./client; check-time skip from the nettest initializer) is resolved: the law now runs under onMemoryTransport and passes at both test time and check time.

HANDED BACK wayland-fake-compositor-and-memory-transport 1ac4fec3d02b066af6d6a56eb46ba9ee863d55d9 report at refs/ember-report/wayland-fake-compositor-and-memory-transport
