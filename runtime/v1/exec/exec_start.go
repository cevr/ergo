package exec

import (
	"errors"
	"io"
	"io/fs"
	"iter"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/cevr/ergo/runtime/rt"
	v1 "github.com/cevr/ergo/runtime/v1"
)

// The body of std exec's Start (docs/spec/stdlib.md, exec 9 to 12): a
// program that runs while the caller reads its output. Start gives a
// Running, a resource: its release (Close) ends the program and reaps it.
//
// The lifecycle, which TestRunningMatchesModel holds against a model over
// a fake process (execProc):
//
//   - Running: the program runs. Chunks gives the bytes of the streams
//     whose sink is ToCaller as they are read, each stream in its order,
//     and an empty chunk at each stream's end (exec.ergo's Lines splits
//     them into lines); Wait waits for the program's end.
//   - Ending (the release, before the program ended): SIGTERM to the group
//     when the command's Grace is above 0, then, when the program has not
//     ended within Grace, SIGKILL to the group; then the wait for the end.
//     Grace 0 sends SIGKILL at once, as Run's stop does.
//   - Exited: the program ended (not reaped yet). finish reads the output
//     to its end for at most execWaitDelay, kills what is left of the group
//     (SIGKILL), closes the output a process outside the group still holds,
//     reaps the program and waits until the group is empty (as Run does).
//   - Done: the status is known; Wait gives it, and a later Close does
//     nothing more.
//
// Each signal goes to the group while the program, its leader, is not yet
// reaped, so the group's id is still the body's (worker protocol Signals).

// ExecLine is exec.Line: one line of a stream whose sink is ToCaller,
// without its line feed, and whether it came from standard error.
// exec.ergo's Lines makes them from the chunks.
type ExecLine struct {
	Text   string
	Stderr bool
}

// ExecChunk is exec.Chunk: the bytes of one read of a stream whose sink is
// ToCaller, as read, and whether it came from standard error. A chunk
// with no bytes is the end of its stream.
type ExecChunk struct {
	Text   string
	Stderr bool
}

// The sink kinds, in exec.ergo's order (sinkKind).
const (
	execInherit  = 0
	execDiscard  = 1
	execToFile   = 2
	execToCaller = 3
	execToStdout = 4 // standard error's only: where standard output goes (2>&1)
)

// execToItself is the failure of a standard output whose sink is ToStdout.
func execToItself(name string) error {
	return ExecFailed{Name: name, Reason: "stdout: ToStdout is a sink of standard error, and standard output cannot go to itself"}
}

// execChunkBuffer is how many chunks of the ToCaller streams wait for the
// caller. A full buffer stops the readers, the pipe fills, and the program
// waits in its write: the caller's reading paces the program.
const execChunkBuffer = 64

// execChunkSize is the most bytes one read takes, so one chunk holds.
const execChunkSize = 32 << 10

// execProc is a started program as Running drives it: the host's process
// group (hostProc) or a test's fake.
type execProc interface {
	// exited is closed when the program has ended; it is not reaped yet.
	exited() <-chan struct{}
	// signal sends sig to the program's group. It is called only before
	// reap.
	signal(sig syscall.Signal)
	// reap reaps the program after it exited, waits until no process of
	// its group is left, and gives its status.
	reap() int
}

// Running is exec.Running: a started program and the bytes it writes to
// the caller.
type Running struct {
	proc  execProc
	grace time.Duration
	// after is time.After; a model test replaces it, so that no check
	// depends on the clock.
	after func(time.Duration) <-chan time.Time

	name     string
	pid      int
	start    int64
	confined bool

	detachMu  sync.Mutex
	detached  atomic.Bool
	finished  bool
	stdinMu   sync.Mutex
	stdinPipe *os.File
	readFiles [2]*os.File
	readersWG sync.WaitGroup
	mem       *memRunning

	chunks     chan ExecChunk // nil when no stream's sink is ToCaller
	drop       chan struct{}  // closed by finish or Detach
	ended      chan struct{}  // closed when every reader has read its stream to the end
	pipes      []io.Closer    // the read ends of the ToCaller pipes
	files      []*os.File     // the sinks' files, closed after the reap
	detachTail []ExecChunk

	mu   sync.Mutex
	back []ExecChunk // put back by Lines (unread); next gives them first

	once   sync.Once
	status int
}

