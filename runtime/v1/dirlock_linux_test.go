package v1

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

const dirLockVariable = "ERGO_RUNTIME_V1_DIRLOCK"

// TestDirLockHelper is the other process of TestFSLockFileLocksAFolder:
// it takes a folder's lock as Go's store eviction does (internal/store
// takeAside: os.Open of the folder, then flock LOCK_EX|LOCK_NB), or tries
// it, says what it got on standard output, and holds what it took until
// its standard input closes. It does nothing in a normal run.
func TestDirLockHelper(t *testing.T) {
	dir := os.Getenv(dirLockVariable)
	if dir == "" {
		t.Skip("the other process of TestFSLockFileLocksAFolder")
	}
	f, err := os.Open(dir)
	if err != nil {
		os.Stdout.WriteString("error\n")
		os.Exit(1)
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		os.Stdout.WriteString("busy\n")
	} else {
		os.Stdout.WriteString("held\n")
	}
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(0)
}

// TestFSLockFileLocksAFolder checks fs.LockFile's body on a directory
// against another process that locks the folder as Go's store eviction
// does: while that process holds the folder, LockFile finds it busy; once
// the process ends (its descriptor closed), LockFile takes it; and while
// LockFile holds it, the other process's try is busy. A second process,
// not a second open in this one, because the lock is shared by two tools
// in two processes and that is the exclusion the store's eviction rests
// on: a build of either tool holding its folder is passed over by the
// other's eviction. Mutant store-evict-dirlock-eisdir (runtime/v1 ledger):
// a directory left as the EISDIR failure of the first open.
func TestFSLockFileLocksAFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "entry")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	other := func() (*exec.Cmd, string, func()) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestDirLockHelper$")
		cmd.Env = append(os.Environ(), dirLockVariable+"="+dir)
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := proclimit.Start(cmd, 256<<20); err != nil {
			t.Fatal(err)
		}
		said, _ := bufio.NewReader(out).ReadString('\n')
		return cmd, said, func() {
			in.Close()
			_ = cmd.Wait()
		}
	}
	_, said, end := other()
	if said != "held\n" {
		end()
		t.Fatalf("the other process on a free folder said %q; want held", said)
	}
	if fd, err := FSLockFile(dir, 0); err != nil || fd != -1 {
		end()
		t.Fatalf("FSLockFile(folder another process holds) = %d, %v; want -1 (busy)", fd, err)
	}
	end()
	mine, err := FSLockFile(dir, 0)
	if err != nil || mine < 0 {
		t.Fatalf("FSLockFile(folder after the holder ended) = %d, %v; want a lock", mine, err)
	}
	_, said, end = other()
	end()
	FSUnlockFile(mine)
	if said != "busy\n" {
		t.Fatalf("the other process on a folder FSLockFile holds said %q; want busy", said)
	}
}
