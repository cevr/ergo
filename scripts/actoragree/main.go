// Command actoragree holds the native runtime's actors
// (compiler/nativert/actor.c) to the Go route on seeded actor scripts, with
// no lowering between them (NB-5A r4), and on a second set of families
// (two.go: the actor surface, supervision, a supervisor and children; NB-5A
// r5, r6), and checks the native runner's traces of what the Go route has
// no counterpart for against models/supervise (conform.go; NB-5A r6).
//
// A script has 1 to 5 actors, each of one mode: one that finishes after
// exactly the K messages it is sent; one that runs until a stop or a link
// ends it; one that fails at a message the driver sends after the others.
// 1 to 4 senders send their messages (s*1000+q, the q-th of sender s) at
// once; some stop-mode actors are linked to a failing one; monitors are
// set before the sends and after the ends, and report to a watcher actor.
// The driver then waits until each actor that a fail, a link or a stop
// ends has stepped what it was sent, ends them, and sends each actor one
// more message. Each script is played twice:
//
//   - natively, by `actor_test_bin --script TEXT SEED` in the scheduler's
//     deterministic mode, for three seeds;
//   - on the Go route, by the Ergo program player.ergo.txt (std actor:
//     StartMachine, Send, Stop, ExitOf, Link, Watch), built with the Go
//     backend.
//
// The lines are "d ACTOR SENDER Q" (a step), "q ACTOR N" (what it stepped
// before its end), "x ACTOR KIND REASON" (its exit: 1 Finished, 2 Halted,
// 3 Failed, 4 Defected; reason 1 a linked peer's exit), "m ACTOR KIND" (a
// monitor's report) and "s ACTOR OUTCOME" (the send after the end: 1
// Stopped). The language orders one sender's messages to one actor, so
// each (actor, sender) sequence of steps must be equal on both routes;
// across senders, and among monitor reports, it defines no order, so the
// other lines are compared as sets.
//
// Usage, from the repository root:
//
//	go run ./scripts/actoragree [-seed S] [-n N] [-ergo bin/ergo] [-bench]
//
// -bench builds the Go route's bench program (bench.ergo.txt) instead and
// prints its path, for the receipt docs/receipts/native-actors.md.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed player.ergo.txt
var player string

//go:embed player2.ergo.txt
var player2 string

//go:embed bench.ergo.txt
var benchSrc string

type script struct {
	capacity int
	modes    []int
	sends    [][]int
	links    [][2]int
	early    []int
	late     []int
}

func gen(r *rand.Rand) script {
	var s script
	s.capacity = []int{1, 2, 64}[r.IntN(3)]
	na := 1 + r.IntN(5)
	quota := make([]int, na)
	var fails []int
	for i := range na {
		switch r.IntN(3) {
		case 0:
			quota[i] = 1 + r.IntN(6)
			s.modes = append(s.modes, quota[i])
		case 1:
			quota[i] = r.IntN(7)
			s.modes = append(s.modes, 0)
		default:
			quota[i] = r.IntN(5)
			s.modes = append(s.modes, -(quota[i] + 1))
			fails = append(fails, i)
		}
	}
	ns := 1 + r.IntN(4)
	s.sends = make([][]int, ns)
	for i, q := range quota {
		for range q {
			k := r.IntN(ns)
			s.sends[k] = append(s.sends[k], i)
		}
	}
	for k := range s.sends {
		r.Shuffle(len(s.sends[k]), func(a, b int) { s.sends[k][a], s.sends[k][b] = s.sends[k][b], s.sends[k][a] })
	}
	for i, m := range s.modes {
		if m == 0 && len(fails) > 0 && r.IntN(2) == 0 {
			s.links = append(s.links, [2]int{fails[r.IntN(len(fails))], i})
		}
	}
	for i := range na {
		if r.IntN(2) == 0 {
			s.early = append(s.early, i)
		}
		if r.IntN(3) == 0 {
			s.late = append(s.late, i)
		}
	}
	return s
}

func join(xs []int, sep string) string {
	var b []string
	for _, x := range xs {
		b = append(b, strconv.Itoa(x))
	}
	return strings.Join(b, sep)
}

// text is the native player's form: c:CAP|a:M,M|s:T.T,T|l:F-S|e:A|z:A.
func (s script) text() string {
	var ss, ls []string
	for _, t := range s.sends {
		ss = append(ss, join(t, "."))
	}
	for _, l := range s.links {
		ls = append(ls, fmt.Sprintf("%d-%d", l[0], l[1]))
	}
	return fmt.Sprintf("c:%d|a:%s|s:%s|l:%s|e:%s|z:%s", s.capacity, join(s.modes, ","), strings.Join(ss, ","), strings.Join(ls, ","), join(s.early, ","), join(s.late, ","))
}

