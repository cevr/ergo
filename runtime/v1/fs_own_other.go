//go:build !linux || (!amd64 && !arm64)

package v1

// sharedExtentBytes has no extent map to read on this platform: every
// file is Unmeasured (darwin's private size is a later reader).
func sharedExtentBytes(_ string, _ uint64, _ uint64) (int, bool) { return 0, false }