// runtimeOnly implements exec.Running's private operation (runtime/v1/sealed.go).
func (*Running) runtimeOnly() {}

// newRunning starts the readers of the ToCaller streams out and errs
// (either may be nil) for p.
func newRunning(p execProc, grace time.Duration, out, errs io.ReadCloser, files []*os.File) *Running {
	r := &Running{proc: p, grace: grace, after: time.After, drop: make(chan struct{}), ended: make(chan struct{}), files: files}
	return r.initReaders(out, errs)
}

func newRunningHost(p execProc, name string, pid int, start int64, confined bool, grace time.Duration, out, errs, stdin *os.File, files []*os.File) *Running {
	r := &Running{
		proc:      p,
		grace:     grace,
		after:     time.After,
		name:      name,
		pid:       pid,
		start:     start,
		confined:  confined,
		stdinPipe: stdin,
		readFiles: [2]*os.File{out, errs},
		drop:      make(chan struct{}),
		ended:     make(chan struct{}),
		files:     files,
	}
	var outRC, errsRC io.ReadCloser
	if out != nil {
		outRC = out
	}
	if errs != nil {
		errsRC = errs
	}
	return r.initReaders(outRC, errsRC)
}

func (r *Running) initReaders(out, errs io.ReadCloser) *Running {
	for _, s := range []struct {
		rc     io.ReadCloser
		stderr bool
	}{{out, false}, {errs, true}} {
		if s.rc == nil {
			continue
		}
		if r.chunks == nil {
			r.chunks = make(chan ExecChunk, execChunkBuffer)
		}
		r.pipes = append(r.pipes, s.rc)
		r.readersWG.Add(1)
		go func() {
			defer r.readersWG.Done()
			r.read(s.rc, s.stderr)
		}()
	}
	go func() {
		r.readersWG.Wait()
		if r.chunks != nil {
			close(r.chunks)
		}
		close(r.ended)
	}()
	return r
}

// read gives the bytes of each read of rc to the caller as one chunk, as
// soon as it is read, and then an empty chunk for the stream's end; once
// finish has begun it drops them. It keeps no byte back: a last fragment
// with no line feed is sent as it was read.
func (r *Running) read(rc io.ReadCloser, stderr bool) {
	buf := make([]byte, execChunkSize)
	for {
		n, err := rc.Read(buf)
		if n > 0 && !r.send(ExecChunk{Text: string(buf[:n]), Stderr: stderr}) {
			return
		}
		if err != nil {
			if !r.detached.Load() {
				r.send(ExecChunk{Stderr: stderr})
			}
			return
		}
	}
}

// send gives c to the caller, or reports false once finish has begun.
func (r *Running) send(c ExecChunk) bool {
	select {
	case r.chunks <- c:
		return true
	case <-r.drop:
		if r.detached.Load() && c.Text != "" {
			r.mu.Lock()
			r.detachTail = append(r.detachTail, c)
			r.mu.Unlock()
		}
		return false
	}
}

// Chunks is r.Chunks(): the chunks of the ToCaller streams as they are
// read, each stream's in its order, until both have ended. It waits on the
// caller's task t: a stop ends the wait with an interruption, and the
// program goes on until r's release. After Wait or Close it gives none. A
// break leaves the rest for the next Chunks, after what Unread put back.
//
//ergo:wait caller
func (r *Running) Chunks(t *rt.Task) iter.Seq[ExecChunk] {
	return func(yield func(ExecChunk) bool) {
		if r.chunks == nil {
			return
		}
		for {
			c, ok := r.next(t)
			if !ok || !yield(c) {
				return
			}
		}
	}
}