// ints is the Go route player's form: counts, then their items.
func (s script) ints() []string {
	xs := []int{s.capacity, len(s.modes)}
	xs = append(xs, s.modes...)
	xs = append(xs, len(s.sends))
	for _, t := range s.sends {
		xs = append(xs, len(t))
		xs = append(xs, t...)
	}
	xs = append(xs, len(s.links))
	for _, l := range s.links {
		xs = append(xs, l[0], l[1])
	}
	xs = append(xs, len(s.early))
	xs = append(xs, s.early...)
	xs = append(xs, len(s.late))
	xs = append(xs, s.late...)
	var out []string
	for _, x := range xs {
		out = append(out, strconv.Itoa(x))
	}
	return out
}

// outcome is a log as the language defines it: each (actor, sender)
// sequence of steps, and the other lines as a sorted multiset.
type outcome struct {
	seqs map[string]string
	rest []string
}

func parse(out []byte) outcome {
	o := outcome{seqs: map[string]string{}}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if f[0] == "d" && len(f) == 4 {
			k := f[1] + "/" + f[2]
			o.seqs[k] += f[3] + " "
			continue
		}
		o.rest = append(o.rest, l)
	}
	sort.Strings(o.rest)
	return o
}

func differ(a, b outcome) string {
	keys := map[string]bool{}
	for k := range a.seqs {
		keys[k] = true
	}
	for k := range b.seqs {
		keys[k] = true
	}
	for k := range keys {
		if a.seqs[k] != b.seqs[k] {
			return fmt.Sprintf("actor/sender %s stepped [%s] natively, [%s] on the Go route", k, a.seqs[k], b.seqs[k])
		}
	}
	if strings.Join(a.rest, ";") != strings.Join(b.rest, ";") {
		return fmt.Sprintf("native %v, Go route %v", a.rest, b.rest)
	}
	return ""
}

// run runs a player; the deadline only stops a hung one and names it.
func run(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, errb.String())
	}
	return out, nil
}

func build(dir, ergo, mod, src, bin string) (string, error) {
	if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module "+mod+"\n"), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(src), 0o644); err != nil {
		return "", err
	}
	prog := filepath.Join(dir, bin)
	_, err := run(ergo, "build", "-o", prog, dir)
	return prog, err
}

func main() {
	seed := flag.Uint64("seed", 1, "the first script's seed")
	n := flag.Int("n", 100, "the scripts")
	ergo := flag.String("ergo", "bin/ergo", "the ergo binary")
	bench := flag.Bool("bench", false, "build the Go route's bench program")
	keep := flag.String("dir", "", "write the Ergo program here and keep it")
	rec := flag.String("record", "", "")
	flag.Parse()
	dir := *keep
	if dir == "" {
		d, err := os.MkdirTemp("", "actoragree")
		must(err)
		dir = d
		defer os.RemoveAll(dir)
	} else {
		must(os.MkdirAll(dir, 0o755))
	}
	if *rec != "" {
		record(dir, *ergo, *rec, *seed, *n)
		return
	}
	if *bench {
		prog, err := build(dir, *ergo, "actorbench", benchSrc, "bench")
		must(err)
		fmt.Println(prog)
		return
	}
	var ss []script
	for i := range *n {
		ss = append(ss, gen(rand.New(rand.NewPCG(*seed+uint64(i), 0xac70))))
	}
	if code := agree(dir, *ergo, ss); code != 0 {
		os.Exit(code)
	}
	var ps [][]int
	for i := range *n {
		ps = append(ps, gen2(rand.New(rand.NewPCG(*seed+uint64(i), 0xac71))))
	}
	if code := agree2(filepath.Join(dir, "two"), *ergo, ps); code != 0 {
		os.Exit(code)
	}
	if code := conform(filepath.Join(dir, "conform"), *ergo, *seed, *n); code != 0 {
		os.Exit(code)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func agree(dir, ergo string, ss []script) int {
	prog, err := build(dir, ergo, "actoragree", player, "player")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if _, err := run("make", "-s", "-C", "compiler/nativert", "actor_test_bin"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	native := filepath.Join("compiler", "nativert", "actor_test_bin")
	defer os.Remove(native)
	bad, lines := 0, 0
	for i, s := range ss {
		goOut, err := run(prog, s.ints()...)
		if err != nil {
			fmt.Fprintf(os.Stderr, "script %d (%s): %v\n", i, s.text(), err)
			return 1
		}
		lines += strings.Count(string(goOut), "\n")
		goO := parse(goOut)
		for _, sd := range []string{"1", "2", "3"} {
			natOut, err := run(native, "--script", s.text(), sd)
			if err != nil {
				fmt.Fprintf(os.Stderr, "script %d (%s): %v\n", i, s.text(), err)
				return 1
			}
			if why := differ(parse(natOut), goO); why != "" {
				fmt.Printf("script %d (%s) seed %s: %s\n", i, s.text(), sd, why)
				bad++
				break
			}
		}
	}
	fmt.Printf("actoragree: %d scripts, %d lines on the Go route, %d disagreements\n", len(ss), lines, bad)
	if bad != 0 {
		return 1
	}
	return 0
}
