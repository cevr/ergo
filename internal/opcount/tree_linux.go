//go:build linux

package opcount

import (
	"encoding/binary"
	"fmt"
	"os"
	"syscall"
)

const perfCountHWCacheMisses = 3 // PERF_COUNT_HW_CACHE_MISSES

// OpenTree opens a tree counter of events on the calling thread, which the
// caller locks (runtime.LockOSThread) until the measured command has
// started: disabled, inherited by the processes the thread starts and
// enabled in each at its exec, as openCounter, so the caller's own threads
// are never counted.
func OpenTree(events ...Event) (*Tree, error) {
	t := &Tree{}
	for _, e := range events {
		config := uint64(perfCountHWInstr)
		if e == CacheMisses {
			config = perfCountHWCacheMisses
		}
		fd, err := openThreadCounter(perfEventAttr{
			Type:       perfTypeHardware,
			Config:     config,
			ReadFormat: perfFormatEnabled | perfFormatRunning,
			Flags:      perfFlagDisabled | perfFlagInherit | perfFlagExclKernel | perfFlagExclHV | perfFlagEnableExec,
		})
		if err != nil {
			t.Close()
			return nil, fmt.Errorf("perf_event_open of user-space %s: %w", e, err)
		}
		t.events, t.files = append(t.events, e), append(t.files, os.NewFile(uintptr(fd), "perf-"+e.String()))
	}
	return t, nil
}

// Read is the tree's count of each event so far, in event order: every
// process of the tree, running and exited. A count the kernel
// multiplexed, or one of a counter no exec enabled, is refused (decode).
func (t *Tree) Read() ([]uint64, error) {
	out := make([]uint64, len(t.files))
	le := binary.LittleEndian
	for i, f := range t.files {
		var buf [24]byte
		if n, err := syscall.Read(int(f.Fd()), buf[:]); n != len(buf) {
			return nil, fmt.Errorf("read of the %s counter: %d bytes, %v", t.events[i], n, err)
		}
		value, _, why := decode(le.Uint64(buf[0:]), le.Uint64(buf[8:]), le.Uint64(buf[16:]))
		if why != "" {
			return nil, fmt.Errorf("%s count refused: %s", t.events[i], why)
		}
		out[i] = value
	}
	return out, nil
}

func inheritFD(fd int, e Event) (*os.File, error) {
	syscall.CloseOnExec(fd)
	return os.NewFile(uintptr(fd), "perf-"+e.String()), nil
}