// Lines is r.Lines(): the lines of the ToCaller streams, each without its
// line feed, in the order their line feeds are read, until both streams
// have ended; a last line with no line feed comes at its stream's end. It
// reads the chunks Chunks gives (one reader, so a caller may mix the two),
// and on a break or a stop it puts back the bytes it read and did not
// give, so the next Lines or Chunks starts there. It waits as Chunks does.
//
//ergo:wait caller
func (r *Running) Lines(t *rt.Task) iter.Seq[ExecLine] {
	return func(yield func(ExecLine) bool) {
		if r.chunks == nil {
			return
		}
		var held [2]string // stdout's and stderr's bytes after their last line feed
		var end []ExecChunk
		defer func() {
			var back []ExecChunk
			for i, h := range held {
				if h != "" {
					back = append(back, ExecChunk{Text: h, Stderr: i == 1})
				}
			}
			r.unread(append(back, end...))
		}()
		for {
			c, ok := r.next(t)
			if !ok {
				return
			}
			s := 0
			if c.Stderr {
				s = 1
			}
			text := held[s]
			held[s] = ""
			if c.Text == "" {
				// The stream ended: what it held is its last line.
				if text != "" && !yield(ExecLine{Text: text, Stderr: c.Stderr}) {
					end = []ExecChunk{c}
					return
				}
				continue
			}
			text += c.Text
			for {
				i := strings.IndexByte(text, '\n')
				if i < 0 {
					break
				}
				line := text[:i]
				text = text[i+1:]
				if !yield(ExecLine{Text: line, Stderr: c.Stderr}) {
					held[s] = text
					return
				}
			}
			held[s] = text
		}
	}
}

// next is the next chunk for the caller on t: one put back first, then one
// a reader sent. It is false when both streams have ended or finish has
// begun. A stop of t raises the interruption.
func (r *Running) next(t *rt.Task) (ExecChunk, bool) {
	for {
		t.Check()
		select {
		case <-r.drop:
			return ExecChunk{}, false
		default:
		}
		if c, ok := r.takeBack(); ok {
			return c, true
		}
		select {
		case c, ok := <-r.chunks:
			return c, ok
		case <-r.drop:
			return ExecChunk{}, false
		case <-t.Done():
			t.Check()
		}
	}
}

// takeBack takes the first chunk unread put back, if any.
func (r *Running) takeBack() (ExecChunk, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.back) == 0 {
		return ExecChunk{}, false
	}
	c := r.back[0]
	r.back = r.back[1:]
	return c, true
}

// unread puts rest back before every chunk not given yet, in its order, so
// the next Chunks or Lines gives it first. Lines puts back what a break
// or a stop leaves of the chunks it read.
func (r *Running) unread(rest []ExecChunk) {
	if len(rest) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.back = append(rest, r.back...)
}

// Wait is r.Wait(): it waits on the caller's task t for the program's end
// and gives its status (128 plus the signal's number for a program a signal
// ended). It drops the lines the caller has not read, so a full buffer
// cannot hold the program. A stop of t ends the wait with an interruption;
// the program goes on until r's release, which ends it. Inside a mask the
// wait is uninterruptible. A second Wait gives the same status.
//
//ergo:wait caller
func (r *Running) Wait(t *rt.Task) int {
	t.Check()
	if r.detached.Load() {
		return r.status
	}
	select {
	case <-r.proc.exited():
	case <-t.Done():
		t.Check()
		<-r.proc.exited() // unreachable: Done is closed only for a stop
	}
	r.finish()
	return r.status
}

// Pid returns the started program's process ID, or 0 for an ended replay or
// already detached Running.
//
//ergo:wait none
func (r *Running) Pid() int {
	if r == nil {
		return 0
	}
	r.detachMu.Lock()
	defer r.detachMu.Unlock()
	if r.detached.Load() {
		return 0
	}
	return r.pid
}

// WriteStdin writes data to the interactive stdin pipe of r.
//
//ergo:host
//ergo:wait none
func (r *Running) WriteStdin(data string) error {
	if r == nil {
		return ExecFailed{Reason: "process has no stdin pipe"}
	}
	if r.mem != nil {
		return r.mem.writeStdin(data)
	}
	r.stdinMu.Lock()
	defer r.stdinMu.Unlock()
	if r.detached.Load() || r.stdinPipe == nil {
		return ExecFailed{Name: r.name, Reason: "process has no writable stdin pipe"}
	}
	return writeAllFile(r.stdinPipe, r.name, data)
}

