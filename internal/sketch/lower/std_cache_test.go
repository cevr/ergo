package lower

import (
	"testing"

	"ergo.local/prototype/internal/lawledger"
)

// stdCacheLawsProbe restates each law whose ledger runner is
// TestStdCacheLawsRun (STORES SB3): std cache's lookups in flight, time to
// live, capacity, interruption and failure, each as a test of its own name
// (stdLawsTestName), in the dot form a user writes.
const stdCacheLawsProbe = `import cache
import sync
import task
import time

type missing {}

func counting(calls sync.Ref[int], failing sync.Ref[bool], pause duration) func(k int) int fails missing needs Scheduler {
	func(k int) int fails missing needs Scheduler {
		calls.Update(func(n int) int { n + 1 })
		if pause > 0s {
			Scheduler.Sleep(pause)
		}
		if failing.Get() {
			return missing
		}
		k * 2
	}
}

test CacheOneLookupPerKeyInFlight(k int) {
	let m = time.NewManual(0)
	let calls = sync.NewRef[int](0)
	with context { Scheduler: m, time.Clock: m } {
		let c = cache.New[int, int](4, 1h)
		let look = counting(calls, sync.NewRef[bool](false), 1s)
		let first = task.Go() { try c.Get(k, look) }
		for m.Sleepers() == 0 {
		}
		let a = task.Go() { try c.Get(k, look) }
		let b = task.Go() { try c.Get(k, look) }
		let d = task.Go() { try c.Get(k, look) }
		for c.Waiters(k)+calls.Get() < 4 {
		}
		assert c.InFlight() == 1
		m.Advance(1s)
		assert try first.Wait() == k*2
		assert try a.Wait() == k*2
		assert try b.Wait() == k*2
		assert try d.Wait() == k*2
		assert calls.Get() == 1
		assert try c.Get(k, look) == k*2
		assert calls.Get() == 1
	}
}

test CacheExpiresAtTTL(t int, k int) {
	let ttl = duration(int64(1+(t%5+5)%5) * int64(1s))
	let m = time.NewManual(0)
	let calls = sync.NewRef[int](0)
	with context { Scheduler: m, time.Clock: m } {
		let c = cache.New[int, int](4, ttl)
		let look = counting(calls, sync.NewRef[bool](false), 0s)
		assert try c.Get(k, look) == k*2
		assert calls.Get() == 1
		m.Advance(ttl - 1ns)
		assert try c.Get(k, look) == k*2
		assert calls.Get() == 1
		assert c.Peek(k) == Some[int]{Value: k * 2}
		m.Advance(1ns)
		assert c.Peek(k) == None
		assert try c.Get(k, look) == k*2
		assert calls.Get() == 2
	}
}

test CacheNeverOverCapacity(keys []int, n int) {
	let capacity = 1 + (n%4+4)%4
	let m = time.NewManual(0)
	let calls = sync.NewRef[int](0)
	with context { Scheduler: m, time.Clock: m } {
		let c = cache.New[int, int](capacity, 1h)
		let look = counting(calls, sync.NewRef[bool](false), 0s)
		let mut order = []int{}
		let mut misses = 0
		for raw in keys {
			let k = (raw%8 + 8) % 8
			let mut rest = []int{}
			for o in order {
				if o != k {
					rest = rest.Append(o)
				}
			}
			if len(rest) == len(order) {
				misses = misses + 1
			}
			rest = rest.Append(k)
			let from = if len(rest) > capacity { len(rest) - capacity } else { 0 }
			let mut next = []int{}
			for i in from..len(rest) {
				next = next.Append(rest[i])
			}
			order = next
			assert try c.Get(k, look) == k*2
			assert calls.Get() == misses
			assert c.Len() == len(order)
			assert c.Len() <= capacity
			for o in order {
				assert c.Peek(o) == Some[int]{Value: o * 2}
			}
		}
	}
}

test CacheInterruptedWaiterLeavesTheLookup(k int) {
	let m = time.NewManual(0)
	let calls = sync.NewRef[int](0)
	with context { Scheduler: m, time.Clock: m } {
		let c = cache.New[int, int](4, 1h)
		let look = counting(calls, sync.NewRef[bool](false), 1s)
		let first = task.Go() { try c.Get(k, look) }
		for m.Sleepers() == 0 {
		}
		let w = task.Go() { try c.Get(k, look) }
		for c.Waiters(k) == 0 {
		}
		w.Stop()
		assert c.Waiters(k) == 0
		assert c.InFlight() == 1
		m.Advance(1s)
		assert try first.Wait() == k*2
		assert calls.Get() == 1
		assert c.Peek(k) == Some[int]{Value: k * 2}
	}
}

test CacheLeaderStopHandsOver(k int) {
	let m = time.NewManual(0)
	let calls = sync.NewRef[int](0)
	with context { Scheduler: m, time.Clock: m } {
		let c = cache.New[int, int](4, 1h)
		let look = counting(calls, sync.NewRef[bool](false), 1s)
		let first = task.Go() { try c.Get(k, look) }
		for m.Sleepers() == 0 {
		}
		let w = task.Go() { try c.Get(k, look) }
		for c.Waiters(k) == 0 {
		}
		first.Stop()
		for calls.Get() < 2 || m.Sleepers() == 0 {
		}
		m.Advance(1s)
		assert try w.Wait() == k*2
		assert calls.Get() == 2
		assert c.Len() == 1
	}
}

test CacheFailureIsNotCached(k int) {
	let m = time.NewManual(0)
	let calls = sync.NewRef[int](0)
	let failing = sync.NewRef[bool](true)
	with context { Scheduler: m, time.Clock: m } {
		let c = cache.New[int, int](4, 1h)
		let look = counting(calls, failing, 0s)
		let got = c.Get(k, look) catch {
		case missing:
			-1
		}
		assert got == -1
		assert c.Len() == 0
		assert c.InFlight() == 0
		assert c.Peek(k) == None
		failing.Set(false)
		assert try c.Get(k, look) == k*2
		assert calls.Get() == 2
		assert try c.Get(k, look) == k*2
		assert calls.Get() == 2
	}
}

test CacheInvalidateDropsTheFlight(k int) {
	let m = time.NewManual(0)
	let calls = sync.NewRef[int](0)
	with context { Scheduler: m, time.Clock: m } {
		let c = cache.New[int, int](4, 1h)
		let look = counting(calls, sync.NewRef[bool](false), 1s)
		let first = task.Go() { try c.Get(k, look) }
		for m.Sleepers() == 0 {
		}
		c.Invalidate(k)
		assert c.InFlight() == 0
		m.Advance(1s)
		assert try first.Wait() == k*2
		assert c.Len() == 0
		let next = task.Go() { try c.Get(k, look) }
		for m.Sleepers() == 0 {
		}
		m.Advance(1s)
		assert try next.Wait() == k*2
		assert calls.Get() == 2
		assert c.Len() == 1
	}
}
`

