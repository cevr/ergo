// Command scopeagree holds the native runtime's frame scopes
// (compiler/nativert/scope.c) to the Go route on seeded scope scripts, with
// no lowering between them (NB-5A r3).
//
// A script is a fork tree: each task forks children, registers exit
// actions, sleeps on the virtual clock, waits for a child (task.ExitOf) or
// stops one, and ends with a value, a typed failure or a defect. Each is
// played twice:
//
//   - natively, by `scope_test_bin --script TEXT SEED` in the scheduler's
//     deterministic mode, for three seeds;
//   - on the Go route, by an Ergo program this command writes (one
//     function per task, so each fork and exit action is its own entry of
//     the task's frame scope, as a lowered program's are) and builds with
//     the Go backend, on a testing.VirtualClock.
//
// The events are "TIME TASK CODE ARG" lines. The language orders the
// events of one task, and the virtual instants: so each task's timed
// sequence must be equal on both routes, and across tasks within one
// instant the order is not defined and only the sets are compared (they
// follow from the timed sequences). The orders the scope rules define
// across tasks are checked in each log: a Wait or Stop of a task comes
// after every event of its subtree, and an exit action comes after every
// event of a task forked after it (one last-in-first-out list).
//
// Usage, from the repository root:
//
//	go run ./scripts/scopeagree [-seed S] [-n N] [-ergo bin/ergo] [-bench]
//
// -bench builds the Go route's fork+join program instead and prints its
// path, for the receipt docs/receipts/native-scopes.md.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	opFork = 1 + iota
	opExit
	opSleep
	opWait
	opStop
	opValue
	opFail
	opDie
)

const (
	evBegin = 1 + iota
	evSlept
	evWaited
	evStopped
	evExit
	evEnd
	evMain
)

type op struct{ kind, arg int }

type script struct{ tasks [][]op }

func (s script) text() string {
	var b strings.Builder
	for i, t := range s.tasks {
		if i > 0 {
			b.WriteByte('/')
		}
		for j, o := range t {
			if j > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Itoa(o.kind*10000 + o.arg))
		}
	}
	return b.String()
}

// gen is a seeded fork tree of at most 8 tasks, 3 levels deep.
func gen(r *rand.Rand) script {
	s := script{tasks: [][]op{nil}}
	var build func(id, depth int)
	build = func(id, depth int) {
		var ops []op
		var pending []int
		n := 1 + r.IntN(6)
		for range n {
			switch c := r.IntN(10); {
			case c < 3 && len(s.tasks) < 8 && depth < 3:
				k := len(s.tasks)
				s.tasks = append(s.tasks, nil)
				ops = append(ops, op{opFork, k})
				pending = append(pending, k)
			case c < 4:
				ops = append(ops, op{opExit, 1 + r.IntN(9)})
			case c < 7:
				ops = append(ops, op{opSleep, nap(r, id)})
			case len(pending) > 0:
				j := r.IntN(len(pending))
				k := pending[j]
				pending = append(pending[:j], pending[j+1:]...)
				if c < 9 {
					ops = append(ops, op{opWait, k})
				} else {
					ops = append(ops, op{opStop, k})
				}
			default:
				ops = append(ops, op{opSleep, nap(r, id)})
			}
		}
		switch c := r.IntN(20); {
		case c < 12:
			ops = append(ops, op{opValue, 1 + r.IntN(9)})
		case c < 17:
			ops = append(ops, op{opFail, 1 + r.IntN(9)})
		default:
			ops = append(ops, op{opDie, 0})
		}
		s.tasks[id] = ops
		for _, o := range ops {
			if o.kind == opFork {
				build(o.arg, depth+1)
			}
		}
	}
	build(0, 0)
	return s
}

// nap is a sleep of task id: a multiple of 10ms plus id, so the wakes of
// different tasks fall on one instant less often (an instant several tasks
// act at has no defined order).
func nap(r *rand.Rand, id int) int { return 10*(1+r.IntN(5)) + id }

