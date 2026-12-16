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
- Flag, not fixed (outside Writable): modules/wayland/proto/xdg.ergo lines 28-29 set OpToplevelSetMaxSize=7 and OpToplevelSetMinSize=8, which disagree with xdg-shell.xml (7/8 there are the maximized toggles; set_min_size/set_max_size are later requests carrying two size words). The fake accepts opcodes 7/8 with either zero or two int arguments and 11/12 with two ints, so no law depends on the numbering.
- Same at the base (recorded during planning, not re-run here, outside Also-green): TestCompilerCheckAgrees, the examples/lookup layout check, TestSelfHostedLintHoldsCeilings, and 19 scripts/gate tests are red at the base and are not this unit's.

## Prior art
- Gleam: no mocking framework in the core; tests hand-write fake records of callbacks and assert with gleeunit in test bodies — closest to this unit's scripted Script events, minus the wire bytes.
- ReScript: ReScript Test with hand-rolled stub objects; module implementations are swapped at build time — fakes are plain values, which matches FakeTransport being a plain struct of queues here.
- Elixir: Bypass is the wire-level analogue, a real HTTP server on a port driven by the test; Mox injects behaviour mocks instead. This fake is Bypass-shaped but socket-free and synchronous (Step), so laws never wait.

HANDED BACK wayland-fake-compositor-and-memory-transport 064b96e01509cdab237d91a4704b5cc1f4f4b311 report at refs/ember-report/wayland-fake-compositor-and-memory-transport
