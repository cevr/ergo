package exec

import (
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cevr/ergo/runtime/rt"
)

// ExecUnsupported is exec.Unsupported: an operation (PTY allocation, FD
// reattachment, or cross-process wait) is not supported on this OS or
// provider.
type ExecUnsupported struct {
	Reason string
}

func (e ExecUnsupported) Error() string {
	if e.Reason == "" {
		return "exec: operation unsupported on this OS"
	}
	return "exec: " + e.Reason
}

// ExecWinsize is exec.Winsize: terminal dimensions in character cells
// and pixels.
type ExecWinsize struct {
	Rows    int
	Cols    int
	XPixels int
	YPixels int
}

// ExecValidWinsize reports whether ws holds valid kernel winsize bounds.
func ExecValidWinsize(ws ExecWinsize) bool {
	return ws.Rows > 0 && ws.Cols > 0 &&
		ws.Rows <= 65535 && ws.Cols <= 65535 &&
		ws.XPixels >= 0 && ws.YPixels >= 0 &&
		ws.XPixels <= 65535 && ws.YPixels <= 65535
}

// PTY is exec.PTY: an owned pseudo-terminal master descriptor allocated
// by OpenPTY or adopted across server replacement by ReattachPTY.
type PTY struct {
	mu        sync.Mutex
	readMu    sync.Mutex
	closed    bool
	master    *os.File
	slave     *os.File
	slavePath string
	wakeOnce  sync.Once
	closeCh   chan struct{}
	mem       *MemSessions
	memFD     int
}

// runtimeOnly implements exec.PTY's private operation (runtime/v1/sealed.go).
func (*PTY) runtimeOnly() {}

// Close releases p and any open slave handle. A second Close does nothing.
//
//ergo:wait none
func (p *PTY) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	master := p.master
	slave := p.slave
	mem := p.mem
	memFD := p.memFD
	p.master = nil
	p.slave = nil
	p.slavePath = ""
	p.mem = nil
	p.memFD = -1
	p.wakeOnce.Do(func() {
		if p.closeCh != nil {
			close(p.closeCh)
		}
	})
	p.mu.Unlock()

	if mem != nil {
		mem.closeFD(memFD)
		return
	}
	if slave != nil {
		_ = slave.Close()
	}
	if master != nil {
		_ = master.Close()
	}
}

// CloseSlave closes the parent's slave terminal handle if still held open
// while keeping the master descriptor open.
//
//ergo:wait none
func (p *PTY) CloseSlave() {
	if p == nil {
		return
	}
	p.mu.Lock()
	slave := p.slave
	p.slave = nil
	p.mu.Unlock()
	if slave != nil {
		_ = slave.Close()
	}
}

// Fd returns p's master file descriptor number, or -1 if closed.
//
//ergo:host
//ergo:wait none
func (p *PTY) Fd() int {
	if p == nil {
		return -1
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return -1
	}
	if p.mem != nil {
		return p.memFD
	}
	if p.master != nil {
		return osFileFd(p.master)
	}
	return -1
}

