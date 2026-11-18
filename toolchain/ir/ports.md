# Ports of the IR compiler patch

The IR build path compiles Ergo bodies with a patched `cmd/compile` (plan-tier §1.4). `go1.27.0.patch` is the patch, against the pristine Go release named in `lock`. Each Go release ergo pins gets one row here, written by its port (plan-tier §1.5, PORT-<ver>): at rc1 for a minor release, at once for a patch release.

Run a port from the repository root, with a pristine Go installation that holds its source (a `golang.org/toolchain` module copy is one; it is read only):

```
go run ./scripts/irport -goroot DIR -work NEW_DIR -noder
```

`irport` checks the patch against `lock`, copies the Go installation into `NEW_DIR`, applies the patch with ergo's own applier (`toolchain.ApplyPatch`; a rejected hunk is a conflict), builds the patched `cmd/compile`, runs the noder tests, and checks **stock equivalence**: without `-ergoir`, the patched compiler builds every example binary byte for byte as the pristine one does. It prints the row. Then run the agreement tests with the ported compiler (`ERGO_IRSPIKE_GOROOT_IR=NEW_DIR/goroot`, `ERGO_IRSPIKE_GOROOT_SOURCE=DIR`):

```
go test -count=1 -run 'TestIRMatchesSource|TestIRFailuresMatchSource|TestIRUnionsMatchSource|TestIRAgreesOnExamples|TestIRBodyThatDoesNotCheck' ./internal/experimental/irspike
```

A port that passes adds the line `port <release> <patch>` to `lock`: ergo builds only with a release that has one (`internal/toolchain`, Patch). A failed port pins ergo to the last ported release; a failed security-release port goes to the owner at once.

| Go | conflicts | patch lines | files | export format | noder tests | stock equivalence | agreement tests |
|---|---|---:|---|---|---|---|---|
| go1.27.4 (2026-11-12, IRT0b; the pin) | 0 of 10 hunks rejected | 1960 | 10: base/flag.go, noder/ergoir.go, noder/ergoir_call.go, noder/ergoir_expr.go, noder/ergoir_fail.go, noder/ergoir_stmt.go, noder/ergoir_text.go, noder/ergoir_text_shape.go, noder/ergoir_types.go, noder/unified.go | pkgbits V5 | ok | 55 of 55 examples | the full tier's IR tests (IRT0b r2) |
| go1.27.4 (2026-11-15, batch 21 integration: IRG6 r4's patch; the pin) | 0 hunks rejected (git apply --check) | 3245 | 14: base/flag.go, noder/ergoir.go, noder/ergoir_call.go, noder/ergoir_closure.go, noder/ergoir_expr.go, noder/ergoir_fail.go, noder/ergoir_fold.go, noder/ergoir_label.go, noder/ergoir_stmt.go, noder/ergoir_text.go, noder/ergoir_text_shape.go, noder/ergoir_types.go, noder/ergoir_union.go, noder/unified.go | pkgbits V5 | not run | not run | the full tier's IR tests at the batch-21 head |
| go1.27.4 (2026-11-17, GOBOUNDS: golang/go#83150's fix, temporary) | 0 hunks rejected (git apply --check on go1.27.0 and go1.27.4) | 4683 | 29: the patch's 25 files before GOBOUNDS, and arm64/ssa.go, ppc64/ssa.go, riscv64/ssa.go, s390x/ssa.go (+1 each) | pkgbits V5 | not run | not run on arm64, ppc64, riscv64, s390x (the fix changes their objects); unchanged on amd64 | see the request of wf10 GOBOUNDS r1 |

## Temporary fixes

The patch carries fixes of Go's own bugs in Go's own files, each until a Go release that ergo pins has the fix upstream. Each is a line of `hooks` under "Correctness fixes". A port to a release that has the fix drops its hunks and its line, and the line of its row here.

| fix | Go files | upstream | drop when |
|---|---|---|---|
| GOBOUNDS: `LoweredPanicBoundsCR` sets `xIsReg` when it moves a constant index outside 0..31 into a register, so a bounds panic reports the index, not the register's number | arm64, ppc64, riscv64, s390x `ssa.go` (+1 each) | [golang/go#83150](https://github.com/golang/go/issues/83150) | the pinned release has the fix: `TestBoundsValuesExact` (internal/toolchain) then fails on arm64, since stock Go no longer misreports there |

Without `-ergoir`, the patched compile is the stock one except for these fixes. On arm64, ppc64, riscv64 and s390x it writes another object than the stock compile for a function that panics on such an index, Only the bracketed value of that panic's message differs. On those targets the patched compile's `-V=full` line ends with ` ergo-bounds-83150` (a one-line hook in objabi/flag.go and the new objabi/ergo_identity.go), so Go's build cache, which keys a release's compile actions on that line, keeps the two compiles' objects apart; on every other target the line is the stock one and the cache is shared (internal/toolchain TestPatchedIdentityKeysTheCache). The hook goes with the four fix hunks.

ergo supports one release, the pin (`toolchain.Version`, go.mod's `toolchain` line, which `TestGoModPinsTheRelease` keeps equal): the rows of go1.27.0, go1.27.2 and go1.27.3 and their port lines are gone (IRT0b r2, owner: "use same version on both mac and here"); git history holds them.
