package lower

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const deferredExploreSource = `import option
import sync
import task

law DeferredWaitersWake() {
	let a = 7
	let d = sync.NewDeferred[int]()
	let early = task.Go() {
		let before = sync.Peek(d)
		(before, sync.Wait(d))
	}
	let late = task.Go() { sync.Wait(d) }
	let stopped = task.Go() { sync.Wait(d) }
	stopped.Stop()
	let completer = task.Go() { sync.Complete(d, a) }
	let first = completer.Wait()
	let (before, seen) = early.Wait()
	let ok = first && (before == option.None || before == option.Some[int]{Value: a}) && seen == a && late.Wait() == a && !sync.Complete(d, a+1) && sync.Peek(d) == option.Some[int]{Value: a}
	always ok
	ok
}
`

// TestDeferredWaitersExplored searches the schedules of two waiters, a
// waiter stopped while it waits and one completer of a std sync.Deferred:
// under every schedule of one preemption each waiter that is not stopped
// gets the value, the stop leaves the Deferred as it was, and a waiter
// parked before the Complete is woken (mutant deferred-complete-skips-open,
// which Go's scheduler alone shows only when a waiter happens to park
// first).
//
// It builds Go because the subject is the schedules of tasks parked in a
// Deferred's wait, which only the explored test binary searches.
func TestDeferredWaitersExplored(t *testing.T) {
	needsBuild(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "deferred.ergo"), []byte(deferredExploreSource), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"test", "--run", "DeferredWaitersWake", "--explore", "dfs", "--preempt", "1", dir}
	cmd := exec.Command(ergoCLI(t), args...)
	cmd.Dir = t.TempDir()
	got, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(got), "ok law DeferredWaitersWake") {
		t.Errorf("ergo %s: %v\n%s", strings.Join(args, " "), err, firstLines(string(got), 30))
	}
}