// CloseStdin closes the interactive stdin pipe of r cleanly to signal EOF.
//
//ergo:wait none
func (r *Running) CloseStdin() error {
	if r == nil {
		return ExecFailed{Reason: "process has no stdin pipe"}
	}
	if r.mem != nil {
		return r.mem.closeStdin()
	}
	r.stdinMu.Lock()
	defer r.stdinMu.Unlock()
	if r.detached.Load() || r.stdinPipe == nil {
		return ExecFailed{Name: r.name, Reason: "process has no open stdin pipe"}
	}
	err := r.stdinPipe.Close()
	r.stdinPipe = nil
	if err != nil {
		return ExecFailed{Name: r.name, Reason: fsReason(err)}
	}
	return nil
}

// Close is the release of r (resources.md R5, R9): masked on ct, the task
// that releases it, it ends the program when it still runs (SIGTERM, the
// grace, SIGKILL; see the lifecycle above) and then finishes as Wait does.
//
//ergo:wait none
//ergo:release caller
func (r *Running) Close(ct *rt.Task) {
	if r.detached.Load() {
		return
	}
	v1.Release(ct, func() {
		if r.detached.Load() {
			return
		}
		r.end()
		r.finish()
	})
}

// Stop is the consuming, status-returning form of Close. It completes the
// same masked shutdown even when ct is already stopped; it must not call
// Wait, whose interruption point would lose the status after cleanup.
//
//ergo:wait none
//ergo:release caller
func (r *Running) Stop(ct *rt.Task) int {
	if r.detached.Load() {
		return 0
	}
	r.Close(ct)
	return r.status
}

// ExecWaitFor is exec.WaitFor(r, d): Wait with a deadline, on the
// caller's task t. span, t and s are the hidden site, task and scheduler
// arguments, as After's. A program that has ended gives its status at
// once and arms no deadline, so the result does not depend on d or on the
// Scheduler. Otherwise After races Wait, on a child of t, against s's
// deadline: the end first gives the status; the deadline first stops the
// child's Wait, which leaves the program, its group and its unread bytes
// to r's owner, and fails Expired. Wait is safe on any task: it waits on
// channels and finish runs once, so the child may wait on r while the
// caller owns it (stdlib.md, exec: WaitFor).
//
//ergo:host
//ergo:wait child
func ExecWaitFor(span v1.Site, t *rt.Task, s v1.Sleeper, r *Running, d time.Duration) (int, error) {
	select {
	case <-r.proc.exited():
		return r.Wait(t), nil
	default:
	}
	return v1.After(span, t, s, nil, d, func(ct *rt.Task) (int, error) {
		return r.Wait(ct), nil
	})
}

// ExecHostRunningExited is ExecWaitFor's first look at the Running rd
// views: whether its program has ended, without waiting. The runtime's
// twin is ergo_exec_running_exited.
//
//ergo:host
//ergo:wait none
func ExecHostRunningExited(rd *RunningReader) bool {
	select {
	case <-rd.proc.exited():
		return true
	default:
		return false
	}
}

// ExecHostRunningWait is r.Wait(t) of the Running rd views: the wait
// ExecWaitFor's child makes for the caller, who still owns r.
//
//ergo:host
//ergo:wait caller
func ExecHostRunningWait(t *rt.Task, rd *RunningReader) int { return (*Running)(rd).Wait(t) }

// ExecHostRunningStop is r.Stop(ct) of the Running rd views, the runtime's
// ergo_exec_running_stop. It goes with the Go route.
//
//ergo:host
//ergo:wait none
//ergo:release caller
func ExecHostRunningStop(ct *rt.Task, rd *RunningReader) int { return (*Running)(rd).Stop(ct) }

// timer is r.after(d), or a channel that never fires when r has no clock
// (the Script's replay, whose program has ended and whose lines are read).
func (r *Running) timer(d time.Duration) <-chan time.Time {
	if r.after == nil {
		return nil
	}
	return r.after(d)
}

// end ends a program that still runs: SIGTERM to its group and the grace,
// then SIGKILL, and waits for its end. A program that has ended gets no
// signal here.
func (r *Running) end() {
	select {
	case <-r.proc.exited():
		return
	default:
	}
	if r.grace > 0 {
		r.proc.signal(syscall.SIGTERM)
		select {
		case <-r.proc.exited():
			return
		case <-r.timer(r.grace):
		}
	}
	r.proc.signal(syscall.SIGKILL)
	<-r.proc.exited()
}