// DupFD duplicates p's master descriptor with close-on-exec set and
// returns the raw descriptor number.
//
//ergo:host
//ergo:wait none
func (p *PTY) DupFD() (int, error) {
	if p == nil {
		return -1, ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return -1, ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	if p.mem != nil {
		return p.mem.dupPTYFD(p.memFD)
	}
	if p.master == nil {
		return -1, ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	return osDupFileRaw(p.master, "pty")
}

// SlavePath returns the slave terminal device path if known, or "".
//
//ergo:wait none
func (p *PTY) SlavePath() string {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ""
	}
	return p.slavePath
}

// Size reads the current window size of p (TIOCGWINSZ).
//
//ergo:host
//ergo:wait none
func (p *PTY) Size() (ExecWinsize, error) {
	if p == nil {
		return ExecWinsize{}, ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	p.mu.Lock()
	closed := p.closed
	master := p.master
	mem := p.mem
	memFD := p.memFD
	p.mu.Unlock()
	if closed {
		return ExecWinsize{}, ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	if mem != nil {
		return mem.ptySize(memFD)
	}
	return ptyGetSizeOS(master)
}

// Resize sets the terminal window size of p (TIOCSWINSZ).
//
//ergo:host
//ergo:wait none
func (p *PTY) Resize(ws ExecWinsize) error {
	if !ExecValidWinsize(ws) {
		return ExecFailed{Name: "pty", Reason: "invalid terminal window size"}
	}
	if p == nil {
		return ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	p.mu.Lock()
	closed := p.closed
	master := p.master
	mem := p.mem
	memFD := p.memFD
	p.mu.Unlock()
	if closed {
		return ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	if mem != nil {
		return mem.ptyResize(memFD, ws)
	}
	return ptySetSizeOS(master, ws)
}

// Read reads available bytes from p's master descriptor, returning "" on
// EOF when the slave closes. A stop of t interrupts the wait.
//
//ergo:host
//ergo:wait caller
func (p *PTY) Read(t *rt.Task) (string, error) {
	t.Check()
	if p == nil {
		return "", ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	p.readMu.Lock()
	defer p.readMu.Unlock()

	p.mu.Lock()
	closed := p.closed
	master := p.master
	closeCh := p.closeCh
	mem := p.mem
	memFD := p.memFD
	p.mu.Unlock()
	if closed {
		return "", ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	if mem != nil {
		return mem.ptyRead(t, memFD, closeCh)
	}
	return readFileInterruptible(t, master, closeCh, "pty", true)
}

// Write writes data completely to p's master descriptor.
//
//ergo:host
//ergo:wait none
func (p *PTY) Write(data string) error {
	if p == nil {
		return ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	p.mu.Lock()
	closed := p.closed
	master := p.master
	mem := p.mem
	memFD := p.memFD
	p.mu.Unlock()
	if closed {
		return ExecFailed{Name: "pty", Reason: "PTY is closed"}
	}
	if mem != nil {
		return mem.ptyWrite(memFD, data)
	}
	return writeAllFile(master, "pty", data)
}

// Pipe is exec.Pipe: an owned stream file descriptor (a child's stdin,
// stdout, stderr, or a reattached pipe end).
type Pipe struct {
	mu       sync.Mutex
	readMu   sync.Mutex
	closed   bool
	file     *os.File
	wakeOnce sync.Once
	closeCh  chan struct{}
	mem      *MemSessions
	memFD    int
}

// runtimeOnly implements exec.Pipe's private operation (runtime/v1/sealed.go).
func (*Pipe) runtimeOnly() {}

// Close releases p. A second Close does nothing.
//
//ergo:wait none
func (p *Pipe) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	file := p.file
	mem := p.mem
	memFD := p.memFD
	p.file = nil
	p.mem = nil
	p.memFD = -1
	p.wakeOnce.Do(func() {
		if p.closeCh != nil {
			close(p.closeCh)
		}
	})
	p.mu.Unlock()

	if mem != nil {
		mem.closeFD(memFD)
		return
	}
	if file != nil {
		_ = file.Close()
	}
}

// Fd returns p's underlying descriptor number, or -1 if closed.
//
//ergo:host
//ergo:wait none
func (p *Pipe) Fd() int {
	if p == nil {
		return -1
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return -1
	}
	if p.mem != nil {
		return p.memFD
	}
	if p.file != nil {
		return osFileFd(p.file)
	}
	return -1
}

// DupFD duplicates p's descriptor with close-on-exec set and returns the
// raw descriptor number.
//
//ergo:host
//ergo:wait none
func (p *Pipe) DupFD() (int, error) {
	if p == nil {
		return -1, ExecFailed{Name: "pipe", Reason: "pipe is closed"}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return -1, ExecFailed{Name: "pipe", Reason: "pipe is closed"}
	}
	if p.mem != nil {
		return p.mem.dupPipeFD(p.memFD)
	}
	if p.file == nil {
		return -1, ExecFailed{Name: "pipe", Reason: "pipe is closed"}
	}
	return osDupFileRaw(p.file, "pipe")
}

// Read reads available bytes from p, returning "" on EOF. A stop of t
// interrupts the wait.
//
//ergo:host
//ergo:wait caller
func (p *Pipe) Read(t *rt.Task) (string, error) {
	t.Check()
	if p == nil {
		return "", ExecFailed{Name: "pipe", Reason: "pipe is closed"}
	}
	p.readMu.Lock()
	defer p.readMu.Unlock()

	p.mu.Lock()
	closed := p.closed
	file := p.file
	closeCh := p.closeCh
	mem := p.mem
	memFD := p.memFD
	p.mu.Unlock()
	if closed {
		return "", ExecFailed{Name: "pipe", Reason: "pipe is closed"}
	}
	if mem != nil {
		return mem.pipeRead(t, memFD, closeCh)
	}
	return readFileInterruptible(t, file, closeCh, "pipe", false)
}

// Write writes data completely to p.
//
//ergo:host
//ergo:wait none
func (p *Pipe) Write(data string) error {
	if p == nil {
		return ExecFailed{Name: "pipe", Reason: "pipe is closed"}
	}
	p.mu.Lock()
	closed := p.closed
	file := p.file
	mem := p.mem
	memFD := p.memFD
	p.mu.Unlock()
	if closed {
		return ExecFailed{Name: "pipe", Reason: "pipe is closed"}
	}
	if mem != nil {
		return mem.pipeWrite(memFD, data)
	}
	return writeAllFile(file, "pipe", data)
}

func newOSPipe(f *os.File) *Pipe {
	return &Pipe{file: f, closeCh: make(chan struct{})}
}

// DetachedRun is exec.DetachedRun: the durable detached identity and
// any extracted stdio pipe descriptors yielded by Running.Detach.
type DetachedRun struct {
	mu          sync.Mutex
	closed      bool
	info        ExecDetached
	bufferedOut string
	bufferedErr string
	stdin       *Pipe
	stdout      *Pipe
	stderr      *Pipe
}

// runtimeOnly implements exec.DetachedRun's private operation (runtime/v1/sealed.go).
func (*DetachedRun) runtimeOnly() {}

// Close releases any untaken pipe handles without affecting the detached
// process.
//
//ergo:wait none
func (d *DetachedRun) Close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	in := d.stdin
	out := d.stdout
	errP := d.stderr
	d.stdin = nil
	d.stdout = nil
	d.stderr = nil
	d.mu.Unlock()

	if in != nil {
		in.Close()
	}
	if out != nil {
		out.Close()
	}
	if errP != nil {
		errP.Close()
	}
}

// Info returns the durable Detached handle for the detached process.
//
//ergo:wait none
func (d *DetachedRun) Info() ExecDetached {
	if d == nil {
		return ExecDetached{}
	}
	return d.info
}

// BufferedStdout returns stdout bytes buffered by Running prior to Detach.
//
//ergo:wait none
func (d *DetachedRun) BufferedStdout() string {
	if d == nil {
		return ""
	}
	return d.bufferedOut
}

// BufferedStderr returns stderr bytes buffered by Running prior to Detach.
//
//ergo:wait none
func (d *DetachedRun) BufferedStderr() string {
	if d == nil {
		return ""
	}
	return d.bufferedErr
}

// TakeStdin extracts the interactive stdin Pipe if present and untaken.
//
//ergo:wait none
func (d *DetachedRun) TakeStdin() (*Pipe, bool) {
	if d == nil {
		return nil, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.stdin == nil {
		return nil, false
	}
	p := d.stdin
	d.stdin = nil
	return p, true
}

// TakeStdout extracts the ToCaller stdout Pipe if present and untaken.
//
//ergo:wait none
func (d *DetachedRun) TakeStdout() (*Pipe, bool) {
	if d == nil {
		return nil, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.stdout == nil {
		return nil, false
	}
	p := d.stdout
	d.stdout = nil
	return p, true
}

// TakeStderr extracts the ToCaller stderr Pipe if present and untaken.
//
//ergo:wait none
func (d *DetachedRun) TakeStderr() (*Pipe, bool) {
	if d == nil {
		return nil, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.stderr == nil {
		return nil, false
	}
	p := d.stderr
	d.stderr = nil
	return p, true
}

// IntoDetached closes any untaken pipes and returns the plain Detached.
//
//ergo:wait none
func (d *DetachedRun) IntoDetached() ExecDetached {
	if d == nil {
		return ExecDetached{}
	}
	info := d.info
	d.Close()
	return info
}

// Detach transitions a live supervised Running into a DetachedRun,
// preserving live stdio pipe descriptors and buffered bytes without
// signaling or terminating the process.
//
//ergo:host
//ergo:wait none
func (r *Running) Detach() (*DetachedRun, error) {
	if r == nil {
		return nil, ExecFailed{Reason: "cannot detach nil Running"}
	}
	if r.mem != nil {
		return r.mem.detachRunning(r)
	}
	r.detachMu.Lock()
	if r.confined {
		r.detachMu.Unlock()
		return nil, ExecFailed{Name: r.name, Reason: "a test's host detaches no program"}
	}
	if r.detached.Load() || r.finished {
		r.detachMu.Unlock()
		return nil, ExecFailed{Name: r.name, Reason: "process has already finished or detached"}
	}
	hp, ok := r.proc.(*hostProc)
	if !ok {
		r.detachMu.Unlock()
		return nil, ExecFailed{Name: r.name, Reason: "cannot detach an ended process"}
	}
	select {
	case <-r.proc.exited():
		r.detachMu.Unlock()
		return nil, ExecFailed{Name: r.name, Reason: "process has already exited"}
	default:
	}
	child, ok := hp.detach()
	if !ok {
		r.detachMu.Unlock()
		return nil, ExecFailed{Name: r.name, Reason: "process has already finished or detached"}
	}
	r.detached.Store(true)
	r.finished = true
	r.stdinMu.Lock()
	stdinF := r.stdinPipe
	r.stdinPipe = nil
	r.stdinMu.Unlock()
	outF, errF := r.readFiles[0], r.readFiles[1]
	r.readFiles = [2]*os.File{}
	sinkFiles := r.files
	r.files = nil
	r.pipes = nil
	r.detachMu.Unlock()

	for _, f := range []*os.File{outF, errF} {
		if f != nil {
			_ = f.SetReadDeadline(time.Now().Add(-time.Second))
		}
	}
	close(r.drop)
	<-r.ended
	for _, f := range []*os.File{outF, errF} {
		if f != nil {
			_ = f.SetReadDeadline(time.Time{})
		}
	}
	for _, f := range sinkFiles {
		if f != nil {
			_ = f.Close()
		}
	}

	var bufOut, bufErr strings.Builder
	appendChunk := func(c ExecChunk) {
		if c.Text == "" {
			return
		}
		if c.Stderr {
			bufErr.WriteString(c.Text)
		} else {
			bufOut.WriteString(c.Text)
		}
	}
	r.mu.Lock()
	for _, c := range r.back {
		appendChunk(c)
	}
	r.back = nil
	r.mu.Unlock()
	if r.chunks != nil {
		for c := range r.chunks {
			appendChunk(c)
		}
	}
	r.mu.Lock()
	for _, c := range r.detachTail {
		appendChunk(c)
	}
	r.detachTail = nil
	r.mu.Unlock()

	var stdinP, stdoutP, stderrP *Pipe
	if stdinF != nil {
		stdinP = newOSPipe(stdinF)
	}
	if outF != nil {
		stdoutP = newOSPipe(outF)
	}
	if errF != nil {
		stderrP = newOSPipe(errF)
	}

	reg := registerDetachedChild(r.pid, r.start)
	go func() {
		status, sig := child.reapState()
		reg.complete(status, sig)
	}()

	return &DetachedRun{
		info:        ExecDetached{Pid: r.pid, Start: r.start, Name: r.name},
		bufferedOut: bufOut.String(),
		bufferedErr: bufErr.String(),
		stdin:       stdinP,
		stdout:      stdoutP,
		stderr:      stderrP,
	}, nil
}

// detachedRegistry caches exit statuses of direct child processes
// started by Spawn, SpawnWithPTY, or Detach in this process, so
// PollDetached and WaitDetached return exact exit code and signal while
// still reaping promptly so no zombie leaks.
const maxCompletedDetached = 4096

type detachedKey struct {
	pid   int
	start int64
}

type detachedEntry struct {
	key    detachedKey
	done   chan struct{}
	mu     sync.Mutex
	exited bool
	status int
	signal int
}

var detachedRegistry = struct {
	mu      sync.Mutex
	entries map[detachedKey]*detachedEntry
	doneSeq []detachedKey
}{
	entries: map[detachedKey]*detachedEntry{},
}

func registerDetachedChild(pid int, start int64) *detachedEntry {
	key := detachedKey{pid: pid, start: start}
	e := &detachedEntry{key: key, done: make(chan struct{})}
	detachedRegistry.mu.Lock()
	detachedRegistry.entries[key] = e
	detachedRegistry.mu.Unlock()
	return e
}

func recordCompletedChild(pid int, start int64, status, signal int) {
	key := detachedKey{pid: pid, start: start}
	e := &detachedEntry{key: key, done: make(chan struct{}), exited: true, status: status, signal: signal}
	close(e.done)
	detachedRegistry.mu.Lock()
	detachedRegistry.entries[key] = e
	detachedRegistry.doneSeq = append(detachedRegistry.doneSeq, key)
	pruneDetachedLocked()
	detachedRegistry.mu.Unlock()
}

func (e *detachedEntry) complete(status, signal int) {
	e.mu.Lock()
	if e.exited {
		e.mu.Unlock()
		return
	}
	e.exited = true
	e.status = status
	e.signal = signal
	close(e.done)
	e.mu.Unlock()

	detachedRegistry.mu.Lock()
	detachedRegistry.doneSeq = append(detachedRegistry.doneSeq, e.key)
	pruneDetachedLocked()
	detachedRegistry.mu.Unlock()
}

func pruneDetachedLocked() {
	for len(detachedRegistry.doneSeq) > maxCompletedDetached {
		old := detachedRegistry.doneSeq[0]
		detachedRegistry.doneSeq = detachedRegistry.doneSeq[1:]
		if cur, ok := detachedRegistry.entries[old]; ok {
			cur.mu.Lock()
			done := cur.exited
			cur.mu.Unlock()
			if done && cur.key == old {
				delete(detachedRegistry.entries, old)
			}
		}
	}
}

func lookupDetachedEntry(pid int, start int64) *detachedEntry {
	detachedRegistry.mu.Lock()
	defer detachedRegistry.mu.Unlock()
	return detachedRegistry.entries[detachedKey{pid: pid, start: start}]
}

func writeAllFile(f *os.File, name string, data string) error {
	b := []byte(data)
	for len(b) > 0 {
		n, err := f.Write(b)
		b = b[n:]
		if err != nil {
			if errors.Is(err, io.ErrShortWrite) && n > 0 {
				continue
			}
			return ExecFailed{Name: name, Reason: fsReason(err)}
		}
		if n == 0 {
			return ExecFailed{Name: name, Reason: "short write"}
		}
	}
	return nil
}

// Detached exit observation outcome kinds (mapped to ExitOutcome in std/exec).
const (
	execOutcomeRunning     = 0
	execOutcomeExited      = 1
	execOutcomeUnavailable = 2
)

// ExecOpenPTY allocates a host pseudo-terminal pair.
//
//ergo:host
//ergo:wait none
func ExecOpenPTY() (*PTY, error) {
	return execOpenPTYOS()
}

// ExecStartWithPTY starts name attached to pty's slave terminal as its
// controlling terminal in a new session, closing parent's slave handle.
//
//ergo:host
//ergo:wait caller
func ExecStartWithPTY(t *rt.Task, name string, args []string, env map[string]string, dir string, stdin string, grace time.Duration, p *PTY) (*Running, error) {
	return execStartWithPTYOS(t, name, args, env, dir, stdin, grace, p)
}

// ExecSpawnWithPTY starts name detached on pty's slave terminal in a new
// session and returns its Detached handle.
//
//ergo:host
//ergo:wait caller
func ExecSpawnWithPTY(t *rt.Task, name string, args []string, env map[string]string, dir string, stdin string, p *PTY) (ExecDetached, error) {
	return execSpawnWithPTYOS(t, name, args, env, dir, stdin, p)
}

// ExecOpenPipe allocates a host OS pipe pair (read end, write end).
//
//ergo:host
//ergo:wait none
func ExecOpenPipe() (*Pipe, *Pipe, error) {
	return execOpenPipeOS()
}

// ExecReattachPTY duplicates raw fd with close-on-exec, validates it is
// an open terminal, and wraps it in a PTY.
//
//ergo:host
//ergo:wait none
func ExecReattachPTY(fd int) (*PTY, error) {
	return execReattachPTYOS(fd)
}

// ExecReattachPipe duplicates raw fd with close-on-exec, validates it is
// an open descriptor, and wraps it in a Pipe.
//
//ergo:host
//ergo:wait none
func ExecReattachPipe(fd int) (*Pipe, error) {
	return execReattachPipeOS(fd)
}

// ExecPollDetached inspects the status of detached pid with start time
// start without blocking.
//
//ergo:host
//ergo:wait none
func ExecPollDetached(pid int, start int64) (int, int, int, bool, string, error) {
	return execPollDetachedOS(pid, start)
}

// ExecWaitDetached waits on t until the detached process exits or becomes
// unavailable, returning its ExitOutcome components.
//
//ergo:host
//ergo:wait caller
func ExecWaitDetached(t *rt.Task, pid int, start int64) (int, int, int, bool, string, error) {
	return execWaitDetachedOS(t, pid, start)
}

// ExecHostPollDetached is ExecPollDetached, which fails Unsupported on no
// system this file builds for.
//
//ergo:host
//ergo:wait none
func ExecHostPollDetached(pid int, start int64) (int, int, int, bool, string) {
	return hostOutcome(execPollDetachedOS(pid, start))
}

// ExecHostWaitDetached is ExecWaitDetached on t, as ExecHostPollDetached.
//
//ergo:host
//ergo:wait caller
func ExecHostWaitDetached(t *rt.Task, pid int, start int64) (int, int, int, bool, string) {
	return hostOutcome(execWaitDetachedOS(t, pid, start))
}

func hostOutcome(kind, status, sig int, notChild bool, reason string, err error) (int, int, int, bool, string) {
	if err != nil {
		panic("exec: a detached outcome failed: " + err.Error())
	}
	return kind, status, sig, notChild, reason
}

// hostErrno maps a host failure to the errno its raw Ergo primitive
// carries: an underlying syscall's errno, ENOSYS for unsupported, and
// EBADF for a failure the Go twin names only by text.
func hostErrno(err error) int {
	if err == nil {
		return 0
	}
	var unsupported ExecUnsupported
	if errors.As(err, &unsupported) {
		return int(syscall.ENOSYS)
	}
	var nr syscall.Errno
	if errors.As(err, &nr) {
		return int(nr)
	}
	var failed ExecFailed
	if errors.As(err, &failed) {
		return int(syscall.EBADF)
	}
	return int(syscall.EIO)
}

func closeRawFD(fd int) {
	if fd >= 0 {
		_ = os.NewFile(uintptr(fd), "exec-raw-fd").Close()
	}
}

// ExecHostPTYOpen allocates a host PTY and gives its master descriptor,
// optional parent-held slave descriptor (-1 if none), slave device path
// and errno.
//
//ergo:host
//ergo:wait none
func ExecHostPTYOpen() (int, int, string, int) {
	p, err := execOpenPTYOS()
	if err != nil {
		return -1, -1, "", hostErrno(err)
	}
	mfd, err := osDupFileRaw(p.master, "pty")
	if err != nil {
		p.Close()
		return -1, -1, "", hostErrno(err)
	}
	sfd := -1
	if p.slave != nil {
		sfd, err = osDupFileRaw(p.slave, "pty-slave")
		if err != nil {
			closeRawFD(mfd)
			p.Close()
			return -1, -1, "", hostErrno(err)
		}
	}
	path := p.slavePath
	p.Close()
	return mfd, sfd, path, 0
}

// ExecHostPTYReattach duplicates raw terminal descriptor fd with
// close-on-exec set, validating that it is a terminal: the duplicate
// and errno.
//
//ergo:host
//ergo:wait none
func ExecHostPTYReattach(fd int) (int, int) {
	p, err := execReattachPTYOS(fd)
	if err != nil {
		return -1, hostErrno(err)
	}
	nfd, err := osDupFileRaw(p.master, "pty")
	p.Close()
	if err != nil {
		return -1, hostErrno(err)
	}
	return nfd, 0
}

// ExecHostPTYSize reads terminal descriptor fd's window size.
//
//ergo:host
//ergo:wait none
func ExecHostPTYSize(fd int) (int, int, int, int, int) {
	p, err := execReattachPTYOS(fd)
	if err != nil {
		return 0, 0, 0, 0, hostErrno(err)
	}
	defer p.Close()
	ws, err := ptyGetSizeOS(p.master)
	if err != nil {
		return 0, 0, 0, 0, hostErrno(err)
	}
	return ws.Rows, ws.Cols, ws.XPixels, ws.YPixels, 0
}

// ExecHostPTYResize sets terminal descriptor fd's window size.
//
//ergo:host
//ergo:wait none
func ExecHostPTYResize(fd, rows, cols, xpixels, ypixels int) int {
	p, err := execReattachPTYOS(fd)
	if err != nil {
		return hostErrno(err)
	}
	defer p.Close()
	if err := ptySetSizeOS(p.master, ExecWinsize{Rows: rows, Cols: cols, XPixels: xpixels, YPixels: ypixels}); err != nil {
		return hostErrno(err)
	}
	return 0
}

// ExecHostPTYRead reads available bytes from terminal descriptor fd,
// returning "" at EOF; a stop of t interrupts the wait.
//
//ergo:host
//ergo:wait caller
func ExecHostPTYRead(t *rt.Task, fd, max int) (string, int) {
	t.Check()
	p, err := execReattachPTYOS(fd)
	if err != nil {
		return "", hostErrno(err)
	}
	defer p.Close()
	text, err := readFileInterruptible(t, p.master, nil, "pty", true)
	if err != nil {
		return "", hostErrno(err)
	}
	return text, 0
}

// ExecHostPTYWrite writes data to terminal descriptor fd.
//
//ergo:host
//ergo:wait caller
func ExecHostPTYWrite(t *rt.Task, fd int, data string) int {
	t.Check()
	p, err := execReattachPTYOS(fd)
	if err != nil {
		return hostErrno(err)
	}
	defer p.Close()
	if err := writeAllFile(p.master, "pty", data); err != nil {
		return hostErrno(err)
	}
	return 0
}

// ExecHostPipeOpen allocates a host pipe pair: the read and write
// descriptors and errno.
//
//ergo:host
//ergo:wait none
func ExecHostPipeOpen() (int, int, int) {
	r, w, err := execOpenPipeOS()
	if err != nil {
		return -1, -1, hostErrno(err)
	}
	rfd, err := osDupFileRaw(r.file, "pipe")
	if err != nil {
		r.Close()
		w.Close()
		return -1, -1, hostErrno(err)
	}
	wfd, err := osDupFileRaw(w.file, "pipe")
	if err != nil {
		closeRawFD(rfd)
		r.Close()
		w.Close()
		return -1, -1, hostErrno(err)
	}
	r.Close()
	w.Close()
	return rfd, wfd, 0
}

// ExecHostPipeReattach duplicates raw stream descriptor fd with
// close-on-exec set, validating that it is open: the duplicate and
// errno.
//
//ergo:host
//ergo:wait none
func ExecHostPipeReattach(fd int) (int, int) {
	p, err := execReattachPipeOS(fd)
	if err != nil {
		return -1, hostErrno(err)
	}
	nfd, err := osDupFileRaw(p.file, "pipe")
	p.Close()
	if err != nil {
		return -1, hostErrno(err)
	}
	return nfd, 0
}

// ExecHostPipeRead reads available bytes from stream descriptor fd,
// returning "" at EOF; a stop of t interrupts the wait.
//
//ergo:host
//ergo:wait caller
func ExecHostPipeRead(t *rt.Task, fd, max int) (string, int) {
	t.Check()
	p, err := execReattachPipeOS(fd)
	if err != nil {
		return "", hostErrno(err)
	}
	defer p.Close()
	text, err := readFileInterruptible(t, p.file, nil, "pipe", false)
	if err != nil {
		return "", hostErrno(err)
	}
	return text, 0
}

// ExecHostPipeWrite writes data to stream descriptor fd.
//
//ergo:host
//ergo:wait caller
func ExecHostPipeWrite(t *rt.Task, fd int, data string) (int, int) {
	t.Check()
	p, err := execReattachPipeOS(fd)
	if err != nil {
		return 0, hostErrno(err)
	}
	defer p.Close()
	if err := writeAllFile(p.file, "pipe", data); err != nil {
		return 0, hostErrno(err)
	}
	return len(data), 0
}

// ExecHostCloseFD closes raw descriptor fd.
//
//ergo:host
//ergo:wait none
func ExecHostCloseFD(fd int) int {
	if fd < 0 {
		return int(syscall.EBADF)
	}
	f := os.NewFile(uintptr(fd), "exec-raw-fd")
	if f == nil {
		return int(syscall.EBADF)
	}
	if err := f.Close(); err != nil {
		return hostErrno(err)
	}
	return 0
}

// hostPTYRequest decodes a host request into the command exec's PTY
// start and spawn take, validating the command through hostCommand.
func hostPTYRequest(req string) (name string, args []string, env map[string]string, dir, stdin string, kind, e int) {
	fs := hostFields(req)
	name, dir, stdin = fs[0], fs[1], fs[2]
	argc, _ := strconv.Atoi(fs[4])
	args = append([]string{}, fs[5:5+argc]...)
	env = map[string]string{}
	for _, kv := range fs[5+argc:] {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	if _, k, er := hostCommand(fs); k != 0 {
		return name, args, env, dir, stdin, k, er
	}
	return name, args, env, dir, stdin, 0, 0
}

// ExecHostPTYStart starts the request's command attached to the PTY
// whose slave path is path, as ExecStartWithPTY does: the Running and a
// failure kind and errno.
//
//ergo:host
//ergo:wait caller
func ExecHostPTYStart(t *rt.Task, ptyFD int, path string, grace time.Duration, req string) (*Running, int, int) {
	t.Check()
	name, args, env, dir, stdin, kind, e := hostPTYRequest(req)
	if kind != 0 {
		return ExecReplay(nil, 0, false), kind, e
	}
	if ptyFD < 0 {
		return ExecReplay(nil, 0, false), 4, int(syscall.EBADF)
	}
	p := &PTY{slavePath: path, closeCh: make(chan struct{}), memFD: -1}
	r, err := execStartWithPTYOS(t, name, args, env, dir, stdin, grace, p)
	if err != nil {
		switch err.(type) {
		case ExecNotFound:
			return ExecReplay(nil, 0, false), 1, 0
		case ExecDenied:
			return ExecReplay(nil, 0, false), 2, 0
		default:
			return ExecReplay(nil, 0, false), 4, hostErrno(err)
		}
	}
	return r, 0, 0
}

// ExecHostPTYSpawn starts the request's detached command attached to the
// PTY whose slave path is path, as ExecSpawnWithPTY does: the Detached
// outcome and a failure kind and errno.
//
//ergo:host
//ergo:wait caller
func ExecHostPTYSpawn(t *rt.Task, ptyFD int, path string, req string) (ExecDetached, int, int) {
	t.Check()
	name, args, env, dir, stdin, kind, e := hostPTYRequest(req)
	if kind != 0 {
		return ExecDetached{}, kind, e
	}
	if ptyFD < 0 {
		return ExecDetached{}, 4, int(syscall.EBADF)
	}
	p := &PTY{slavePath: path, closeCh: make(chan struct{}), memFD: -1}
	d, err := execSpawnWithPTYOS(t, name, args, env, dir, stdin, p)
	if err != nil {
		switch err.(type) {
		case ExecNotFound:
			return ExecDetached{}, 1, 0
		case ExecDenied:
			return ExecDetached{}, 2, 0
		default:
			return ExecDetached{}, 4, hostErrno(err)
		}
	}
	return d, 0, 0
}

// ExecHostRunningDetach is Running.Detach for a host Running: the
// durable identity, buffered bytes and raw duplicated pipe descriptors
// (-1 when absent).
//
//ergo:host
//ergo:wait none
func ExecHostRunningDetach(r *Running) (int, int64, string, string, string, int, int, int, error) {
	if r == nil {
		return 0, 0, "", "", "", -1, -1, -1, ExecFailed{Reason: "cannot detach nil Running"}
	}
	d, err := r.Detach()
	if err != nil {
		return 0, 0, "", "", "", -1, -1, -1, err
	}
	info := d.Info()
	out := d.BufferedStdout()
	errText := d.BufferedStderr()
	inFD, outFD, errFD := -1, -1, -1
	if p, ok := d.TakeStdin(); ok && p != nil {
		fd, e := osDupFileRaw(p.file, "pipe")
		if e != nil {
			return 0, 0, "", "", "", -1, -1, -1, e
		}
		inFD = fd
		p.Close()
	}
	if p, ok := d.TakeStdout(); ok && p != nil {
		fd, e := osDupFileRaw(p.file, "pipe")
		if e != nil {
			closeRawFD(inFD)
			return 0, 0, "", "", "", -1, -1, -1, e
		}
		outFD = fd
		p.Close()
	}
	if p, ok := d.TakeStderr(); ok && p != nil {
		fd, e := osDupFileRaw(p.file, "pipe")
		if e != nil {
			closeRawFD(inFD)
			closeRawFD(outFD)
			return 0, 0, "", "", "", -1, -1, -1, e
		}
		errFD = fd
		p.Close()
	}
	return info.Pid, info.Start, info.Name, out, errText, inFD, outFD, errFD, nil
}

type execCarrierKey struct {
	mem   int
	pid   int
	start int64
}

// execCarrierProc is the process of a pure memory-session Running: it
// stays live until the Ergo memory table completes it or Running.Stop
// signals it, and carries the status Wait and Stop return.
type execCarrierProc struct {
	mu      sync.Mutex
	done    chan struct{}
	status  int
	sig     int
	exitedF bool
	stream  *execCarrierStream
}

// execCarrierStream is the output stream of a memory interactive run
// whose stdout or stderr goes to the caller: what its stdin is written
// reaches r.chunks (Go's memRunning.forwardInput), and the run's end
// ends it as memRunning.finishStreams does.
type execCarrierStream struct {
	mu    sync.Mutex
	r     *Running
	out   bool
	err   bool
	ended bool
}

// execCarrierMarks is the room emit keeps in the stream's buffer for
// finish's two end markers, so finish never waits to put them.
const execCarrierMarks = 2

// emit sends text to the stream unless it ended, the run detached or
// the buffer is full (less the room for the end markers), and says
// whether it did; it never waits.
func (s *execCarrierStream) emit(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended || s.r.detached.Load() || len(s.r.chunks) >= cap(s.r.chunks)-execCarrierMarks {
		return false
	}
	select {
	case <-s.r.drop:
		return false
	default:
	}
	select {
	case s.r.chunks <- ExecChunk{Text: text, Stderr: false}:
		return true
	default:
		return false
	}
}

// finish ends the stream once, without waiting: a detached run's at once,
// else after an end marker for each stream that goes to the caller (the
// room emit kept holds them), as Go's finishStreams does.
func (s *execCarrierStream) finish() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.ended = true
	r := s.r
	if !r.detached.Load() {
		if s.out {
			s.mark(false)
		}
		if s.err {
			s.mark(true)
		}
	}
	close(r.chunks)
	close(r.ended)
}

// mark puts an end marker on the stream, in the room emit kept for it.
func (s *execCarrierStream) mark(stderr bool) {
	select {
	case s.r.chunks <- ExecChunk{Stderr: stderr}:
	default:
	}
}

func (p *execCarrierProc) finishStream() {
	if p.stream != nil {
		p.stream.finish()
	}
}

func (p *execCarrierProc) exited() <-chan struct{} { return p.done }

func (p *execCarrierProc) complete(status, sig int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.exitedF {
		return
	}
	p.exitedF = true
	p.status = status
	p.sig = sig
	close(p.done)
	p.finishStream()
}

func (p *execCarrierProc) signal(sig syscall.Signal) {
	s := int(sig)
	if s <= 0 {
		s = 9
	}
	p.complete(128+s, s)
}

func (p *execCarrierProc) reap() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.exitedF {
		p.exitedF = true
		p.status = 137
		p.sig = 9
		close(p.done)
		p.finishStream()
	}
	return p.status
}

func (p *execCarrierProc) state() (bool, int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exitedF, p.status, p.sig
}

var (
	execCarrierMu     sync.Mutex
	execCarrierTokens = map[*Running]int{}
	execCarriers      = map[execCarrierKey]*execCarrierProc{}
	execCarrierNext   int
)

// ExecHostMemCarrier makes an opaque Running carrier for a pure memory
// session run, giving it the pid, start and name and a token that ties
// it to the Ergo session state. A run whose stdout (out) or stderr (err)
// goes to the caller gets an output stream, which ExecHostMemCarrierEmit
// feeds and the run's end ends, as Go's MemSessions gave its Running.
//
//ergo:wait none
func ExecHostMemCarrier(memID int, pid int, start int64, name string, out bool, err bool) (*Running, int) {
	cp := &execCarrierProc{done: make(chan struct{})}
	r := &Running{proc: cp, name: name, pid: pid, start: start, drop: make(chan struct{}), ended: make(chan struct{})}
	if out || err {
		r.chunks = make(chan ExecChunk, execChunkBuffer)
		cp.stream = &execCarrierStream{r: r, out: out, err: err}
	} else {
		close(r.ended)
	}
	execCarrierMu.Lock()
	execCarrierNext++
	token := execCarrierNext
	execCarrierTokens[r] = token
	execCarriers[execCarrierKey{mem: memID, pid: pid, start: start}] = cp
	execCarrierMu.Unlock()
	return r, token
}

// ExecHostMemCarrierEmit puts text on the output stream of the memory
// carrier at (memID, pid, start), as Go's forwardInput does with a stdin
// write, and says whether it did: not for a run with no stream, an ended
// or detached one, or a full buffer.
//
//ergo:host
//ergo:wait none
func ExecHostMemCarrierEmit(memID int, pid int, start int64, text string) bool {
	execCarrierMu.Lock()
	cp := execCarriers[execCarrierKey{mem: memID, pid: pid, start: start}]
	execCarrierMu.Unlock()
	if cp == nil || cp.stream == nil {
		return false
	}
	return cp.stream.emit(text)
}

// ExecHostMemCarrierComplete ends the memory carrier at (memID, pid,
// start) with status and signal, as m.Complete does for Go's Running.
//
//ergo:wait none
func ExecHostMemCarrierComplete(memID int, pid int, start int64, status int, sig int) {
	execCarrierMu.Lock()
	cp := execCarriers[execCarrierKey{mem: memID, pid: pid, start: start}]
	execCarrierMu.Unlock()
	if cp != nil {
		cp.complete(status, sig)
	}
}

// ExecHostMemCarrierState reports whether the memory carrier at (memID,
// pid, start) has ended and with what status and signal.
//
//ergo:wait none
func ExecHostMemCarrierState(memID int, pid int, start int64) (bool, int, int) {
	execCarrierMu.Lock()
	cp := execCarriers[execCarrierKey{mem: memID, pid: pid, start: start}]
	execCarrierMu.Unlock()
	if cp == nil {
		return false, 0, 0
	}
	return cp.state()
}

// ExecHostMemCarrierToken gives the token ExecHostMemCarrier tied to r,
// or 0 for a host Running.
//
//ergo:host
//ergo:wait none
func ExecHostMemCarrierToken(r *Running) int {
	if r == nil {
		return 0
	}
	execCarrierMu.Lock()
	defer execCarrierMu.Unlock()
	return execCarrierTokens[r]
}

// ExecHostMemCarrierDetach marks r detached as a memory Detach does
// and gives the stdout r held unread: for a run with an output stream,
// as Go's detachRunning does, it ends the stream and gives what Lines put
// back, then what is still queued, which the detached run's buffered
// stdout starts with; for one without, "".
//
//ergo:host
//ergo:wait none
func ExecHostMemCarrierDetach(r *Running) string {
	if r == nil {
		return ""
	}
	r.detachMu.Lock()
	defer r.detachMu.Unlock()
	r.detached.Store(true)
	cp, _ := r.proc.(*execCarrierProc)
	if cp == nil || cp.stream == nil {
		return ""
	}
	r.finished = true
	select {
	case <-r.drop:
	default:
		close(r.drop)
	}
	cp.stream.finish()
	var pre string
	r.mu.Lock()
	for _, c := range r.back {
		if !c.Stderr {
			pre += c.Text
		}
	}
	r.back = nil
	r.mu.Unlock()
	for c := range r.chunks {
		if !c.Stderr {
			pre += c.Text
		}
	}
	return pre
}

// ExecHostMemCarrierIsDetached reports whether r is marked detached.
//
//ergo:host
//ergo:wait none
func ExecHostMemCarrierIsDetached(r *Running) bool {
	return r != nil && r.detached.Load()
}
