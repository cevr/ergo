package main

import (
	"sync"
	"time"
)

// The lease and the fenced ledger as a Go programmer writes them by hand:
// a mutex and a map each, written in place. They keep examples/coord's
// contracts (lease.Leases, ledger.Ledger): a lease is free once its grant
// expires; a grant's token is one more than the last; renew and release
// need the very grant the lease holds; the ledger refuses a fence older
// than the newest it took, or as old but of another owner. Time is a
// parameter, as in the example: a provider reads no clock.

// Grant is a held lease.
type Grant struct {
	Name  string
	Owner string
	Token int64
	Until time.Time
}

type slot struct {
	taken bool
	grant Grant // when taken
	last  int64 // when free: the last token given
}

// Leases is the lease table in memory.
type Leases struct {
	mu    sync.Mutex
	slots map[string]slot
}

// NewLeases is a table with no lease.
func NewLeases() *Leases { return &Leases{slots: map[string]slot{}} }

// live is name's slot at now: an expired grant is free.
func (l *Leases) live(name string, now time.Time) slot {
	s := l.slots[name]
	if s.taken && !now.Before(s.grant.Until) {
		return slot{last: s.grant.Token}
	}
	return s
}

// Acquire grants name to owner for ttl from now. When another grant holds
// it, ok is false and held is that grant.
func (l *Leases) Acquire(name, owner string, ttl time.Duration, now time.Time) (g Grant, held Grant, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.live(name, now)
	if s.taken {
		return Grant{}, s.grant, false
	}
	g = Grant{Name: name, Owner: owner, Token: s.last + 1, Until: now.Add(ttl)}
	l.slots[name] = slot{taken: true, grant: g}
	return g, Grant{}, true
}

// Renew extends g to ttl from now; ok is false when the lease is lost.
func (l *Leases) Renew(g Grant, ttl time.Duration, now time.Time) (Grant, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.live(g.Name, now)
	if !s.taken || s.grant != g {
		return Grant{}, false
	}
	s.grant.Until = now.Add(ttl)
	l.slots[g.Name] = s
	return s.grant, true
}

// Release frees the lease g holds; it is false when the lease is lost.
func (l *Leases) Release(g Grant, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.live(g.Name, now)
	if !s.taken || s.grant != g {
		return false
	}
	l.slots[g.Name] = slot{last: g.Token}
	return true
}

// Fence is a writer's grant, as the ledger sees it.
type Fence struct {
	Owner string
	Token int64
}

// Ledger is the fenced ledger in memory.
type Ledger struct {
	mu       sync.Mutex
	seen     Fence
	balances map[string]int64
}

// NewLedger is a ledger with no balance.
func NewLedger() *Ledger { return &Ledger{balances: map[string]int64{}} }

// Credit adds amount to account under fence and is the balance; when the
// fence is older than the newest the ledger took, ok is false and seen is
// that fence.
func (l *Ledger) Credit(account string, amount int64, fence Fence) (balance int64, seen Fence, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if fence.Token < l.seen.Token || (fence.Token == l.seen.Token && fence.Owner != l.seen.Owner) {
		return 0, l.seen, false
	}
	l.seen = fence
	l.balances[account] += amount
	return l.balances[account], Fence{}, true
}

// Balance is account's balance.
func (l *Ledger) Balance(account string) int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.balances[account]
}