// finish runs once, after the program exited: the output is read to its
// end for at most execWaitDelay, what is left of the group is killed, the
// output a process outside the group holds is closed, the program is
// reaped and the group waited for, and the sinks' files are closed.
func (r *Running) finish() {
	r.once.Do(func() {
		r.detachMu.Lock()
		if r.detached.Load() {
			r.detachMu.Unlock()
			return
		}
		r.finished = true
		r.detachMu.Unlock()
		r.stdinMu.Lock()
		if r.stdinPipe != nil {
			_ = r.stdinPipe.Close()
			r.stdinPipe = nil
		}
		r.stdinMu.Unlock()
		close(r.drop)
		select {
		case <-r.ended:
		case <-r.timer(execWaitDelay):
		}
		r.proc.signal(syscall.SIGKILL) // what is left of the group
		select {
		case <-r.ended:
		default:
			for _, p := range r.pipes {
				_ = p.Close()
			}
			<-r.ended
		}
		r.status = r.proc.reap()
		for _, f := range r.files {
			_ = f.Close()
		}
	})
}

// hostProc is a program of the host in a process group of its own.
type hostProc struct {
	mu       sync.Mutex
	child    *execChild
	group    int
	exit     execExit
	done     chan struct{}
	detached bool
}

func (p *hostProc) exited() <-chan struct{} { return p.done }

func (p *hostProc) signal(sig syscall.Signal) {
	p.mu.Lock()
	detached := p.detached
	group := p.group
	p.mu.Unlock()
	if detached {
		return
	}
	if sig == syscall.SIGKILL {
		execKillGroup(group)
		return
	}
	execSignalGroup(group, sig)
}

func (p *hostProc) reap() int {
	p.mu.Lock()
	if p.detached {
		p.mu.Unlock()
		return 0
	}
	child := p.child
	group := p.group
	exit := p.exit
	p.mu.Unlock()
	status := child.reap()
	execAwaitGroupEnd(group)
	exit.close()
	return status
}

func (p *hostProc) detach() (*execChild, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.detached || p.child == nil {
		return nil, false
	}
	p.detached = true
	child := p.child
	p.child = nil
	return child, true
}

func (p *hostProc) isDetached() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.detached
}

// ExecStart is the body of exec.Host's Start on the caller's task t: it
// starts name with args as ExecRun does (env over the host's environment,
// dir, stdin), with its standard output and standard error going to the
// sinks outKind and errKind (exec.ergo's sinkKind; a file sink names its
// path and whether it appends). It returns once the program has started.
//
//ergo:host
//ergo:wait caller
func ExecStart(t *rt.Task, name string, args []string, env map[string]string, dir string, stdin string, grace time.Duration, outKind int, outPath string, outAppend bool, errKind int, errPath string, errAppend bool) (*Running, error) {
	return execStartCore(t, "", name, args, env, dir, stdin, false, grace, outKind, outPath, outAppend, errKind, errPath, errAppend)
}

// ExecStartIn is ExecStart for a command of exec.NewTestHost's folder root,
// in the folder's sandbox on Linux, as ExecRunIn is ExecRun's.
//
//ergo:host
//ergo:wait caller
func ExecStartIn(t *rt.Task, root string, name string, args []string, env map[string]string, dir string, stdin string, grace time.Duration, outKind int, outPath string, outAppend bool, errKind int, errPath string, errAppend bool) (*Running, error) {
	return execStartCore(t, root, name, args, env, dir, stdin, false, grace, outKind, outPath, outAppend, errKind, errPath, errAppend)
}

// ExecStartInteractive starts name with a live writable stdin pipe and the
// caller-selected stdout/stderr sinks.
//
//ergo:host
//ergo:wait caller
func ExecStartInteractive(t *rt.Task, name string, args []string, env map[string]string, dir string, stdin string, grace time.Duration, outKind int, outPath string, outAppend bool, errKind int, errPath string, errAppend bool) (*Running, error) {
	return execStartCore(t, "", name, args, env, dir, stdin, true, grace, outKind, outPath, outAppend, errKind, errPath, errAppend)
}

