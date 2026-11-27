package lower

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

func TestFactChecksCatchWrongAxioms(t *testing.T) {
	needsBuild(t)

	const prog = `type Flag { b bool }

func IsFlagTrue(f Flag) bool { f.b }

func GoodGives(f Flag) Flag gives IsFlagTrue(it) { Flag{b: true} }

func BadGives(n int) int gives IsPositive(it) { n - 1 }

func IsPositive(n int) bool { n > 0 }

type Store { a int, b int }

func HasKey(s Store, k bool) bool {
	if k {
		s.a > 0
	} else {
		s.b > 0
	}
}

func FreeGood(s mut Store, k bool) keeps HasKey(*s, x) when x != k {
	if k {
		s.a = 0
	} else {
		s.b = 0
	}
}

func FreeWrong(s mut Store, k bool) keeps HasKey(*s, x) when x != k {
	s.a = 0
	s.b = 0
}

type Wallet { balance int } where NonNeg(it)

func NonNeg(w Wallet) bool { w.balance >= 0 }

type BadAmount {}

func NewWallet() Wallet { Wallet{balance: 0} }

func Deposit(w mut Wallet, n int) fails BadAmount {
	if n < 0 || w.balance + n < w.balance {
		return BadAmount
	}
	w.balance = w.balance + n
}

func main() {}
`

	// Check law run parity across all 6 text & IR lowering entry points.
	f, err := syntax.Parse(prog)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	f.Name = "main.ergo"
	pkg, ds := check.Check("main", []*syntax.File{f}, nil)
	if len(ds) != 0 {
		t.Fatalf("unexpected diagnostics: %v", ds)
	}
	u := Unit{
		Files:   []*syntax.File{f},
		Sources: []Source{{Path: "/main.ergo", Text: prog}},
		Package: pkg,
	}
	if err := CheckLawRunParity(u); err != nil {
		t.Fatalf("CheckLawRunParity: %v", err)
	}

	exes := buildAll(t, []*lowered{lowerTestBuild(t, "fact_axioms", prog)}, true)
	if exes == nil {
		return
	}
	stdout, stderr, code := runExeArgs(t, exes["fact_axioms"], "--seed", "3")
	got := verdicts(stdout)
	if code != 1 {
		t.Fatalf("expected non-zero exit when wrong axioms exist; got exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, firstLines(stderr, 12))
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{
		"ok law GoodGivesGivesIsFlagTrue (proved: all 2 cases)",
		"ok law FreeGoodKeepsHasKey (100 cases)",
		"ok law WalletInvariant (100 cases)",
		"FAIL law BadGivesGivesIsPositive",
		"FAIL law FreeWrongKeepsHasKey",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in verdicts:\n%s", want, joined)
		}
	}
}

func TestFactRecordInvariantCatchesFailureExitBreak(t *testing.T) {
	needsBuild(t)

	const badRecProg = `type BadAcc { balance int } where NonNeg(it)

func NonNeg(a BadAcc) bool { a.balance >= 0 }

type Insufficient {}

func NewBadAcc() BadAcc { BadAcc{balance: 5} }

func Withdraw(a mut BadAcc, n int) fails Insufficient {
	a.balance = a.balance - 10
	if a.balance < 0 {
		return Insufficient
	}
}

func main() {}
`
	exes := buildAll(t, []*lowered{lowerTestBuild(t, "bad_inv", badRecProg)}, true)
	if exes == nil {
		return
	}
	stdout, _, code := runExeArgs(t, exes["bad_inv"], "--seed", "5")
	if code != 1 || !strings.Contains(stdout, "FAIL law BadAccInvariant") {
		t.Fatalf("expected FAIL law BadAccInvariant on failure-exit invariant violation; exit=%d stdout:\n%s", code, stdout)
	}
}
