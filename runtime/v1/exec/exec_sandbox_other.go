//go:build !linux

package exec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
)

// On darwin a command of exec.NewTestHost's folder runs under a seatbelt
// (docs/spec/rows.md, Test's ambient 5): /usr/bin/sandbox-exec applies
// execSeatbeltProfile to itself and execs the program in place, so the
// pid, the group, the streams, the directory and the exit are the
// program's. compiler/nativert's ergo_exec_darwin.c runs the same program
// with the same profile. A seatbelt that cannot be applied fails the
// command (execSandboxError); it never runs unconfined. On any other host
// only the path check holds.

const execSeatbelt = "/usr/bin/sandbox-exec"

// execSeatbeltProfile: reads everywhere, writes in the folder ROOT (its
// links resolved: a seatbelt compares resolved paths) and to the devices.
const execSeatbeltProfile = `(version 1)(allow default)(deny file-write*)(allow file-write* (subpath (param "ROOT")))(allow file-write-data (subpath "/dev"))`

func execSandboxStart(cmd *exec.Cmd, root string) (*execChild, error) {
	if runtime.GOOS != "darwin" {
		return execHostStart(cmd)
	}
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	folder, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, execSandboxError{fmt.Errorf("bind the folder %s: %w", root, err)}
	}
	if err := execSeatbeltHolds(); err != nil {
		return nil, execSandboxError{err}
	}
	if errno := execRefusal(cmd.Path, cmd.Dir); errno != 0 {
		return nil, &os.PathError{Op: "fork/exec", Path: cmd.Path, Err: errno}
	}
	cmd.Args = append(execSeatbeltArgs(folder, cmd.Path), cmd.Args[1:]...)
	cmd.Path = execSeatbelt
	return execHostStart(cmd)
}

// execSeatbeltArgs is the command line that runs the program path in the
// seatbelt of folder, up to the program's own arguments.
func execSeatbeltArgs(folder, path string) []string {
	return []string{execSeatbelt, "-D", "ROOT=" + folder, "-p", execSeatbeltProfile, "--", path}
}

var execSeatbeltChecked struct {
	mu    sync.Mutex
	holds bool
}

// execSeatbeltHolds runs /usr/bin/true in a seatbelt before the first
// command of the process that needs one. A host that applies none is then
// the sandbox's failure and not the program's exit status. A process in a
// seatbelt itself is refused here: macOS applies no second one.
func execSeatbeltHolds() error {
	c := &execSeatbeltChecked
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.holds {
		return nil
	}
	args := execSeatbeltArgs("/", "/usr/bin/true")
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	var ended *exec.ExitError
	switch {
	case err == nil:
		c.holds = true
		return nil
	case !errors.As(err, &ended):
		return err
	case bytes.Contains(out, []byte("sandbox_apply: Operation not permitted")):
		return errors.New("a seatbelt cannot be applied inside another")
	}
	return fmt.Errorf("%s: %w: %s", execSeatbelt, err, bytes.TrimSpace(out))
}

// execRefusal is the errno execve gives for the program path, read from
// dir, or 0: sandbox-exec would tell of it only by its own exit status,
// and would hand a file of no known format to the shell.
func execRefusal(path, dir string) syscall.Errno {
	at := func(p string) string {
		if dir == "" || filepath.IsAbs(p) {
			return p
		}
		return dir + "/" + p
	}
	interpreter, errno := execImage(at(path))
	if errno != 0 || interpreter == "" {
		return errno
	}
	second, errno := execImage(at(interpreter))
	if errno == 0 && second != "" {
		return syscall.ENOEXEC // a script is no script's interpreter
	}
	return errno
}

// execImage reads what execve would run at path: the interpreter a script
// names, "" for a Mach-O file, or the errno of what is neither.
func execImage(path string) (string, syscall.Errno) {
	const xOK = 1
	refused := func(err error) (string, syscall.Errno) {
		var errno syscall.Errno
		if !errors.As(err, &errno) {
			errno = syscall.EIO
		}
		return "", errno
	}
	info, err := os.Stat(path)
	if err != nil {
		return refused(err)
	}
	if !info.Mode().IsRegular() {
		return "", syscall.EACCES
	}
	if err := syscall.Access(path, xOK); err != nil {
		return refused(err)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", 0 // it may be run and not read: execve tells
	}
	defer f.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return refused(err)
	}
	if line, ok := strings.CutPrefix(string(head[:n]), "#!"); ok {
		line = strings.TrimLeft(line, " \t")
		if end := strings.IndexAny(line, " \t\n#\x00"); end >= 0 {
			line = line[:end]
		}
		if line == "" {
			return "", syscall.ENOEXEC
		}
		return line, 0
	}
	if n >= 4 {
		switch string(head[:4]) {
		case "\xcf\xfa\xed\xfe", "\xce\xfa\xed\xfe", "\xca\xfe\xba\xbe", "\xca\xfe\xba\xbf":
			return "", 0
		}
	}
	return "", syscall.ENOEXEC
}

// execSandboxEnd has no helper to end.
func execSandboxEnd(root string) {}

// execSandboxError is a failure of the sandbox itself: the program did not
// run (exec_sandbox_linux.go's, whose text it shares).
type execSandboxError struct{ err error }

func (e execSandboxError) Error() string { return e.err.Error() }

func sandboxReason(err error) string { return "the test's folder sandbox: " + err.Error() }
