//go:build !(linux || darwin)

package v1

import "io"

// readyNow is false where the runtime cannot ask the host whether a read
// would wait: every read goes to the lineReader's read goroutine.
func readyNow(r io.Reader) bool { return false }
