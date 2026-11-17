package hostguard

import (
	"flag"
	"strings"
	"testing"

	v1 "ergo.local/prototype/runtime/v1"
)

// TestSyncCallbacksHold is the guard of v1.GoSyncCallbacks: every row has
// a guarded call and passes it, and every guarded call is a row; two
// planted false rows, a function that runs its callback on another
// goroutine and one that keeps it for its next call, are refuted.
//
// Mutants it alone catches: ffi-sync-row-unguarded (a row with no guarded
// call), ffi-sync-guard-goroutine-blind, ffi-sync-guard-one-call, and
// hg-visitall-needs-a-flag (VisitAll's guard takes the process's flags).
func TestSyncCallbacksHold(t *testing.T) {
	calls := syncCalls()
	for target, reason := range v1.GoSyncCallbacks {
		call, ok := calls[target]
		switch {
		case !ok:
			t.Errorf("%s: a row of v1.GoSyncCallbacks (%q) with no guarded call in syncCalls", target, reason)
		case reason == "":
			t.Errorf("%s: a row with no reason", target)
		default:
			if err := syncGuard(target, call); err != nil {
				t.Error(err)
			}
		}
	}
	for target := range calls {
		if v1.GoSyncCallbacks[target] == "" {
			t.Errorf("%s: a guarded call with no row in v1.GoSyncCallbacks", target)
		}
	}
	var kept func()
	for name, c := range map[string]struct {
		call func(p *probe)
		want string
	}{
		"fixture.Async": {func(p *probe) {
			done := make(chan struct{})
			go func() { p.hit(); close(done) }()
			<-done
		}, "a callback ran on another goroutine"},
		"fixture.Keep": {func(p *probe) {
			p.hit()
			if kept != nil {
				kept()
			}
			kept = p.hit
		}, "a callback ran after the call returned"},
	} {
		if err := syncGuard(name, c.call); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("a planted false row %s passes the sync guard: %v, want %q", name, err, c.want)
		}
	}
	// The command line's guards hold in a process that defines no flag,
	// as go run ./scripts/stdlaws is, not only in a test binary, which
	// defines the testing flags (HG-VISITALL).
	saved := flag.CommandLine
	defer func() { flag.CommandLine = saved }()
	for _, target := range []string{"flag.Visit", "flag.VisitAll"} {
		flag.CommandLine = flag.NewFlagSet("noflags", flag.ContinueOnError)
		if err := syncGuard(target, calls[target]); err != nil {
			t.Errorf("with no flag defined: %v", err)
		}
	}
}