// ExecStartInteractiveIn is ExecStartInteractive confined to root.
//
//ergo:host
//ergo:wait caller
func ExecStartInteractiveIn(t *rt.Task, root string, name string, args []string, env map[string]string, dir string, stdin string, grace time.Duration, outKind int, outPath string, outAppend bool, errKind int, errPath string, errAppend bool) (*Running, error) {
	return execStartCore(t, root, name, args, env, dir, stdin, true, grace, outKind, outPath, outAppend, errKind, errPath, errAppend)
}

// execStartCore is ExecStart and ExecStartInteractive's shared body.
func execStartCore(t *rt.Task, root string, name string, args []string, env map[string]string, dir string, stdin string, interactiveStdin bool, grace time.Duration, outKind int, outPath string, outAppend bool, errKind int, errPath string, errAppend bool) (*Running, error) {
	t.Check()
	if interactiveStdin && stdin != "" {
		return nil, ExecFailed{Name: name, Reason: "interactive start cannot specify buffered Stdin; use WriteStdin"}
	}
	cmd, err := ExecCommand(name, args, env, dir, stdin)
	if err != nil {
		return nil, err
	}
	cmd.SysProcAttr = execGroupAttr()
	var inR, inW *os.File
	var files []*os.File  // the sinks' files, the parent's copies
	var writes []*os.File // the write ends of the ToCaller pipes, the parent's copies
	var reads [2]*os.File // the read ends: stdout's, stderr's
	var outW *os.File     // what standard output goes to; nil for the null device
	fail := func(err error) (*Running, error) {
		for _, f := range slices.Concat([]*os.File{inR, inW}, files, writes, reads[:]) {
			if f != nil {
				_ = f.Close()
			}
		}
		return nil, err
	}
	if interactiveStdin {
		inR, inW, err = os.Pipe()
		if err != nil {
			return fail(execErr(name, err))
		}
		cmd.Stdin = inR
	}
	for i, s := range []struct {
		kind   int
		path   string
		append bool
		label  string
	}{{outKind, outPath, outAppend, "stdout"}, {errKind, errPath, errAppend, "stderr"}} {
		var w *os.File
		switch s.kind {
		case execInherit:
			w = []*os.File{os.Stdout, os.Stderr}[i]
		case execDiscard:
			// nil: os/exec gives the program the null device.
		case execToFile:
			flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
			if s.append {
				flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
			}
			f, err := os.OpenFile(s.path, flags, 0o644)
			if err != nil {
				return fail(ExecFailed{Name: name, Reason: s.label + " " + s.path + ": " + fsReason(err)})
			}
			files = append(files, f)
			w = f
		case execToCaller:
			pr, pw, err := os.Pipe()
			if err != nil {
				return fail(execErr(name, err))
			}
			reads[i] = pr
			writes = append(writes, pw)
			w = pw
		case execToStdout:
			if i == 0 {
				return fail(execToItself(name))
			}
			w = outW // the very file standard output goes to: one pipe or file keeps the write order of the two
		default:
			panic("exec: unknown sink kind")
		}
		if i == 0 {
			outW = w
			if w != nil {
				cmd.Stdout = w
			}
		} else if w != nil {
			cmd.Stderr = w
		}
	}
	exit, err := execWatchExit()
	if err != nil {
		return fail(execErr(name, err))
	}
	v1.FlushStdout() // the child starts after what was printed (stdlib.md io 11)
	child, err := execBegin(cmd, root)
	if inR != nil {
		_ = inR.Close() // child holds its copy
		inR = nil
	}
	for _, w := range writes {
		_ = w.Close() // the program holds its own copies
	}
	writes = nil
	if err != nil {
		_ = inW.Close()
		exit.close()
		return fail(execStartErr(name, err))
	}
	start := execStartTime(child.pid)
	p := &hostProc{child: child, group: child.pid, exit: exit, done: make(chan struct{})}
	go func() {
		exit.await(p.group)
		close(p.done)
		if p.isDetached() {
			exit.close()
		}
	}()
	return newRunningHost(p, name, child.pid, start, root != "", grace, reads[0], reads[1], inW, files), nil
}