// program is the Go route's player of scripts: one function per task.
func program(ss []script) string {
	var b strings.Builder
	b.WriteString(`// Written by scripts/scopeagree: the Go route's player of its scope
// scripts, one function per task.

import io
import os
import queue
import scope
import strconv
import task
import testing
import time

type Fail { Code int }

type Boom { Code int }

type Ev { At int64, T int, Code int, Arg int }

func emit(log queue.Queue[Ev], t int, code int, arg int) needs time.Clock {
	log.Offer(Ev{At: time.Clock.Now().Milliseconds(), T: t, Code: code, Arg: arg}) catch {
	case queue.Full:
	case queue.Closed:
	}
}

func code(e task.Exit[int, Fail]) int {
	match e {
	case task.Done as d:
		100 + d.Value
	case task.Failed as f:
		200 + f.Error.Code
	case task.Defected:
		300
	case task.Stopped:
		400
	}
}

`)
	for si, s := range ss {
		for ti, ops := range s.tasks {
			fmt.Fprintf(&b, "func s%dt%d(log queue.Queue[Ev]) int fails Fail needs time.Clock | time.Scheduler defects {\n", si, ti)
			fmt.Fprintf(&b, "\temit(log, %d, %d, 0)\n", ti, evBegin)
			for _, o := range ops {
				switch o.kind {
				case opFork:
					fmt.Fprintf(&b, "\tlet h%d = task.Go() { try s%dt%d(log) }\n", o.arg, si, o.arg)
				case opExit:
					fmt.Fprintf(&b, "\tscope.OnExit() { emit(log, %d, %d, %d) }\n", ti, evExit, o.arg)
				case opSleep:
					fmt.Fprintf(&b, "\ttime.Scheduler.Sleep(%dms)\n\temit(log, %d, %d, %d)\n", o.arg, ti, evSlept, o.arg)
				case opWait:
					fmt.Fprintf(&b, "\temit(log, %d, %d, %d + code(task.ExitOf(h%d)))\n", ti, evWaited, o.arg*1000, o.arg)
				case opStop:
					fmt.Fprintf(&b, "\th%d.Stop()\n\temit(log, %d, %d, %d)\n", o.arg, ti, evStopped, o.arg)
				case opValue:
					fmt.Fprintf(&b, "\temit(log, %d, %d, 0)\n\t%d\n", ti, evEnd, o.arg)
				case opFail:
					fmt.Fprintf(&b, "\temit(log, %d, %d, 0)\n\treturn Fail{Code: %d}\n", ti, evEnd, o.arg)
				case opDie:
					fmt.Fprintf(&b, "\temit(log, %d, %d, 0)\n\tdie Boom{Code: 1}\n", ti, evEnd)
				}
			}
			b.WriteString("}\n\n")
		}
	}
	b.WriteString("func play(which int, log queue.Queue[Ev]) needs time.Clock | time.Scheduler {\n")
	for si := range ss {
		fmt.Fprintf(&b, "\tif which == %d {\n\t\temit(log, 99, %d, code(task.ExitOf(task.Go() { try s%dt0(log) })))\n\t}\n", si, evMain, si)
	}
	b.WriteString(`}

func main() fails os.Exit needs os.Ambient {
	let args = with context { os.Process: os.NewHost() } { os.Process.Args() }
	let which = strconv.Atoi(args[0]) catch {
	case strconv.Malformed, strconv.OutOfRange:
		return os.Exit{Code: 2, Message: "scopeagree: not a script number"}
	}
	let log = queue.New[Ev](100000)
	let c = testing.NewVirtualClock(0)
	with context { time.Clock: c, time.Scheduler: c } {
		play(which, log)
	}
	log.End()
	with context { io.Stdout: io.NewHost() } {
		for e in log.Values() {
			io.Stdout.Print("\(e.At) \(e.T) \(e.Code) \(e.Arg)\n")
		}
	}
}
`)
	return b.String()
}

type event struct{ at, task, code, arg int }

func parse(out []byte) ([]event, error) {
	var es []event
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) != 4 {
			return nil, fmt.Errorf("a malformed event %q", line)
		}
		var e event
		for i, p := range []*int{&e.at, &e.task, &e.code, &e.arg} {
			v, err := strconv.Atoi(f[i])
			if err != nil {
				return nil, fmt.Errorf("a malformed event %q", line)
			}
			*p = v
		}
		es = append(es, e)
	}
	return es, nil
}

