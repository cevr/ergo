package residue

import (
	"runtime"
	"strconv"
	"strings"
)

// reader is who reads now, for the law's record: the calling goroutine's
// number, as its stack's first line says. Each rule runs on its own
// goroutine (Run) and starts none, and a goroutine's number is never
// reused in a process, so it names the rule's work. A thread does not: a
// thread a rule's goroutine is locked to was seen running another
// goroutine's read while that rule waited on a lock (Go 1.27), so a read
// keyed by thread was billed to the rule beside its reader.
func reader() uint64 {
	var buf [64]byte
	line := string(buf[:runtime.Stack(buf[:], false)])
	line, _ = strings.CutPrefix(line, "goroutine ")
	id, _, _ := strings.Cut(line, " ")
	n, _ := strconv.ParseUint(id, 10, 64)
	return n
}