// execSignalHook, when set, runs just before a signal other than SIGKILL
// goes to a group. Only a test sets it.
var execSignalHook func(group int, sig syscall.Signal)

// execSignalGroup sends sig to each process of the group, which the
// caller has not reaped the leader of.
func execSignalGroup(group int, sig syscall.Signal) {
	if execSignalHook != nil {
		execSignalHook(group, sig)
	}
	_ = execKill(-group, sig)
}

// replayProc is a program that has already ended with status: the Script
// provider's.
type replayProc struct{ status int }

var execClosed = func() chan struct{} { c := make(chan struct{}); close(c); return c }()

func (replayProc) exited() <-chan struct{} { return execClosed }
func (replayProc) signal(syscall.Signal)   {}
func (p replayProc) reap() int             { return p.status }

// ExecReplay is the body of exec.Script's Start: a Running whose program
// has already ended with status, and whose Chunks give chunks, which
// exec.ergo cuts from the recorded Result (caller: a stream's sink is
// ToCaller). It starts nothing.
//
//ergo:wait none
func ExecReplay(chunks []ExecChunk, status int, caller bool) *Running {
	chunks = slices.Clone(chunks)
	r := &Running{proc: replayProc{status: status}, drop: make(chan struct{}), ended: make(chan struct{})}
	if caller {
		r.chunks = make(chan ExecChunk, len(chunks))
		// The buffer holds every chunk, so the filler never waits; it runs
		// apart only so that the call itself holds no channel operation
		// (ExecReplay is a noWait binding).
		go func(ch chan<- ExecChunk) {
			for _, c := range chunks {
				ch <- c
			}
			close(ch)
		}(r.chunks)
	}
	close(r.ended)
	return r
}

// The Go twins of compiler/nativert ergo_exec.c's Running primitives
// (the t row kind running): std exec's bodies of Start, StartIn,
// StartInteractive, StartInteractiveIn, Script's replay and Running's
// Lines, Chunks, WriteStdin and CloseStdin are Ergo over them
// (hostrun.ergo), and TestNativeExecRunningAgreesWithGo holds each C
// primitive to its twin. Pid, Wait, Stop and Close bind Running's own
// methods. Each twin forwards to what Running already does.

