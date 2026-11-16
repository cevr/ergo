package main

import "sync"

// The ledger as a Go programmer writes it by hand: one mutex over two maps
// and a sequence number, written in place. It keeps examples/credits'
// contract (credits.Accounts): a key is applied at most once, a replay of
// its command returns the first receipt, another command under it is a
// conflict, a refused command keeps nothing, every change bumps the
// account's version, and Hand is a compare-and-swap on the version.

// Kind is a command's kind.
type Kind int

const (
	Grant Kind = iota
	Spend
	Transfer
)

// Command is one ledger command. Grant and Spend use Account; Transfer
// uses Account as its source and To as its target.
type Command struct {
	Kind    Kind
	Account string
	To      string
	Amount  int64
}

// Receipt is the answer to an applied command.
type Receipt struct {
	Key     string
	Seq     int64
	Balance int64
}

// Account is one account.
type Account struct {
	Name    string
	Balance int64
	Version int64
	Holder  string
}

// Refusal is why Apply or Hand refused, or Accepted.
type Refusal int

const (
	Accepted Refusal = iota
	Conflict
	Insufficient
	BadAmount
	Missing
	Stale
)

type applied struct {
	command Command
	receipt Receipt
}

// Ledger is the ledger in memory.
type Ledger struct {
	mu       sync.Mutex
	accounts map[string]Account
	applied  map[string]applied
	seq      int64
}

// NewLedger is an empty ledger.
func NewLedger() *Ledger {
	return &Ledger{accounts: map[string]Account{}, applied: map[string]applied{}}
}

// credit adds amount to name's account and bumps its version.
func (l *Ledger) credit(name string, amount int64) {
	a, ok := l.accounts[name]
	if !ok {
		a = Account{Name: name}
	}
	a.Balance += amount
	a.Version++
	l.accounts[name] = a
}

// Apply applies c under key once. On Insufficient, the Receipt's Balance
// is what the account holds; on BadAmount, the Receipt is empty.
func (l *Ledger) Apply(key string, c Command) (Receipt, Refusal, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if a, ok := l.applied[key]; ok {
		if a.command == c {
			return a.receipt, Accepted, ""
		}
		return Receipt{}, Conflict, ""
	}
	if c.Amount <= 0 {
		return Receipt{}, BadAmount, ""
	}
	switch c.Kind {
	case Grant:
		l.credit(c.Account, c.Amount)
	case Spend, Transfer:
		have := l.accounts[c.Account].Balance
		if have < c.Amount {
			return Receipt{Balance: have}, Insufficient, c.Account
		}
		l.credit(c.Account, -c.Amount)
		if c.Kind == Transfer {
			l.credit(c.To, c.Amount)
		}
	}
	l.seq++
	r := Receipt{Key: key, Seq: l.seq, Balance: l.accounts[c.Account].Balance}
	l.applied[key] = applied{command: c, receipt: r}
	return r, Accepted, ""
}

// Read is the account named name.
func (l *Ledger) Read(name string) (Account, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.accounts[name]
	return a, ok
}

// Hand gives name's account to to when its version is from. On Stale, the
// Account's Version is the current one.
func (l *Ledger) Hand(name string, from int64, to string) (Account, Refusal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.accounts[name]
	if !ok {
		return Account{}, Missing
	}
	if a.Version != from {
		return Account{Version: a.Version}, Stale
	}
	a.Version++
	a.Holder = to
	l.accounts[name] = a
	return a, Accepted
}

// Rehand reads name's account, lets decide pick its holder and hands it,
// reading again after each Stale.
func (l *Ledger) Rehand(name string, decide func(Account) string) (Account, Refusal) {
	a, ok := l.Read(name)
	if !ok {
		return Account{}, Missing
	}
	for {
		h, why := l.Hand(name, a.Version, decide(a))
		if why != Stale {
			return h, why
		}
		if a, ok = l.Read(name); !ok {
			return Account{}, Missing
		}
	}
}
