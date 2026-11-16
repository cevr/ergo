package lower

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/lawledger"
)

// stdRatelimitLawsProbe restates each law whose ledger runner is
// TestStdRatelimitLawsRun (STORES SB4): the laws of the operation type
// ratelimit.Store, run on the provider ratelimit/memory (as a program
// checks a provider of its own against the contract), and memory's law
// that two limiters over one store share a key's tokens.
const stdRatelimitLawsProbe = `import ratelimit
import ratelimit/memory
import time

func limiter(store ratelimit.Store, window bool, size int) ratelimit.Limiter {
	if window {
		return ratelimit.NewWindow(store, ratelimit.Window{Limit: size, Size: 3s})
	}
	ratelimit.NewBucket(store, ratelimit.Bucket{Capacity: size, Refill: 700ms})
}

func neverOverdraws(s ratelimit.Store, c int, gaps []int) bool {
	let b = ratelimit.Bucket{Capacity: 1 + (c%4+4)%4, Refill: 1s}
	let start = time.Unix(1000, 0)
	let mut now = start
	let mut taken = 0
	let mut ok = true
	for g in gaps {
		now = now.Add(duration(int64((g%1500+1500)%1500) * int64(1ms)))
		let _ = s.TakeBucket("k", 1, b, now) catch {
		case ratelimit.Limited:
			continue
		case ratelimit.Unavailable:
			return true
		}
		taken = taken + 1
		ok = ok && taken <= b.Capacity+time.Count(now.Sub(start), b.Refill)
	}
	ok
}

func retryAfterIsExact(s ratelimit.Store, c int, n int, wait int) bool {
	let b = ratelimit.Bucket{Capacity: 1 + (c%4+4)%4, Refill: 700ms}
	let want = 1 + (n%b.Capacity+b.Capacity)%b.Capacity
	let mut now = time.Unix(1000, 0)
	for _ in 0..b.Capacity {
		let _ = s.TakeBucket("k", 1, b, now) catch {
		case ratelimit.Limited, ratelimit.Unavailable:
			return true
		}
	}
	now = now.Add(duration(int64((wait%900+900)%900) * int64(1ms)))
	let mut r = 0s
	let mut refused = false
	s.TakeBucket("k", want, b, now) catch {
	case ratelimit.Limited as l:
		r = l.RetryAfter
		refused = true
	case ratelimit.Unavailable:
		return true
	}
	if !refused {
		return true
	}
	let early = s.TakeBucket("k", want, b, now.Add(r - 1ns)) catch {
	case ratelimit.Limited:
		-1
	case ratelimit.Unavailable:
		return true
	}
	let later = s.TakeBucket("k", want, b, now.Add(r)) catch {
	case ratelimit.Limited, ratelimit.Unavailable:
		-1
	}
	r > 0s && early < 0 && later >= 0
}

func windowRetryIsItsEnd(s ratelimit.Store, c int, n int, wait int) bool {
	let w = ratelimit.Window{Limit: 1 + (c%4+4)%4, Size: 3s}
	let want = 1 + (n%w.Limit+w.Limit)%w.Limit
	let start = time.Unix(1000, 0)
	for _ in 0..w.Limit {
		let _ = s.TakeWindow("k", 1, w, start) catch {
		case ratelimit.Limited, ratelimit.Unavailable:
			return true
		}
	}
	let now = start.Add(duration(int64((wait%3000+3000)%3000) * int64(1ms)))
	let mut r = 0s
	s.TakeWindow("k", want, w, now) catch {
	case ratelimit.Limited as l:
		r = l.RetryAfter
	case ratelimit.Unavailable:
		return true
	}
	let early = s.TakeWindow("k", want, w, now.Add(r - 1ns)) catch {
	case ratelimit.Limited:
		-1
	case ratelimit.Unavailable:
		return true
	}
	let later = s.TakeWindow("k", want, w, now.Add(r)) catch {
	case ratelimit.Limited, ratelimit.Unavailable:
		-1
	}
	now.Add(r).Equal(start.Add(w.Size)) && early < 0 && later == w.Limit - want
}

func refillIsLinear(s ratelimit.Store, c int, k int) bool {
	let b = ratelimit.Bucket{Capacity: 1 + (c%4+4)%4, Refill: 250ms}
	let periods = (k%7 + 7) % 7
	let start = time.Unix(1000, 0)
	for _ in 0..b.Capacity {
		let _ = s.TakeBucket("k", 1, b, start) catch {
		case ratelimit.Limited, ratelimit.Unavailable:
			return true
		}
	}
	let at = start.Add(time.Times(b.Refill, periods))
	let mut got = 0
	for _ in 0..b.Capacity + 1 {
		s.TakeBucket("k", 1, b, at) catch {
		case ratelimit.Limited:
			break
		case ratelimit.Unavailable:
			return true
		}
		got = got + 1
	}
	got == if periods < b.Capacity { periods } else { b.Capacity }
}

test RatelimitStoreNeverOverdraws(c int, gaps []int) {
	assert neverOverdraws(memory.New(), c, gaps)
}

test RatelimitStoreRetryAfterIsExact(c int, n int, wait int) {
	assert retryAfterIsExact(memory.New(), c, n, wait)
}

test RatelimitStoreWindowRetryIsItsEnd(c int, n int, wait int) {
	assert windowRetryIsItsEnd(memory.New(), c, n, wait)
}

test RatelimitStoreRefillIsLinear(c int, k int) {
	assert refillIsLinear(memory.New(), c, k)
}

test MemoryTwoLimitersOneStoreShare(c int, picks []bool, window bool) {
	let size = 1 + (c%4+4)%4
	let store = memory.New()
	let m = time.NewManual(1000)
	with context { time.Clock: m } {
		let a = limiter(store, window, size)
		let b = limiter(store, window, size)
		let mut granted = 0
		for pick in picks {
			let l = if pick { a } else { b }
			let _ = l.Take("k", 1) catch {
			case ratelimit.Limited:
				continue
			case ratelimit.Unavailable:
				assert false
				continue
			}
			granted = granted + 1
		}
		let left = b.Take("other", 1) catch {
		case ratelimit.Limited, ratelimit.Unavailable:
			-1
		}
		let want = if len(picks) < size { len(picks) } else { size }
		assert granted == want
		assert left == size-1
	}
}
`