// perTask is each task's timed sequence: the order the language defines.
func perTask(es []event) map[int][]event {
	m := map[int][]event{}
	for _, e := range es {
		m[e.task] = append(m[e.task], e)
	}
	return m
}

// same is "" when each task's timed sequence is equal; else the first
// task that differs, and whether it first differs at an instant at which
// several tasks act in either log (a tie: the Go route defines no order
// between them, so either outcome is the language's).
func same(a, b map[int][]event, ties map[int]bool) (string, bool) {
	var ks []int
	for k := range a {
		ks = append(ks, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			ks = append(ks, k)
		}
	}
	sort.Ints(ks)
	for _, k := range ks {
		x, y := a[k], b[k]
		if fmt.Sprint(x) == fmt.Sprint(y) {
			continue
		}
		i := 0
		for i < len(x) && i < len(y) && x[i] == y[i] {
			i++
		}
		at := -1
		if i < len(x) {
			at = x[i].at
		}
		if i < len(y) && (at < 0 || y[i].at < at) {
			at = y[i].at
		}
		return fmt.Sprintf("task %d: native %v, Go route %v", k, x, y), ties[at]
	}
	return "", false
}

// tied adds the instants at which more than one task acts in es.
func tied(es []event, ties map[int]bool) {
	by := map[int]map[int]bool{}
	for _, e := range es {
		if by[e.at] == nil {
			by[e.at] = map[int]bool{}
		}
		by[e.at][e.task] = true
	}
	for at, ts := range by {
		if len(ts) > 1 {
			ties[at] = true
		}
	}
}

// scopeOrders checks, in one log, the orders the scope rules define across
// tasks: a Wait or a Stop of k follows every event of k's subtree; an exit
// action follows every event of the subtrees forked after it.
func scopeOrders(s script, es []event) string {
	parent := map[int]int{}
	for p, ops := range s.tasks {
		for _, o := range ops {
			if o.kind == opFork {
				parent[o.arg] = p
			}
		}
	}
	under := func(t, k int) bool {
		for {
			if t == k {
				return true
			}
			p, ok := parent[t]
			if !ok {
				return false
			}
			t = p
		}
	}
	// last is the position of the last event of k's subtree.
	last := func(k int) int {
		at := -1
		for i, e := range es {
			if under(e.task, k) {
				at = i
			}
		}
		return at
	}
	for i, e := range es {
		if e.code == evWaited || e.code == evStopped {
			k := e.arg
			if e.code == evWaited {
				k = e.arg / 1000
			}
			if l := last(k); l > i {
				return fmt.Sprintf("event %d (%v) comes before an event of task %d's subtree (%v)", i, e, k, es[l])
			}
		}
	}
	for t, ops := range s.tasks {
		for j, o := range ops {
			if o.kind != opExit {
				continue
			}
			for _, o2 := range ops[j+1:] {
				if o2.kind != opFork {
					continue
				}
				ex := -1
				for i, e := range es {
					if e.task == t && e.code == evExit && e.arg == o.arg {
						ex = i
						break
					}
				}
				waited := false
				for _, o3 := range ops {
					if (o3.kind == opWait || o3.kind == opStop) && o3.arg == o2.arg {
						waited = true
					}
				}
				if ex >= 0 && !waited {
					if l := last(o2.arg); l > ex {
						return fmt.Sprintf("task %d's exit action %d ran before task %d (forked after it) ended: %v", t, o.arg, o2.arg, es[l])
					}
				}
			}
		}
	}
	return ""
}

func run(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, errb.String())
	}
	return out, nil
}

