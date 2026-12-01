//go:build !linux

package residue

import (
	"runtime"
	"strconv"
	"strings"
)

// reader is who reads now, for the law's record: the calling goroutine's
// number, as its stack's first line says (each rule runs on its own
// goroutine under the law).
func reader() uint64 {
	var buf [64]byte
	line := string(buf[:runtime.Stack(buf[:], false)])
	line, _ = strings.CutPrefix(line, "goroutine ")
	id, _, _ := strings.Cut(line, " ")
	n, _ := strconv.ParseUint(id, 10, 64)
	return n
}
