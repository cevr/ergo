//go:build linux

package profile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/cevr/ergo/runtime/rt"
)

// perfAttr is the kernel's struct perf_event_attr up to sample_max_stack
// (PERF_ATTR_SIZE_VER5: 112 bytes).
type perfAttr struct {
	Type           uint32
	Size           uint32
	Config         uint64
	Sample         uint64 // sample_period, or sample_freq with flagFreq
	SampleType     uint64
	ReadFormat     uint64
	Flags          uint64
	WakeupEvents   uint32
	BpType         uint32
	Config1        uint64
	Config2        uint64
	BranchSample   uint64
	RegsUser       uint64
	StackUser      uint32
	ClockID        int32
	RegsIntr       uint64
	AuxWatermark   uint32
	SampleMaxStack uint16
	reserved       uint16
}

const (
	typeHardware            = 0
	hwInstructions          = 1
	hwCacheMisses           = 3
	formatEnabled           = 1 << 0
	formatRunning           = 1 << 1
	flagDisabled            = 1 << 0
	flagInherit             = 1 << 1
	flagExclKernel          = 1 << 5
	flagExclHV              = 1 << 6
	flagComm                = 1 << 9
	flagFreq                = 1 << 10
	flagEnableExec          = 1 << 12
	flagSampleIDAll         = 1 << 18
	flagCommExec            = 1 << 24
	flagUseClockID          = 1 << 25
	flagExclCallchainKernel = 1 << 21
	openCloexec             = 1 << 3
	sampleIP                = 1 << 0
	sampleTID               = 1 << 1
	sampleTime              = 1 << 2
	sampleCallchain         = 1 << 5
	samplePeriod            = 1 << 8
	recordLost              = 2
	recordComm              = 3
	recordThrottle          = 5
	recordSample            = 9
	recordLostSamples       = 13
	miscCommExec            = 1 << 13
	contextMax              = ^uint64(0) - 4095 // PERF_CONTEXT_MAX: chain words at or above it are markers
	clockMonotonic          = 1
	ringPages               = 8
	drainEvery              = 5 * time.Millisecond
)

var (
	treeOnce   sync.Once
	treeFiles  [2]int
	treeWhyNot string
)

// ProfileRead is the counter tree's reading now: the tree TreeVariable
// handed over, opened on the first call. With no tree it fails
// ProfileOff; a count the kernel multiplexed fails ProfileNoCounter.
//
//ergo:host
//ergo:wait none
func ProfileRead() (ProfileReading, error) {
	treeOnce.Do(func() {
		treeFiles, treeWhyNot = treeFds(os.Getenv(TreeVariable))
		for _, fd := range treeFiles {
			if fd >= 0 {
				syscall.CloseOnExec(fd)
			}
		}
	})
	if treeWhyNot != "" {
		return ProfileReading{}, ProfileOff{Reason: treeWhyNot}
	}
	var out ProfileReading
	for i, fd := range treeFiles {
		if fd < 0 {
			continue
		}
		v, err := readCount(fd)
		if err != nil {
			return ProfileReading{}, ProfileNoCounter{Event: eventName(i), Reason: err.Error()}
		}
		if i == 0 {
			out.Instructions = v
		} else {
			out.CacheMisses = v
		}
	}
	return out, nil
}

func eventName(i int) string {
	if i == 0 {
		return "instructions:u"
	}
	return "cache-misses:u"
}

// readCount reads a counter opened with formatEnabled|formatRunning: its
// value, refused when no exec enabled it or the kernel multiplexed it.
func readCount(fd int) (uint64, error) {
	var buf [24]byte
	n, err := syscall.Read(fd, buf[:])
	if err != nil || n != len(buf) {
		return 0, fmt.Errorf("read %d bytes of 24: %v", n, err)
	}
	value, enabled, running := binary.NativeEndian.Uint64(buf[0:]), binary.NativeEndian.Uint64(buf[8:]), binary.NativeEndian.Uint64(buf[16:])
	switch {
	case enabled == 0:
		return 0, errors.New("the counter was never enabled: the program was not exec'd under it")
	case running < enabled:
		return 0, fmt.Errorf("Multiplexed: the counter ran %d of %d ns enabled, so the count is short", running, enabled)
	}
	return value, nil
}

