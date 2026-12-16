# Ember batch 62: 4 roadmap rows (the owner, 20:50Z 12-15: roadmap rows only)

Heads come back as origin ember/<id lowercased>. Base of all four: 473b5373179ee454d391d348b44fdd7e3ff809ec (origin wf10-keep/trial at 01:45Z 12-16).

BUILD FIRST in every lane: CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo before any ergo command.

SIBLING FILES: every private func, type and top-level let a unit declares starts with its file's stem; a function on a type of the unit's file is called in the method form.

"ergo test" takes -k <regexp> to pick laws and tests; it has no -run.

- ERGO-BUILD-ON-A-MAC-RUNS-HELLO: MAC ONLY. On a Mac, ergo build writes a signed Mach-O executable of examples/native-hello that runs and prints what the Go route prints (110 min). The owner's "Ergo builds on the Mac". Two heads it may need are at the intake and not in the base: the darwin table f7511fa7df and the arm64 C-call ABI unit d95eb6c055 (its brief says when to merge them).
- WAYLAND-FAKE-COMPOSITOR-AND-MEMORY-TRANSPORT: either host. Implement modules/wayland/fake FakeCompositor and modules/wayland/client/memory.ergo FakeTransport with 5 wire-protocol server laws (75 min). A native-hosts row; the parent of the Wayland host rows.
- SELFHOST-DEV-WATCHES-AND-RERUNS-P2: either host. DispatchExec routes `task` and `dev` to RunTask and RunDev before LookupCommand reaches runStubHook (35 min). A Go-removal row (the self-hosted CLI).
- NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P3: either host. compiler/nb2/fromcheck/{handles,caps}.ergo lower `scriptop` (`Op[A, F]`) and `testing.Script[S]` with DerivedScriptProviderHoldsAndReleases (70 min). A native-gap row.