// stdRatelimitLawStatements is the statement of each law the probe
// restates, as the ledger writes it, by ledger key.
var stdRatelimitLawStatements = map[string]string{
	"ratelimit Store.NeverOverdraws":            `NeverOverdraws(c int, gaps []int) { let b = Bucket{Capacity: 1 + (c%4+4)%4, Refill: 1s} let start = time.Unix(1000, 0) let mut now = start let mut taken = 0 let mut ok = true for g in gaps { now = now.Add(duration(int64((g%1500+1500)%1500) * int64(1ms))) let _ = TakeBucket("k", 1, b, now) catch { case Limited: continue case Unavailable: return true } taken = taken + 1 ok = ok && taken <= b.Capacity+time.Count(now.Sub(start), b.Refill) } ok }`,
	"ratelimit Store.RetryAfterIsExact":         `RetryAfterIsExact(c int, n int, wait int) { let b = Bucket{Capacity: 1 + (c%4+4)%4, Refill: 700ms} let want = 1 + (n%b.Capacity+b.Capacity)%b.Capacity let mut now = time.Unix(1000, 0) for _ in 0..b.Capacity { let _ = TakeBucket("k", 1, b, now) catch { case Limited, Unavailable: return true } } now = now.Add(duration(int64((wait%900+900)%900) * int64(1ms))) let mut r = 0s let mut refused = false TakeBucket("k", want, b, now) catch { case Limited as l: r = l.RetryAfter refused = true case Unavailable: return true } if !refused { return true } let early = TakeBucket("k", want, b, now.Add(r - 1ns)) catch { case Limited: -1 case Unavailable: return true } let later = TakeBucket("k", want, b, now.Add(r)) catch { case Limited, Unavailable: -1 } r > 0s && early < 0 && later >= 0 }`,
	"ratelimit Store.WindowRetryIsItsEnd":       `WindowRetryIsItsEnd(c int, n int, wait int) { let w = Window{Limit: 1 + (c%4+4)%4, Size: 3s} let want = 1 + (n%w.Limit+w.Limit)%w.Limit let start = time.Unix(1000, 0) for _ in 0..w.Limit { let _ = TakeWindow("k", 1, w, start) catch { case Limited, Unavailable: return true } } let now = start.Add(duration(int64((wait%3000+3000)%3000) * int64(1ms))) let mut r = 0s TakeWindow("k", want, w, now) catch { case Limited as l: r = l.RetryAfter case Unavailable: return true } let early = TakeWindow("k", want, w, now.Add(r - 1ns)) catch { case Limited: -1 case Unavailable: return true } let later = TakeWindow("k", want, w, now.Add(r)) catch { case Limited, Unavailable: -1 } now.Add(r).Equal(start.Add(w.Size)) && early < 0 && later == w.Limit - want }`,
	"ratelimit Store.RefillIsLinear":            `RefillIsLinear(c int, k int) { let b = Bucket{Capacity: 1 + (c%4+4)%4, Refill: 250ms} let periods = (k%7 + 7) % 7 let start = time.Unix(1000, 0) for _ in 0..b.Capacity { let _ = TakeBucket("k", 1, b, start) catch { case Limited, Unavailable: return true } } let at = start.Add(time.Times(b.Refill, periods)) let mut got = 0 for _ in 0..b.Capacity + 1 { TakeBucket("k", 1, b, at) catch { case Limited: break case Unavailable: return true } got = got + 1 } got == if periods < b.Capacity { periods } else { b.Capacity } }`,
	"ratelimit/memory TwoLimitersOneStoreShare": `TwoLimitersOneStoreShare(c int, picks []bool, window bool) { let size = 1 + (c%4+4)%4 let store = New() let m = time.NewManual(1000) with context { time.Clock: m } { let a = limiter(store, window, size) let b = limiter(store, window, size) let mut granted = 0 for pick in picks { let l = if pick { a } else { b } let _ = l.Take("k", 1) catch { case ratelimit.Limited: continue case ratelimit.Unavailable: return false } granted = granted + 1 } let left = b.Take("other", 1) catch { case ratelimit.Limited, ratelimit.Unavailable: -1 } let want = if len(picks) < size { len(picks) } else { size } granted == want && left == size-1 } }`,
}