func open(attr perfAttr, cpu int) (int, error) {
	attr.Size = uint32(unsafe.Sizeof(attr))
	fd, _, errno := syscall.Syscall6(syscall.SYS_PERF_EVENT_OPEN, uintptr(unsafe.Pointer(&attr)), 0, uintptr(cpu), ^uintptr(0), openCloexec, 0)
	if errno != 0 {
		return -1, errno
	}
	return int(fd), nil
}

// sampleRate is the kernel's perf_event_max_sample_rate; the sampler asks
// for half as many samples a second, below the rate at which the kernel
// throttles it.
func sampleRate() uint64 {
	data, err := os.ReadFile("/proc/sys/kernel/perf_event_max_sample_rate")
	if err != nil {
		return 1000
	}
	r, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	if err != nil || r == 0 {
		return 1000
	}
	return r
}

func onlineCPUs() ([]int, error) {
	data, err := os.ReadFile("/sys/devices/system/cpu/online")
	if err != nil {
		return nil, err
	}
	var cpus []int
	for _, r := range strings.Split(strings.TrimSpace(string(data)), ",") {
		lo, hi, ranged := strings.Cut(r, "-")
		a, err := strconv.Atoi(lo)
		if err != nil {
			return nil, fmt.Errorf("cpu list %q", data)
		}
		b := a
		if ranged {
			if b, err = strconv.Atoi(hi); err != nil {
				return nil, fmt.Errorf("cpu list %q", data)
			}
		}
		for c := a; c <= b; c++ {
			cpus = append(cpus, c)
		}
	}
	return cpus, nil
}

type sample struct {
	pid    uint32
	time   uint64
	weight uint64
	chain  []uint64
}

type sampler struct {
	fds     []int
	rings   [][]byte
	mu      sync.Mutex
	samples []sample
	execs   map[uint32]uint64
	lost    uint64
	thrott  uint64
	stop    chan struct{}
	stopped chan struct{}
}

// openSampler opens one sampling event per online CPU on the calling
// (locked) thread: user instructions at the kernel's highest rate, each
// sample with its leaf, its process, its CLOCK_MONOTONIC time, its period
// and its user call chain (the frame-pointer chain: the dev tier keeps
// frame pointers); disabled, inherited and enabled at the child's exec.
// An inherited event cannot be mapped per task, so it is per CPU.
func openSampler() (*sampler, error) {
	cpus, err := onlineCPUs()
	if err != nil {
		return nil, err
	}
	s := &sampler{execs: map[uint32]uint64{}, stop: make(chan struct{}), stopped: make(chan struct{})}
	size := (1 + ringPages) * os.Getpagesize()
	for _, cpu := range cpus {
		fd, err := open(perfAttr{
			Type:           typeHardware,
			Config:         hwInstructions,
			Sample:         max(1, sampleRate()/2),
			SampleType:     sampleIP | sampleTID | sampleTime | sampleCallchain | samplePeriod,
			Flags:          flagDisabled | flagInherit | flagExclKernel | flagExclHV | flagComm | flagFreq | flagEnableExec | flagSampleIDAll | flagCommExec | flagUseClockID | flagExclCallchainKernel,
			ClockID:        clockMonotonic,
			SampleMaxStack: 64,
		}, cpu)
		if err != nil {
			s.close()
			return nil, fmt.Errorf("perf_event_open of sampled user instructions on cpu %d: %w", cpu, err)
		}
		s.fds = append(s.fds, fd)
		ring, err := syscall.Mmap(fd, 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
		if err != nil {
			s.close()
			return nil, fmt.Errorf("mmap of cpu %d's ring of samples: %w (perf_event_mlock_kb)", cpu, err)
		}
		s.rings = append(s.rings, ring)
	}
	go s.drainLoop()
	return s, nil
}

// isClosed reports whether c is closed, without waiting.
func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// drainLoop empties the rings while the program runs. It is the sampler's
// own goroutine, no task's: no task waits on it but ProfileSample, which
// parks on the program's end and stops it after.
func (s *sampler) drainLoop() {
	defer close(s.stopped)
	t := time.NewTicker(drainEvery)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			s.drain()
		}
	}
}

