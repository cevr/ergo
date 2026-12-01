package residue

import "syscall"

// reader is who reads now, for the law's record: under the law each rule
// runs on a goroutine locked to its own thread (Run), so the thread names
// the rule's work. A thread's number is one cheap system call.
func reader() uint64 { return uint64(syscall.Gettid()) }
