package v1

import (
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// TestFSLockFileExcludes checks fs.LockFile's body in one process, as
// flock excludes two open file descriptions of one process: a second
// lock of a held file is busy (-1, no error) after its wait, another
// open of it gets not even a shared kernel lock, a lock after the
// holder's unlock is taken, a second unlock of one lock closes nothing,
// and a missing folder is NotFound. Mutants (runtime/v1 ledger): a
// shared lock (LOCK_SH) lets another open's shared lock in; an unlock
// that forgets to close keeps the file locked; a lock numbered by its
// descriptor lets a second unlock close the next lock's descriptor.
func TestFSLockFileExcludes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := FSLockFile(path, 0)
	if err != nil || first < 0 {
		t.Fatalf("FSLockFile(free) = %d, %v; want a lock", first, err)
	}
	if second, err := FSLockFile(path, 0); err != nil || second != -1 {
		t.Fatalf("FSLockFile(held) = %d, %v; want -1 (busy)", second, err)
	}
	if second, err := FSLockFile(path, 3_000_000); err != nil || second != -1 {
		t.Fatalf("FSLockFile(held, 3ms) = %d, %v; want -1 (busy)", second, err)
	}
	// Another open of the file, as another process makes, is shut out of
	// even a shared lock: the lock is exclusive in the kernel, not only
	// among this process's turns.
	if fd, err := syscall.Open(path, syscall.O_RDWR, 0); err != nil {
		t.Fatal(err)
	} else {
		if err := syscall.Flock(fd, syscall.LOCK_SH|syscall.LOCK_NB); err != syscall.EWOULDBLOCK {
			t.Fatalf("a shared lock of a held file from another open = %v; want EWOULDBLOCK", err)
		}
		_ = syscall.Close(fd)
	}
	FSUnlockFile(first)
	again, err := FSLockFile(path, 0)
	if err != nil || again < 0 {
		t.Fatalf("FSLockFile(after unlock) = %d, %v; want a lock", again, err)
	}
	// The descriptor first had is again's now (the lowest free number):
	// a second unlock of first must leave again's lock held.
	FSUnlockFile(first)
	if other, err := FSLockFile(path, 0); err != nil || other != -1 {
		t.Fatalf("FSLockFile(held again) = %d, %v; want -1 (busy)", other, err)
	}
	FSUnlockFile(again)
	if _, err := FSLockFile(filepath.Join(path+".d", "x"), 0); err != (NotFound{Path: filepath.Join(path+".d", "x")}) {
		t.Fatalf("FSLockFile(missing folder) error = %#v; want NotFound", err)
	}
}

// TestFSLockFileTakesTurns checks the lock's order within one process: a
// waiter takes the lock after at most one release for each caller queued
// before it, however often another caller asks again. The holder unlocks
// and asks again at once, as a node's write path does, with a waiter
// queued before it; the waiter takes the lock after one release, counted,
// never timed, and the holder's new ask waits behind it. Then a waiter
// that gives up holds nothing: no turn, no queue place, no descriptor,
// counted. Mutants (runtime/v1 ledger): fleet-route-filelock-newest-turn,
// a release that hands the turn to the newest waiter, so the holder that
// asks again barges (2 releases); fleet-route-filelock-gave-up-stays-queued,
// a waiter that gives up and keeps its queue place.
func TestFSLockFileTakesTurns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	hold, err := FSLockFile(path, 0)
	if err != nil || hold < 0 {
		t.Fatalf("FSLockFile(free) = %d, %v; want a lock", hold, err)
	}
	ask := func() chan int {
		got := make(chan int, 1)
		go func() {
			n, _ := FSLockFile(path, time.Hour)
			got <- n
		}()
		return got
	}
	waiter := ask()
	for queued(path) != 1 {
		runtime.Gosched()
	}
	again := ask()
	for queued(path) != 2 {
		runtime.Gosched()
	}
	lockTurns.Lock()
	before := lockTurns.releases
	lockTurns.Unlock()
	FSUnlockFile(hold)
	var w, a int
	select {
	case w = <-waiter:
	case a = <-again:
		FSUnlockFile(a)
		w = <-waiter
	}
	lockTurns.Lock()
	releases := lockTurns.releases - before
	lockTurns.Unlock()
	if w < 0 || releases != 1 {
		t.Fatalf("the waiter took the lock as %d after %d releases; want a lock after 1", w, releases)
	}
	FSUnlockFile(w)
	if a == 0 {
		a = <-again
	}
	locks := heldLocks()

	// A waiter that gives up holds nothing.
	if n, err := FSLockFile(path, 3_000_000); err != nil || n != -1 {
		t.Fatalf("FSLockFile(held, 3ms) = %d, %v; want -1 (busy)", n, err)
	}
	if queued(path) != 0 || heldLocks() != locks {
		t.Fatalf("a waiter that gave up left %d in the queue and %d locks; want 0 and %d", queued(path), heldLocks(), locks)
	}
	FSUnlockFile(a)
}