func (s *sampler) drain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	page := os.Getpagesize()
	var rec []byte
	for _, ring := range s.rings {
		meta := unsafe.Pointer(&ring[0])
		head := atomic.LoadUint64((*uint64)(unsafe.Add(meta, 1024)))
		tail := atomic.LoadUint64((*uint64)(unsafe.Add(meta, 1032)))
		data := ring[page:]
		n := uint64(len(data))
		for tail < head {
			var hdr [8]byte
			for i := range hdr {
				hdr[i] = data[(tail+uint64(i))%n]
			}
			typ, misc, size := binary.NativeEndian.Uint32(hdr[:]), binary.NativeEndian.Uint16(hdr[4:]), uint64(binary.NativeEndian.Uint16(hdr[6:]))
			if size < 8 {
				break
			}
			rec = rec[:0]
			for i := uint64(0); i < size; i++ {
				rec = append(rec, data[(tail+i)%n])
			}
			s.record(typ, misc, rec)
			tail += size
		}
		atomic.StoreUint64((*uint64)(unsafe.Add(meta, 1032)), tail)
	}
}

// record takes one record: a sample (ip, pid/tid, time, period, then nr
// and the chain: the kernel's record order, not the bits' order), an exec, a loss or a throttle.
func (s *sampler) record(typ uint32, misc uint16, rec []byte) {
	word := func(off int) uint64 { return binary.NativeEndian.Uint64(rec[off:]) }
	switch typ {
	case recordSample:
		if len(rec) < 48 {
			return
		}
		ip, pid, at, period, nr := word(8), binary.NativeEndian.Uint32(rec[16:]), word(24), word(32), int(word(40))
		if nr < 0 || len(rec) < 48+8*nr {
			return
		}
		chain := []uint64{ip}
		for i := 0; i < nr; i++ {
			pc := word(48 + 8*i)
			if pc >= contextMax || (len(chain) == 1 && pc == ip) {
				continue
			}
			chain = append(chain, pc)
		}
		s.samples = append(s.samples, sample{pid: pid, time: at, weight: period, chain: chain})
	case recordComm:
		if misc&miscCommExec != 0 && len(rec) >= 24 {
			pid := binary.NativeEndian.Uint32(rec[8:])
			at := word(len(rec) - 8)
			if at > s.execs[pid] {
				s.execs[pid] = at
			}
		}
	case recordLost, recordLostSamples:
		if len(rec) >= 24 {
			s.lost += word(16)
		} else {
			s.lost++
		}
	case recordThrottle:
		s.thrott++
	}
}

func (s *sampler) close() {
	for _, r := range s.rings {
		syscall.Munmap(r)
	}
	for _, fd := range s.fds {
		syscall.Close(fd)
	}
}

