package cases

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cevr/ergo/internal/proclimit"
)

// live is what one run owns and must undo on every exit path it controls:
// the process groups it started and has not yet stopped for the last time,
// and the directories it made and has not yet removed. mu serializes every
// start, stop and removal with the signal handler (Interrupt), so the handler
// cannot miss a group that started, and nothing starts or is made after the
// handler began.
type Live struct {
	mu     sync.Mutex
	closed bool // a signal stops the run: nothing more starts
	// groups maps each started group's leader to the scratch directory its
	// descendants share, or "" when the command ran in no directory of this
	// run (a compiler leg in the checkout: its folder is the host's too).
	groups map[*os.Process]string
	dirs   map[string]bool
}

func NewLive() *Live {
	return &Live{groups: map[*os.Process]string{}, dirs: map[string]bool{}}
}

// stopGroupDir stops the group of process and, when its command ran in a
// directory of this run, the command's descendants that left the group.
// process_unix.go's /proc scan installs the sweep; a host with no /proc
// keeps only the group stop.
var stopGroupDir = func(process *os.Process, _ string) { stopGroup(process) }

// errStopping is why a command does not start once a signal stops the run.
var errStopping = errors.New("the runner is stopping")

// start starts command, the leader of its own process group, and registers
// the group in the same critical section.
func (l *Live) start(command *exec.Cmd, memory uint64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return errStopping
	}
	// Every command, a compiler leg too, is the first process the kernel's
	// out-of-memory killer stops; memory (0: none) bounds a built program.
	if err := proclimit.Start(command, memory); err != nil {
		return err
	}
	l.groups[command.Process] = l.sweepDir(command.Dir)
	return nil
}

// stop stops the group of process while it is registered: the timeout's and
// the cap's stop. After release it does nothing, so it never signals a group
// the run no longer owns.
func (l *Live) stop(process *os.Process) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if dir, ok := l.groups[process]; ok {
		stopGroupDir(process, dir)
	}
}

// release stops the group of process a last time and forgets it. When
// sweep is true it also reaps the command's descendants that left the
// group: a command that failed or was stopped may have left them, and its
// scratch folder is the only name they keep. A command that finished keeps
// what it left outside the group; a runner that did not start it has no
// claim on it. A second release does nothing.
func (l *Live) release(process *os.Process, sweep bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if dir, ok := l.groups[process]; ok {
		if sweep {
			stopGroupDir(process, dir)
		} else {
			stopGroup(process)
		}
		delete(l.groups, process)
	}
}

// sweepDir returns the directory whose contents a command's descendants
// share: the innermost directory MakeDir made that holds dir. A command
// that runs elsewhere names none, so a stop sweeps nothing there; the
// checkout belongs to every process on the host, not to the run.
func (l *Live) sweepDir(dir string) string {
	if dir == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	best := ""
	for made := range l.dirs {
		if dir == made || strings.HasPrefix(dir, made+string(filepath.Separator)) {
			if len(made) > len(best) {
				best = made
			}
		}
	}
	return best
}

// MakeDir makes a fresh directory as os.MkdirTemp does and registers it. It
// returns the directory with its links resolved: HOME and the working
// directory of a case name the same place (on darwin TMPDIR goes through a
// link).
func (l *Live) MakeDir(parent, pattern string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return "", errStopping
	}
	dir, err := os.MkdirTemp(parent, pattern)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		RemoveAll(dir)
		return "", err
	}
	l.dirs[resolved] = true
	return resolved, nil
}

// RemoveDir removes a directory MakeDir made and forgets it.
func (l *Live) RemoveDir(dir string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.dirs, dir)
	RemoveAll(dir)
}

// Interrupt is the first signal's work: it closes the run for good, so no
// command starts and no directory is made after it, stops every live group
// and removes every directory of the run.
func (l *Live) Interrupt() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	for process, dir := range l.groups {
		stopGroupDir(process, dir)
	}
	for dir := range l.dirs {
		// A process the stop just killed can finish one last call, such as
		// making a file, after the first pass; so try a few times.
		for range 20 {
			RemoveAll(dir)
			if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		delete(l.dirs, dir)
	}
}

// HandleSignals handles stopSignals until the returned function is called.
// On the first one it stops the run (Interrupt), prints "NAME: stopped by
// <signal>" to stderr and exits 128 plus the signal number, as `ergo run`
// does.
func (l *Live) HandleSignals(stderr io.Writer, name string) (done func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, stopSignals...)
	quit := make(chan struct{})
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		select {
		case sig := <-signals:
			l.Interrupt()
			which, code := signalExit(sig)
			fmt.Fprintf(stderr, "%s: stopped by %s\n", name, which)
			os.Exit(code)
		case <-quit:
		}
	}()
	return func() {
		signal.Stop(signals)
		close(quit)
		<-ended
	}
}