func queued(path string) int {
	lockTurns.Lock()
	defer lockTurns.Unlock()
	if t := lockTurns.paths[path]; t != nil {
		return len(t.waiting)
	}
	return 0
}

func heldLocks() int {
	fileLocks.Lock()
	defer fileLocks.Unlock()
	return len(fileLocks.held)
}

// TestFSLockFileGateBound checks the order across processes, through
// flockFile, whose every call is its own open file description, as each
// process's is (FSLockFile's turns make a process one such caller). A
// holder H has the lock; a waiter W finds it held, takes the gate and
// waits. H gives the lock back (one release) and asks again at once, as a
// hot writer does: W takes the lock, and H's new ask has nothing while W
// holds it, counted by the order of the answers, never timed. Then a
// caller that gives up at the gate holds no gate. Mutant (runtime/v1
// ledger): a caller that skips the gate when its file is there lets H
// take the lock first.
func TestFSLockFileGateBound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	far := time.Now().Add(time.Hour)
	gated := make(chan struct{}, 4)
	gateTaken = func(string) {
		select {
		case gated <- struct{}{}:
		default:
		}
	}
	defer func() { gateTaken = func(string) {} }()
	h, err := flockFile(path, far)
	if err != nil || h < 0 {
		t.Fatalf("flockFile(free) = %d, %v; want a lock", h, err)
	}
	answer := func() chan int {
		got := make(chan int, 1)
		go func() {
			fd, _ := flockFile(path, far)
			got <- fd
		}()
		return got
	}
	w := answer()
	<-gated
	_ = syscall.Close(h)
	again := answer()
	var wfd, hfd int
	select {
	case wfd = <-w:
	case hfd = <-again:
		_ = syscall.Close(hfd)
		t.Fatalf("after one release the holder asking again took the lock before the waiter at the gate")
	}
	select {
	case hfd = <-again:
		t.Fatalf("the holder took the lock while the waiter held it")
	default:
	}
	_ = syscall.Close(wfd)
	hfd = <-again
	if hfd < 0 {
		t.Fatalf("the holder's ask after the waiter = %d; want a lock", hfd)
	}

	// A caller that gives up at the gate holds no gate: with the lock held,
	// a caller with a short wait fails, and the gate is free after it.
	if fd, err := flockFile(path, time.Now().Add(3*time.Millisecond)); err != nil || fd != -1 {
		t.Fatalf("flockFile(held, 3ms) = %d, %v; want -1 (busy)", fd, err)
	}
	g, err := openLockFile(path + ".gate")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tryFlock(path+".gate", g); err != nil || !got {
		t.Fatalf("the gate after a caller gave up: taken %v, %v; want free", got, err)
	}
	_ = syscall.Close(g)
	_ = syscall.Close(hfd)
}