// ProfileSample runs the program at path with args, exactly env and in dir
// under the counter tree (user instructions and cache misses of the
// process tree from its exec, handed to it in TreeVariable, with
// RegionsVariable naming a file for its regions) and the sampler, waits
// for its end and gives what it measured. The program's own samples are
// those of its process from its last exec on.
//
//ergo:host
//ergo:wait caller
func ProfileSample(t *rt.Task, path string, args []string, env map[string]string, dir string) (ProfileRun, error) {
	if fi, err := os.Stat(path); err != nil || fi.IsDir() {
		reason := "a directory"
		if err != nil {
			reason = err.Error()
		}
		return ProfileRun{}, ProfileFailed{Name: path, Reason: reason}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var tree []*os.File
	defer func() {
		for _, f := range tree {
			f.Close()
		}
	}()
	for i, config := range []uint64{hwInstructions, hwCacheMisses} {
		fd, err := open(perfAttr{
			Type:       typeHardware,
			Config:     config,
			ReadFormat: formatEnabled | formatRunning,
			Flags:      flagDisabled | flagInherit | flagExclKernel | flagExclHV | flagEnableExec,
		}, -1)
		if err != nil {
			return ProfileRun{}, ProfileNoCounter{Event: eventName(i), Reason: "perf_event_open: " + err.Error()}
		}
		tree = append(tree, os.NewFile(uintptr(fd), "perf-"+eventName(i)))
	}
	s, err := openSampler()
	if err != nil {
		return ProfileRun{}, ProfileNoCounter{Event: "instructions:u sampled", Reason: err.Error()}
	}
	defer s.close()
	scratch, err := os.MkdirTemp("", "ergo-profile-")
	if err != nil {
		return ProfileRun{}, ProfileFailed{Name: path, Reason: err.Error()}
	}
	defer os.RemoveAll(scratch)
	regions := scratch + "/regions.json"
	keys := make([]string, 0, len(env))
	for k := range env {
		if k != TreeVariable && k != RegionsVariable {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	cmd := &exec.Cmd{Path: path, Args: append([]string{path}, args...), Dir: dir, ExtraFiles: tree}
	for _, k := range keys {
		cmd.Env = append(cmd.Env, k+"="+env[k])
	}
	cmd.Env = append(cmd.Env, TreeVariable+"=instructions=3,cache-misses=4", RegionsVariable+"="+regions)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	t.Check()
	if err := cmd.Start(); err != nil {
		close(s.stop)
		<-s.stopped
		return ProfileRun{}, ProfileFailed{Name: path, Reason: err.Error()}
	}
	// A stop of the caller's task kills the program's group; the group's id
	// is the program's pid, which nothing reaps before Wait below.
	// The caller's task parks on the program's end (rt.Park), so a clock's
	// domain sees it wait: the program's waiter wakes it (rt.Wake).
	waited := make(chan struct{})
	var waitErr error
	go func() {
		err := cmd.Wait()
		rt.Wake(t, waited, func() { waitErr = err; close(waited) })
	}()
	parked := rt.Park(t, waited, t.Done(), func() bool { return isClosed(waited) })
	stopped := false
	select {
	case <-waited:
	case <-t.Done():
		stopped = true
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-waited
	}
	parked.Unpark()
	close(s.stop)
	<-s.stopped
	if stopped {
		panic(rt.Interrupted)
	}
	s.drain()
	run := ProfileRun{Stdout: stdout.String(), Stderr: stderr.String(), Lost: s.lost, Throttled: s.thrott}
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok {
		run.Status = ws.ExitStatus()
		if ws.Signaled() {
			run.Status = 128 + int(ws.Signal())
		}
	} else if waitErr != nil {
		return ProfileRun{}, ProfileFailed{Name: path, Reason: waitErr.Error()}
	}
	for i, f := range tree {
		v, err := readCount(int(f.Fd()))
		if err != nil {
			return ProfileRun{}, ProfileNoCounter{Event: eventName(i), Reason: err.Error()}
		}
		if i == 0 {
			run.Instructions = v
		} else {
			run.CacheMisses = v
		}
	}
	root := uint32(cmd.Process.Pid)
	since := s.execs[root]
	for _, x := range s.samples {
		if x.pid != root || x.time < since {
			continue
		}
		run.Ips = append(run.Ips, x.chain[0])
		run.Weights = append(run.Weights, x.weight)
		run.ChainLens = append(run.ChainLens, uint64(len(x.chain)))
		run.Chains = append(run.Chains, x.chain...)
	}
	if data, err := os.ReadFile(regions); err == nil {
		run.Regions = string(data)
	}
	return run, nil
}