// stdCacheLawStatements is the statement of each law the probe restates,
// as the ledger writes it, by ledger key.
var stdCacheLawStatements = map[string]string{
	"cache OneLookupPerKeyInFlight":          `OneLookupPerKeyInFlight(k int) { let m = time.NewManual(0) let calls = sync.NewRef[int](0) with context { Scheduler: m, time.Clock: m } { let c = New[int, int](4, 1h) let look = counting(calls, sync.NewRef[bool](false), 1s) let first = task.Go() { try Get(c, k, look) } for m.Sleepers() == 0 { } let a = task.Go() { try Get(c, k, look) } let b = task.Go() { try Get(c, k, look) } let d = task.Go() { try Get(c, k, look) } for Waiters(c, k)+calls.Get() < 4 { } let shared = InFlight(c) == 1 m.Advance(1s) let got = try first.Wait() == k*2 && try a.Wait() == k*2 && try b.Wait() == k*2 && try d.Wait() == k*2 shared && got && calls.Get() == 1 && try Get(c, k, look) == k*2 && calls.Get() == 1 } }`,
	"cache ExpiresAtTTL":                     `ExpiresAtTTL(t int, k int) { let ttl = duration(int64(1+(t%5+5)%5) * int64(1s)) let m = time.NewManual(0) let calls = sync.NewRef[int](0) with context { Scheduler: m, time.Clock: m } { let c = New[int, int](4, ttl) let look = counting(calls, sync.NewRef[bool](false), 0s) let stored = try Get(c, k, look) == k*2 && calls.Get() == 1 m.Advance(ttl - 1ns) let kept = try Get(c, k, look) == k*2 && calls.Get() == 1 && Peek(c, k) == Some[int]{Value: k * 2} m.Advance(1ns) let gone = Peek(c, k) == None stored && kept && gone && try Get(c, k, look) == k*2 && calls.Get() == 2 } }`,
	"cache NeverOverCapacity":                `NeverOverCapacity(keys []int, n int) { let capacity = 1 + (n%4+4)%4 let m = time.NewManual(0) let calls = sync.NewRef[int](0) with context { Scheduler: m, time.Clock: m } { let c = New[int, int](capacity, 1h) let look = counting(calls, sync.NewRef[bool](false), 0s) let mut order = []int{} let mut misses = 0 let mut ok = true for raw in keys { let k = (raw%8 + 8) % 8 let mut rest = []int{} for o in order { if o != k { rest = rest.Append(o) } } if len(rest) == len(order) { misses = misses + 1 } rest = rest.Append(k) let from = if len(rest) > capacity { len(rest) - capacity } else { 0 } let mut next = []int{} for i in from..len(rest) { next = next.Append(rest[i]) } order = next ok = ok && try Get(c, k, look) == k*2 && calls.Get() == misses ok = ok && Len(c) == len(order) && Len(c) <= capacity for o in order { ok = ok && Peek(c, o) == Some[int]{Value: o * 2} } } ok } }`,
	"cache InterruptedWaiterLeavesTheLookup": `InterruptedWaiterLeavesTheLookup(k int) { let m = time.NewManual(0) let calls = sync.NewRef[int](0) with context { Scheduler: m, time.Clock: m } { let c = New[int, int](4, 1h) let look = counting(calls, sync.NewRef[bool](false), 1s) let first = task.Go() { try Get(c, k, look) } for m.Sleepers() == 0 { } let w = task.Go() { try Get(c, k, look) } for Waiters(c, k) == 0 { } w.Stop() let left = Waiters(c, k) == 0 && InFlight(c) == 1 m.Advance(1s) left && try first.Wait() == k*2 && calls.Get() == 1 && Peek(c, k) == Some[int]{Value: k * 2} } }`,
	"cache LeaderStopHandsOver":              `LeaderStopHandsOver(k int) { let m = time.NewManual(0) let calls = sync.NewRef[int](0) with context { Scheduler: m, time.Clock: m } { let c = New[int, int](4, 1h) let look = counting(calls, sync.NewRef[bool](false), 1s) let first = task.Go() { try Get(c, k, look) } for m.Sleepers() == 0 { } let w = task.Go() { try Get(c, k, look) } for Waiters(c, k) == 0 { } first.Stop() for calls.Get() < 2 || m.Sleepers() == 0 { } m.Advance(1s) try w.Wait() == k*2 && calls.Get() == 2 && Len(c) == 1 } }`,
	"cache FailureIsNotCached":               `FailureIsNotCached(k int) { let m = time.NewManual(0) let calls = sync.NewRef[int](0) let failing = sync.NewRef[bool](true) with context { Scheduler: m, time.Clock: m } { let c = New[int, int](4, 1h) let look = counting(calls, failing, 0s) let got = Get(c, k, look) catch { case missing: -1 } let none = got == -1 && Len(c) == 0 && InFlight(c) == 0 && Peek(c, k) == None failing.Set(false) none && try Get(c, k, look) == k*2 && calls.Get() == 2 && try Get(c, k, look) == k*2 && calls.Get() == 2 } }`,
	"cache InvalidateDropsTheFlight":         `InvalidateDropsTheFlight(k int) { let m = time.NewManual(0) let calls = sync.NewRef[int](0) with context { Scheduler: m, time.Clock: m } { let c = New[int, int](4, 1h) let look = counting(calls, sync.NewRef[bool](false), 1s) let first = task.Go() { try Get(c, k, look) } for m.Sleepers() == 0 { } Invalidate(c, k) let dropped = InFlight(c) == 0 m.Advance(1s) let gave = try first.Wait() == k*2 && Len(c) == 0 let next = task.Go() { try Get(c, k, look) } for m.Sleepers() == 0 { } m.Advance(1s) dropped && gave && try next.Wait() == k*2 && calls.Get() == 2 && Len(c) == 1 } }`,
}

// TestStdCacheLawsRun runs the probe's tests with --seed 1; lawledger.Run
// holds that the probe restates exactly the ledger's laws whose runner is
// this test, each with the row's statement, and that each passed. The
// sb3-* mutants of the std ledger are its kills.
//
// It builds Go because the laws run in the built test binary (ergo test),
// the only place a law runs.
func TestStdCacheLawsRun(t *testing.T) {
	needsBuild(t)
	if laws := lawProbe(t, "stdcache", stdCacheLawsProbe, stdCacheLawStatements); laws != nil {
		lawledger.Run(t, laws)
	}
}
