package rt

import "testing"

// TestOnStopFiresEachHeldHookOnce: three hooks on one task, the first in
// its waiting slot and the others in moreWaits, the second released: the
// stop fires the first and the third once each and never the released
// one, even when the stop's wake reaches them again (as a hook's own
// check after its registration can race the stop's); a hook registered
// after the stop fires at once, once. Mutants (testdata/mutants.json):
// onstop-list-registration-dropped, onstop-release-ignored,
// onstop-fires-twice.
func TestOnStopFiresEachHeldHookOnce(t *testing.T) {
	task := Root("main")
	var fired [4]int
	first := task.OnStop(func() { fired[0]++ })
	release := task.OnStop(func() { fired[1]++ })
	third := task.OnStop(func() { fired[2]++ })
	release()
	task.Interrupt()
	task.wakeWaits()
	after := task.OnStop(func() { fired[3]++ })
	first()
	third()
	after()
	if fired != [4]int{1, 0, 1, 1} {
		t.Fatalf("fires of the slot hook, the released hook, the listed hook and the hook after the stop: %v, want [1 0 1 1]", fired)
	}
}