// ExecHostStart is execStartCore over ExecHostSpawn's request (the two
// sinks, then ExecHostRun's fields), in the sandbox of root when it is not
// "", with an interactive standard input when interactive. A failure is a
// kind: ExecHostSpawn's (1, 2, 3 the command; 4 the start's errno; 5 a
// sink's file that would not open, with its errno and the sink; 7 ToStdout
// for standard output), or 9 with Go's reason, which ergo_exec_start gives
// as kind 4 and the errno, or kind 8 and the sandbox's step, instead. A
// failed start gives a Running that has ended, as ergo_exec_start gives a
// closed cell, so the body's release of it on the failure's path is a
// no-op.
//
//ergo:host
//ergo:wait caller
func ExecHostStart(t *rt.Task, root string, interactive bool, grace time.Duration, req string) (*Running, int, int, int, string) {
	t.Check()
	fs := hostFields(req)
	_, kind, e := hostCommand(fs[6:])
	if kind != 0 {
		return ExecReplay(nil, 0, false), kind, e, 0, ""
	}
	var sinks [2]execSpawnSink
	for i := range sinks {
		k, _ := strconv.Atoi(fs[3*i])
		sinks[i] = execSpawnSink{k, fs[3*i+1], fs[3*i+2] == "1"}
		if k == execToStdout && i == 0 {
			return ExecReplay(nil, 0, false), 7, 0, 0, ""
		}
		if k == execToFile {
			// execStartCore opens it again: the same flags, so the same file.
			flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
			if sinks[i].append {
				flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
			}
			f, err := os.OpenFile(sinks[i].path, flags, 0o644)
			if err != nil {
				return ExecReplay(nil, 0, false), 5, errnoOf(err), i, ""
			}
			_ = f.Close()
		}
	}
	argc, _ := strconv.Atoi(fs[10])
	env := map[string]string{}
	for _, kv := range fs[11+argc:] {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	r, err := execStartCore(t, root, fs[6], fs[11:11+argc], env, fs[7], fs[8], interactive, grace, sinks[0].kind, sinks[0].path, sinks[0].append, sinks[1].kind, sinks[1].path, sinks[1].append)
	switch f := err.(type) {
	case nil:
		return r, 0, 0, 0, ""
	case ExecNotFound:
		return ExecReplay(nil, 0, false), 4, int(syscall.ENOENT), 0, ""
	case ExecDenied:
		return ExecReplay(nil, 0, false), 4, int(syscall.EACCES), 0, ""
	case ExecFailed:
		return ExecReplay(nil, 0, false), 9, 0, 0, f.Reason
	}
	panic("exec: ExecHostStart: " + err.Error())
}

// ExecHostRunningNext is r.next(t) for Chunks and Lines: the chunk's text,
// whether it came from standard error, and false when none is left (none
// at all when no stream's sink is ToCaller).
//
//ergo:host
//ergo:wait caller
func ExecHostRunningNext(t *rt.Task, rd *RunningReader) (string, bool, bool) {
	r := (*Running)(rd)
	if r.chunks == nil {
		return "", false, false
	}
	c, ok := r.next(t)
	return c.Text, c.Stderr, ok
}

// RunningReader is std exec's reader: the view of a Running the
// sequences of its Lines and Chunks bodies keep, as Running.Chunks's
// iterator keeps its receiver. It is the Running itself under a type of
// its own (std's reader, whose Go type is one declaration's): it owns
// nothing and releases nothing, and once the Running's owner releases it
// (Wait, Stop, Close) the view reads no chunk.
type RunningReader Running

// ExecHostRunningReader is r's view (RunningReader), the same Running.
//
// Marked host as the other operations a host provider reaches through
// Running are, though it only converts r: it touches no host state.
//
//ergo:host
//ergo:wait none
func ExecHostRunningReader(r *Running) *RunningReader { return (*RunningReader)(r) }

// ExecHostRunningUnread is r.unread of one chunk: Lines's rest after a
// break, put back before every chunk not given yet.
//
// Marked host as the other operations a host provider reaches through
// Running are, though it changes only r's own buffer.
//
//ergo:host
//ergo:wait none
func ExecHostRunningUnread(rd *RunningReader, text string, stderr bool) {
	(*Running)(rd).unread([]ExecChunk{{Text: text, Stderr: stderr}})
}

// ExecHostRunningWriteStdin is r.WriteStdin(data): kind 0, 1 when r has
// no writable pipe (as ergo_exec_running_write_stdin gives it), or 9 with
// any other failure's reason (the C primitive gives kind 2 and the
// write's errno instead); and r's name.
//
//ergo:host
//ergo:wait none
func ExecHostRunningWriteStdin(r *Running, data string) (int, int, string, string) {
	if err := r.WriteStdin(data); err != nil {
		f := err.(ExecFailed)
		if f.Reason == "process has no writable stdin pipe" {
			return 1, 0, f.Name, ""
		}
		return 9, 0, f.Name, f.Reason
	}
	return 0, 0, r.name, ""
}

// ExecHostRunningCloseStdin is r.CloseStdin() as
// ExecHostRunningWriteStdin gives r.WriteStdin.
//
//ergo:host
//ergo:wait none
func ExecHostRunningCloseStdin(r *Running) (int, int, string, string) {
	if err := r.CloseStdin(); err != nil {
		f := err.(ExecFailed)
		if f.Reason == "process has no open stdin pipe" {
			return 1, 0, f.Name, ""
		}
		return 9, 0, f.Name, f.Reason
	}
	return 0, 0, r.name, ""
}

// ExecHostReplay is ExecReplay of the chunks texts, each from standard
// error when its stderr word is not 0.
//
//ergo:wait none
func ExecHostReplay(texts []string, stderr []int, status int, caller bool) *Running {
	chunks := make([]ExecChunk, len(texts))
	for i, s := range texts {
		chunks[i] = ExecChunk{Text: s, Stderr: stderr[i] != 0}
	}
	return ExecReplay(chunks, status, caller)
}

// fsReason is the cause of a file system failure without the operation
// and the path, as runtime/v1's fs bodies write it.
func fsReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