// stdRatelimitTestName is the probe's test of a ledger key: the last
// element of the package path, capitalized, then the law without its dot
// ("ratelimit/memory TwoLimitersOneStoreShare" is
// MemoryTwoLimitersOneStoreShare).
func stdRatelimitTestName(key string) string {
	pkg, law, _ := strings.Cut(key, " ")
	return stdLawsTestName(pkg[strings.LastIndex(pkg, "/")+1:], law)
}

// TestStdRatelimitLawsRun runs the probe's tests with --seed 1;
// lawledger.Run holds that the probe restates exactly the ledger's laws
// whose runner is this test, each with the row's statement, and that each
// passed. The sb4-* mutants of the std ledger are its kills.
//
// It builds Go because the laws run in the built test binary (ergo test),
// the only place a law runs.
func TestStdRatelimitLawsRun(t *testing.T) {
	needsBuild(t)
	stdout, stderr, code := runExeArgs(t, tableExe(t, "stdratelimit"), "--seed", "1")
	if code != 0 {
		t.Errorf("the ratelimit law tests failed: exit %d\n%s\n%s", code, stdout, firstLines(stderr, 20))
	}
	lawledger.Run(t, lawsPassed(t, stdRatelimitLawStatements, stdRatelimitTestName, stdRatelimitLawsProbe, stdout))
}
