package sketchfront

import (
	"io"

	"ergo.local/prototype/internal/pinset"
	"ergo.local/prototype/internal/toolchain"
)

// PatchedRelease is toolchain.PatchedRelease: the release selected runs,
// with ergo's patched compile, built once into ergo's cache at root: the
// toolchain of every IR build (BuildRequest.IR).
func PatchedRelease(selected toolchain.Toolchain, root string, log io.Writer) (toolchain.Patched, error) {
	return toolchain.PatchedRelease(selected, root, log)
}

// PinnedRelease is toolchain.PinnedRelease (docs/spec/build.md, Pin
// archives).
func PinnedRelease(selected toolchain.Toolchain, root string, pins *pinset.Source, log io.Writer) (toolchain.Patched, error) {
	return toolchain.PinnedRelease(selected, root, pins, log)
}

// ReleaseSource is toolchain.ReleaseSource: the GOROOT of the pristine
// release selected runs in a generated module.
func ReleaseSource(selected toolchain.Toolchain, root string) (string, error) {
	return toolchain.ReleaseSource(selected, root)
}
