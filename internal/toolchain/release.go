package toolchain

import (
	"io"

	"ergo.local/prototype/internal/pinset"
)

// GoVersion is the go line of every module ergo emits (internal/sketch/lower)
// and of the runtime module each holds. It lives here, beside the release it
// selects, so a tool that builds with ergo's patched release (scripts/opcount,
// internal/opcount) needs no part of the compiler (I22 Q11: those packages
// reached the checker only through this line).
const GoVersion = "1.27"

// RuntimeGoMod is the go.mod of the runtime module every emitted module
// holds (lower.Runtime): its go line picks the release (ReleaseSource).
func RuntimeGoMod() []byte {
	return []byte("module ergo.local/prototype\n\ngo " + GoVersion + "\n")
}

// PatchedRelease is the release selected runs, with ergo's patched compile,
// built once into ergo's cache at root (Patch): the toolchain of every IR
// build.
func PatchedRelease(selected Toolchain, root string, log io.Writer) (Patched, error) {
	return PinnedRelease(selected, root, nil, log)
}

// PinnedRelease is PatchedRelease taking the patched compile from the
// tools set of pins when it has one (docs/spec/build.md, Pin archives).
func PinnedRelease(selected Toolchain, root string, pins *pinset.Source, log io.Writer) (Patched, error) {
	source, err := ReleaseSource(selected, root)
	if err != nil {
		return Patched{}, err
	}
	return Patch(PatchConfig{Cache: root, Source: source, Log: log, Pins: pins})
}

// ReleaseSource is the GOROOT of the pristine release selected runs in a
// generated module.
func ReleaseSource(selected Toolchain, root string) (string, error) {
	return SourceOf(selected, root, RuntimeGoMod())
}