func benchProgram() string {
	var b strings.Builder
	b.WriteString(`// Written by scripts/scopeagree -bench: the Go route's fork+join of 1, 8
// and 64 children of one frame scope, for docs/receipts/native-scopes.md.

import io
import os
import strconv
import task

`)
	for _, n := range []int{1, 8, 64} {
		fmt.Fprintf(&b, "func round%d() int {\n", n)
		for j := range n {
			fmt.Fprintf(&b, "\tlet h%d = task.Go() { %d }\n", j, j)
		}
		b.WriteString("\tlet mut s = 0\n")
		for j := range n {
			fmt.Fprintf(&b, "\ts = s + h%d.Wait()\n", j)
		}
		b.WriteString("\ts\n}\n\n")
	}
	b.WriteString(`func main() fails os.Exit needs os.Ambient {
	let args = with context { os.Process: os.NewHost() } { os.Process.Args() }
	let n = strconv.Atoi(args[0]) catch {
	case strconv.Malformed, strconv.OutOfRange:
		return os.Exit{Code: 2, Message: "bench: N"}
	}
	let rounds = strconv.Atoi(args[1]) catch {
	case strconv.Malformed, strconv.OutOfRange:
		return os.Exit{Code: 2, Message: "bench: ROUNDS"}
	}
	let mut sum = 0
	for _ in 0..rounds {
		sum = sum + (if n == 1 { round1() } else { if n == 8 { round8() } else { round64() } })
	}
	with context { io.Stdout: io.NewHost() } {
		io.Stdout.Print("\(sum)\n")
	}
}
`)
	return b.String()
}

func main() {
	seed := flag.Uint64("seed", 1, "the first script's seed")
	n := flag.Int("n", 100, "the scripts")
	ergo := flag.String("ergo", "bin/ergo", "the ergo binary")
	bench := flag.Bool("bench", false, "build the Go route's fork+join program")
	keep := flag.String("dir", "", "write the Ergo program here and keep it")
	rec := flag.String("record", "", "")
	flag.Parse()
	dir := *keep
	if dir == "" {
		d, err := os.MkdirTemp("", "scopeagree")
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
	src := ""
	if *bench {
		src = benchProgram()
	} else {
		var ss []script
		for i := range *n {
			ss = append(ss, gen(rand.New(rand.NewPCG(*seed+uint64(i), 0x5c09e))))
		}
		code := agree(dir, *ergo, ss)
		if code != 0 && *keep == "" {
			os.RemoveAll(dir)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	must(os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module scopebench\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(src), 0o644))
	prog := filepath.Join(dir, "bench")
	if _, err := run(*ergo, "build", "-o", prog, dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(prog)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func agree(dir, ergo string, ss []script) int {
	must(os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module scopeagree\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(program(ss)), 0o644))
	prog := filepath.Join(dir, "player")
	if _, err := run(ergo, "build", "-o", prog, dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if _, err := run("make", "-s", "-C", "compiler/nativert", "scope_test_bin"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	native := filepath.Join("compiler", "nativert", "scope_test_bin")
	defer os.Remove(native)
	bad, events, tie := 0, 0, 0
	for i, s := range ss {
		goOut, err := run(prog, strconv.Itoa(i))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		goEs, err := parse(goOut)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		events += len(goEs)
		if why := scopeOrders(s, goEs); why != "" {
			fmt.Printf("script %d (%s): the Go route: %s\n", i, s.text(), why)
			bad++
		}
		for _, sd := range []string{"1", "2", "3"} {
			natOut, err := run(native, "--script", s.text(), sd)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			natEs, err := parse(natOut)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			ties := map[int]bool{}
			tied(natEs, ties)
			tied(goEs, ties)
			if why, atTie := same(perTask(natEs), perTask(goEs), ties); why != "" {
				if atTie {
					tie++
					break
				}
				fmt.Printf("script %d (%s) seed %s: %s\n", i, s.text(), sd, why)
				bad++
				break
			}
			if why := scopeOrders(s, natEs); why != "" {
				fmt.Printf("script %d (%s) seed %s: native: %s\n", i, s.text(), sd, why)
				bad++
				break
			}
		}
	}
	fmt.Printf("scopeagree: %d scripts, %d events on the Go route, %d disagreements, %d scripts that differ first at a tie\n", len(ss), events, bad, tie)
	if bad != 0 {
		return 1
	}
	return 0
}
