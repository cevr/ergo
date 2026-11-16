// Command coord is the hand Go control of examples/coord
// (benchmarks/stores/README.md): the same command line, the same run and
// bench workloads and the same output, over a lease and a ledger written
// as a Go programmer writes them (model.go). scripts/opcount builds it
// from this folder's non-test files alone, as a module with no
// dependencies, and measures it beside the Ergo program
// (examples/coord/workload).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

const (
	name    = "ledger"
	account = "account-1"
	usage   = "usage: coord run [flags]; coord run -h lists the flags"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// config is the command line, read.
type config struct {
	workers, turns, writes, pause int
	tick, ttl                     time.Duration
}

// run is the program: its exit status for args.
func run(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "bench" {
		n, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintln(stderr, "usage: coord bench N")
			return 2
		}
		fmt.Fprintln(stdout, bench(n))
		return 0
	}
	if len(args) == 0 || args[0] != "run" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("coord run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workers := fs.Int("workers", 3, "how many workers share the lease")
	turns := fs.Int("turns", 12, "how many turns the workers take, one at a time")
	tickMs := fs.Int("tick-ms", 100, "the `ms` of the clock between two turns")
	ttlMs := fs.Int("ttl-ms", 500, "the `ms` a grant or a renew holds the lease")
	writes := fs.Int("writes", 2, "how many credits a worker writes before it releases the lease")
	pause := fs.Int("pause", 2, "how many of its turns the first worker pauses after its first acquire")
	if err := fs.Parse(args[1:]); err != nil {
		out, status := stderr, 2
		if errors.Is(err, flag.ErrHelp) {
			out, status = stdout, 0
		} else {
			fmt.Fprintln(stderr, err)
		}
		fmt.Fprintln(out, "Usage of coord run:")
		fmt.Fprintln(out, "coord run: workers share one lease and write a fenced ledger, on a virtual clock.")
		fs.SetOutput(out)
		fs.PrintDefaults()
		return status
	}
	if *workers < 1 || *turns < 0 || *tickMs < 1 || *ttlMs < 1 || *writes < 1 || *pause < 0 {
		fmt.Fprintln(stderr, "coord: -workers, -tick-ms, -ttl-ms and -writes are at least 1; -turns and -pause are not negative")
		return 2
	}
	c := config{workers: *workers, turns: *turns, writes: *writes, pause: *pause, tick: ms(*tickMs), ttl: ms(*ttlMs)}
	for _, l := range play(c) {
		fmt.Fprintln(stdout, l)
	}
	return 0
}

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

// start is the time a run starts at: Unix 0.
var start = time.Unix(0, 0)

// at is t as milliseconds since the start.
func at(t time.Time) string { return strconv.FormatInt(t.Sub(start).Milliseconds(), 10) + "ms" }

// worker is one worker between its turns.
type worker struct {
	holding     bool
	grant       Grant
	wrote, wait int
}

// play is c's turns, the clock moving c.tick after each, as lines.
func play(c config) []string {
	leases, ledger := NewLeases(), NewLedger()
	now := start
	workers := make([]worker, c.workers)
	var lines []string
	refused := 0
	for k := 0; k < c.turns; k++ {
		i := k % c.workers
		who := "w" + strconv.Itoa(i+1)
		w := &workers[i]
		var line string
		switch {
		case !w.holding:
			g, held, ok := leases.Acquire(name, who, c.ttl, now)
			if !ok {
				line = fmt.Sprintf("%s waits: %s holds %s until %s", who, held.Owner, name, at(held.Until))
				break
			}
			pause := 0
			if i == 0 && g.Token == 1 {
				pause = c.pause
			}
			*w = worker{holding: true, grant: g, wait: pause}
			line = fmt.Sprintf("%s acquires %s: token %d until %s", who, name, g.Token, at(g.Until))
		case w.wait > 0:
			w.wait--
			line = who + " is paused"
		default:
			g := w.grant
			balance, seen, ok := ledger.Credit(account, 10, Fence{Owner: g.Owner, Token: g.Token})
			if !ok {
				refused++
				line = fmt.Sprintf("%s credit refused: token %d is older than token %d of %s", who, g.Token, seen.Token, seen.Owner)
				if leases.Release(g, now) {
					line += "; it releases " + name
				} else {
					line += "; its release is refused: lease lost"
				}
				*w = worker{}
				break
			}
			line = fmt.Sprintf("%s credits 10 to %s with token %d: balance %d", who, account, g.Token, balance)
			if w.wrote+1 >= c.writes {
				if leases.Release(g, now) {
					line += "; it releases " + name
				} else {
					line += "; its release is refused: lease lost"
				}
				*w = worker{}
				break
			}
			r, ok := leases.Renew(g, c.ttl, now)
			if !ok {
				line += "; its renew is refused: lease lost"
				*w = worker{}
				break
			}
			line += "; it renews until " + at(r.Until)
			*w = worker{holding: true, grant: r, wrote: w.wrote + 1}
		}
		lines = append(lines, at(now)+" "+line)
		now = now.Add(c.tick)
	}
	lines = append(lines, fmt.Sprintf("ledger: %s %d", account, ledger.Balance(account)))
	return append(lines, fmt.Sprintf("refused stale credits: %d", refused))
}

// owners are the workers bench takes turns between.
var owners = []string{"w1", "w2", "w3"}

// bench is n turns of one worker at a time, all at one instant: it
// acquires the lease, credits 1 under its fence and releases the lease.
func bench(n int) string {
	leases, ledger := NewLeases(), NewLedger()
	now := start
	last := int64(0)
	refused := 0
	for i := 0; i < n; i++ {
		g, _, ok := leases.Acquire(name, owners[i%3], 500*time.Millisecond, now)
		if !ok {
			refused++
			continue
		}
		if _, _, ok := ledger.Credit(account, 1, Fence{Owner: g.Owner, Token: g.Token}); !ok {
			refused++
		}
		if !leases.Release(g, now) {
			refused++
		}
		last = g.Token
	}
	return fmt.Sprintf("turns %d: last token %d, refused %d, %s %d", n, last, refused, account, ledger.Balance(account))
}
