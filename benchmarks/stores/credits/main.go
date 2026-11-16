// Command credits is the hand Go control of examples/credits
// (benchmarks/stores/README.md): the same command line, the same script
// and bench workloads and the same output, over a ledger written as a Go
// programmer writes one (model.go). scripts/opcount builds it from this
// folder's non-test files alone, as a module with no dependencies, and
// measures it beside the Ergo program (examples/credits/workload).
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const usage = "usage: credits < SCRIPT (apply, read, hand and rehand lines) | credits bench N"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is the program: its exit status for args and stdin.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "bench" {
		n, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		fmt.Fprintln(stdout, bench(n))
		return 0
	}
	if len(args) != 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	text, err := io.ReadAll(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "credits: %v\n", err)
		return 1
	}
	var lines []func(*Ledger) string
	for i, raw := range strings.Split(string(text), "\n") {
		code, _, _ := strings.Cut(raw, "#")
		w := strings.Fields(code)
		if len(w) == 0 {
			continue
		}
		l := lineOf(w)
		if l == nil {
			fmt.Fprintf(stderr, "credits: line %d: %s is not a command\n", i+1, strings.TrimSpace(raw))
			return 2
		}
		lines = append(lines, l)
	}
	ledger := NewLedger()
	for _, l := range lines {
		fmt.Fprintln(stdout, l(ledger))
	}
	return 0
}

// names are the accounts bench spreads its commands over.
var names = []string{"account-1", "account-2", "account-3", "account-4"}

// bench applies n commands, each under a key of its own: the i-th grants
// 10 to an account, spends 3 of one or transfers 2 to the next, by i.
func bench(n int) string {
	l := NewLedger()
	refused := 0
	seq := int64(0)
	for i := 0; i < n; i++ {
		a := names[i%4]
		var c Command
		switch i % 3 {
		case 0:
			c = Command{Kind: Grant, Account: a, Amount: 10}
		case 1:
			c = Command{Kind: Spend, Account: a, Amount: 3}
		default:
			c = Command{Kind: Transfer, Account: a, To: names[(i+1)%4], Amount: 2}
		}
		r, why, _ := l.Apply("k"+strconv.Itoa(i), c)
		if why != Accepted {
			refused++
			continue
		}
		seq = r.Seq
	}
	balances := make([]string, 0, len(names))
	for _, a := range names {
		acct, _ := l.Read(a)
		balances = append(balances, strconv.FormatInt(acct.Balance, 10))
	}
	return fmt.Sprintf("applied %d: seq %d, refused %d, balances %s", n, seq, refused, strings.Join(balances, " "))
}

// amountOf is the whole number text spells.
func amountOf(text string) (int64, bool) {
	n, err := strconv.Atoi(text)
	return int64(n), err == nil
}

// lineOf is the command the words w spell, as the answer it prints, or nil.
func lineOf(w []string) func(*Ledger) string {
	switch {
	case len(w) == 5 && w[0] == "apply":
		n, ok := amountOf(w[4])
		if !ok {
			return nil
		}
		switch w[2] {
		case "grant":
			return applyLine(w[1], Command{Kind: Grant, Account: w[3], Amount: n})
		case "spend":
			return applyLine(w[1], Command{Kind: Spend, Account: w[3], Amount: n})
		}
	case len(w) == 6 && w[0] == "apply":
		n, ok := amountOf(w[5])
		if ok && w[2] == "transfer" {
			return applyLine(w[1], Command{Kind: Transfer, Account: w[3], To: w[4], Amount: n})
		}
	case len(w) == 2 && w[0] == "read":
		return func(l *Ledger) string {
			a, ok := l.Read(w[1])
			if !ok {
				return "read " + w[1] + ": missing"
			}
			return "read " + accountText(a)
		}
	case len(w) == 4 && w[0] == "hand":
		v, ok := amountOf(w[2])
		if !ok {
			return nil
		}
		return func(l *Ledger) string {
			a, why := l.Hand(w[1], v, w[3])
			switch why {
			case Stale:
				return fmt.Sprintf("hand %s from %d: refused: stale, the version is %d", w[1], v, a.Version)
			case Missing:
				return "hand " + w[1] + ": missing"
			}
			return "hand " + accountText(a)
		}
	case len(w) == 3 && w[0] == "rehand":
		return func(l *Ledger) string {
			a, why := l.Rehand(w[1], func(Account) string { return w[2] })
			if why == Missing {
				return "rehand " + w[1] + ": missing"
			}
			return "rehand " + accountText(a)
		}
	}
	return nil
}

// applyLine is an apply of c under key, as the answer it prints.
func applyLine(key string, c Command) func(*Ledger) string {
	return func(l *Ledger) string {
		r, why, account := l.Apply(key, c)
		switch why {
		case Conflict:
			return fmt.Sprintf("apply %s: refused: %s was applied to another command", key, key)
		case Insufficient:
			return fmt.Sprintf("apply %s: refused: %s holds %d", key, account, r.Balance)
		case BadAmount:
			return fmt.Sprintf("apply %s: refused: the amount %d is not above 0", key, c.Amount)
		}
		return fmt.Sprintf("apply %s: seq %d, balance %d", key, r.Seq, r.Balance)
	}
}

// accountText is a, as a line shows it.
func accountText(a Account) string {
	holder := a.Holder
	if holder == "" {
		holder = "nobody"
	}
	return fmt.Sprintf("%s balance %d, version %d, held by %s", a.Name, a.Balance, a.Version, holder)
}
