// Package testkit is the harness of a lowered Ergo test binary: the assert,
// the case runner, the property runner and its shrink, the law receipt,
// the generators' source of randomness, the literal writers and the flags.
// The test build's main calls it; it takes the task, never the program's
// environment, so one compile of it serves every test binary of a store
// (test-speed FT13). Before FT13 the lowering wrote this Go as text into
// every test binary's main (lower/tests.go, Test mode).
//
// Prior art: Go's test binary is a generated _testmain.go over the compiled
// testing package; Gleam's gleeunit and Elixir's ExUnit are libraries the
// test build links, not text copied into each test module.
package testkit

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"ergo.local/prototype/runtime/rt"
	"ergo.local/prototype/runtime/testgen"
	ergo "ergo.local/prototype/runtime/v1"
)

// Assertion is a failed assert, the panic that ends its case (196l).
// A refuted law is one too: its what is "law refuted", not "assert failed".
type Assertion struct{ at, text, what, declaration string }

func (a Assertion) String() string {
	what := a.what
	if what == "" {
		what = "assert failed"
	}
	text := what + " at " + a.at + ": " + a.text
	if a.declaration != "" {
		text += "\n\tlaw declared at " + a.declaration
	}
	return text
}

// AssertFail ends the case at the failed assert at, whose text is text.
func AssertFail(at, text string) { panic(Assertion{at: at, text: text}) }

// Refuted ends a false law at its failing expression. declaration, when
// given, is related information, not the primary failure position.
func Refuted(at string, declaration ...string) {
	a := Assertion{at: at, text: "the law is false", what: "law refuted"}
	if len(declaration) > 0 {
		a.declaration = declaration[0]
	}
	panic(a)
}

// AssertDiff is the line diff of a failed comparison of two strings, when
// they differ and either holds more than one line: a line feed, then each line of the
// longest common subsequence of their lines as "  " + line, a line only the
// left holds as "- " + line and one only the right holds as "+ " + line.
// One-line strings need none: the two literals show them.
func AssertDiff(a, b string) string {
	if a == b || (!strings.Contains(a, "\n") && !strings.Contains(b, "\n")) {
		return ""
	}
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	// lcs[i][j] is the length of the longest common subsequence of x[i:]
	// and y[j:].
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	var out strings.Builder
	out.WriteString("\n--- left\n+++ right")
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out.WriteString("\n  " + x[i])
			i, j = i+1, j+1
		case j == len(y) || (i < len(x) && lcs[i+1][j] >= lcs[i][j+1]):
			out.WriteString("\n- " + x[i])
			i++
		default:
			out.WriteString("\n+ " + y[j])
			j++
		}
	}
	return out.String()
}

// Case runs one case of the test name, declared at at, on the task t. A
// typed failure that escapes the body fails it: it prints a FAIL line that
// names the failure and the test's site, and returns false. A
// panic is read as the exit that survived the body's unwinding
// (ergo.Capture): when its reasons are failed asserts, with typed
// failures beside them, the case fails with the first assert. Any other
// exit, a defect an exit action raised after an assert began the unwind
// included, prints a FAIL line and is raised again whole (ergo.Raise),
// so the runtime reports every reason with its Ergo frames and the run
// stops.
func Case(t *rt.Task, name, at string, args func() string, body func() error) bool {
	msg, kind, exit := Try(t, at, body)
	switch kind {
	case 0:
		return true
	case 3:
		fmt.Println("FAIL " + name + Where(args) + ": a defect, which stops the run")
		ergo.Raise(exit)
	}
	fmt.Println("FAIL " + name + Where(args) + ": " + msg)
	return false
}

// Try runs one case's body on the task t and says how it ended, printing
// nothing: kind 0 when it held, 1 for a failed assert or a refuted law
// (msg is the assert's text), 2 for a typed failure that escaped the body
// declared at at, 3 for any other exit (a defect), which exit holds.
func Try(t *rt.Task, at string, body func() error) (msg string, kind int, exit error) {
	done := false
	defer func() {
		if done {
			return
		}
		exit = ergo.Capture(t, recover())
		if a, failed := Asserted(exit); failed {
			msg, kind, exit = a.String(), 1, nil
			return
		}
		kind = 3
	}()
	err := body()
	done = true
	if err != nil {
		return "a failure escaped the test at " + at + ": " + err.Error(), 2, nil
	}
	return "", 0, nil
}

// Prop runs one drawn case of the property or law name, declared at at:
// draw draws the case's arguments from r and returns its report text and
// its body. A case that fails (kind 1 or 2) is shrunk (ergo.ShrinkTape,
// at most 500 replays): its draws are replayed from smaller tapes, quietly,
// while it fails the same way, and the FAIL line shows the smallest case,
// then the drawn one and the replay command. A defect is never shrunk: it
// stops the run as Case says.
func Prop(t *rt.Task, name, at string, r *Rand, draw func() (func() string, func() error)) bool {
	r.stream.Record()
	r.Cases++
	var args func() string
	msg, kind, exit := Try(t, at, func() error {
		var body func() error
		args, body = draw()
		return body()
	})
	switch kind {
	case 0:
		return true
	case 3:
		fmt.Println("FAIL " + name + Where(args) + ": a defect, which stops the run")
		ergo.Raise(exit)
	}
	drawn := r.stream.Tape()
	replay := func(c []uint64) (func() string, string, int) {
		r.stream.Replay(c)
		var shown func() string
		m, k, _ := Try(t, at, func() error {
			var body func() error
			shown, body = draw()
			return body()
		})
		return shown, m, k
	}
	best, _ := ergo.ShrinkTape(drawn, func(c []uint64) bool {
		_, _, k := replay(c)
		return k == kind
	}, 500)
	shown, smsg, skind := args, msg, kind
	steps := len(best) != len(drawn)
	for i := 0; !steps && i < len(best); i++ {
		steps = best[i] != drawn[i]
	}
	if steps {
		shown, smsg, skind = replay(best)
		if skind != kind { // not deterministic: report the drawn case
			shown, smsg, steps = args, msg, false
		}
	}
	r.stream.EndReplay()
	r.Failure = shown()
	// One line, as an unshrunk FAIL line: the smallest case, the drawn
	// arguments when they differ, and the replay command when ergo test
	// named the source. A law's replay is a line of its own, which reruns
	// the law alone (Replay, X1b).
	text := r.Failure
	if drawn := args(); steps && drawn != text {
		if i := strings.Index(drawn, ": "); i >= 0 {
			drawn = drawn[i+2:]
		}
		text += "; shrunk from: " + drawn
	}
	if Receipt.Source != "" && !strings.HasPrefix(name, "law ") {
		text += "; replay: ergo test " + Receipt.Source + " --seed " + strconv.FormatUint(r.seed, 10)
	}
	fmt.Println("FAIL " + name + " (" + text + "): " + smsg)
	return false
}

// Receipt is the run's law receipt (L10): --receipt names its file, and
// --source and --revision, which ergo test passes, name what ran. Laws
// holds one JSON object per law run, in report order.
var Receipt struct {
	Path, Source, Revision string
	Laws                   []string
}

// Record adds the law run label to the receipt: proved (a listed run that
// held for every value), tested, refuted with its counterexample (shrunk
// when drawn), or skipped with why (r nil).
func Record(label string, r *Rand, why string) {
	rec := "{\"run\": " + JSON(label)
	switch {
	case r == nil:
		rec += ", \"status\": \"skipped\", \"why\": " + JSON(why)
	case r.Failure != "":
		rec += ", \"status\": \"refuted\", \"cases\": " + strconv.Itoa(r.Cases) + ", \"counterexample\": " + JSON(r.Failure)
	case r.Proved:
		rec += ", \"status\": \"proved\", \"cases\": " + strconv.Itoa(r.Cases)
	default:
		rec += ", \"status\": \"tested\", \"cases\": " + strconv.Itoa(r.Cases)
	}
	if r != nil && r.Rewrite {
		insts := make([]string, len(r.Instances))
		for i, s := range r.Instances {
			insts[i] = JSON(s)
		}
		rec += ", \"rewrite\": true, \"admitted\": " + strconv.Itoa(r.Admitted) + ", \"deepest\": " + strconv.Itoa(r.Deepest) + ", \"instances\": [" + strings.Join(insts, ", ") + "]"
	}
	Receipt.Laws = append(Receipt.Laws, rec+"}")
}

// RecordSearch adds a reachability law's run label to the receipt (L10,
// Machine laws): refuted with the counterexample when it failed, else
// proved when the search proved it, else tested; search is the search's
// report, as its ok line shows it.
func RecordSearch(label string, held bool, search, where string) {
	rec := "{\"run\": " + JSON(label)
	switch {
	case !held:
		rec += ", \"status\": \"refuted\", \"counterexample\": " + JSON(where)
	case strings.HasPrefix(search, "proved"):
		rec += ", \"status\": \"proved\", \"search\": " + JSON(search)
	default:
		rec += ", \"status\": \"tested\", \"search\": " + JSON(search)
	}
	Receipt.Laws = append(Receipt.Laws, rec+"}")
}

// WriteReceipt writes the receipt when --receipt asked for one: schema 1,
// the source, its revision, the seed, the target and the law runs. A
// drawn law that holds is tested, not proved; only a listed run, which
// takes every value, is proved.
func WriteReceipt(seed uint64) error {
	if Receipt.Path == "" {
		return nil
	}
	laws := ""
	if len(Receipt.Laws) > 0 {
		laws = "\n    " + strings.Join(Receipt.Laws, ",\n    ") + "\n  "
	}
	text := "{\n  \"schema\": 1,\n  \"source\": " + JSON(Receipt.Source) + ",\n  \"revision\": " + JSON(Receipt.Revision) +
		",\n  \"seed\": " + strconv.FormatUint(seed, 10) + ",\n  \"target\": \"go\",\n  \"laws\": [" + laws + "]\n}\n"
	return os.WriteFile(Receipt.Path, []byte(text), 0o644)
}

// JSON is s as a JSON string: quotes, backslashes and control bytes
// escaped, and a byte that is not UTF-8 written as U+FFFD.
func JSON(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range s {
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteRune(c)
		case c < 0x20:
			b.WriteString("\\u00")
			b.WriteByte("0123456789abcdef"[c>>4])
			b.WriteByte("0123456789abcdef"[c&15])
		default:
			b.WriteRune(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Asserted is the first failed assert of exit, when every reason of exit is
// a failed assert or a typed failure and one is an assert. A failed assert
// is a defect whose value is an Assertion: the panic itself, or the record
// a boundary made of it.
func Asserted(exit error) (first Assertion, failed bool) {
	c, isCause := exit.(*rt.Cause)
	if !isCause || c == nil {
		return first, false
	}
	for _, r := range c.Reasons {
		switch r.Kind {
		case rt.KindFailure:
		case rt.KindDefect:
			v := r.Value
			if p, isPanic := v.(*ergo.Panic); isPanic {
				v = p.Value
			}
			a, isAssert := v.(Assertion)
			if !isAssert {
				return first, false
			}
			if !failed {
				first, failed = a, true
			}
		default:
			return first, false
		}
	}
	return first, failed
}

// Where is a case's arguments as its FAIL line shows them, or "".
func Where(args func() string) string {
	if args == nil {
		return ""
	}
	return " (" + args() + ")"
}

// Rand draws a property's arguments: splitmix64, so a seed replays every
// case. size is the case's size, set by the runner before each case: case
// i of 100 has size i/4, so collections grow with the run (QuickCheck's
// sized). Env is the test runner's environment, which a constructor that a
// generator calls runs in (check/tests.go rule 3): it has no rows, so it
// reads only the task.
//
// Every draw goes through the stream, which records it on the case's tape.
// A shrink (Prop) replays a case from an edited tape (past its end a draw
// is 0), and each generator maps a zero draw to its simplest value: 0,
// 0.0, false, an empty string, slice or Map, a union's first variant.
// Failure and Cases are the run's report, which Record reads, and Proved,
// set by a listed run.
type Rand struct {
	stream  *testgen.Stream
	seed    uint64
	size    int // compatibility with the context runner's case boundary
	Env     any
	Cases   int
	Failure string
	Proved  bool
	// A rewrite law's run (rewritelaw.go): the cases its guard admitted,
	// and the site instances among its cases, which its receipt entry
	// lists.
	Rewrite   bool
	Admitted  int
	Instances []string
	// Deepest is the longest drawn prefix of a rewrite or post law's
	// run: the depth of the states its cases reached.
	Deepest int
}

// Start begins case i of a run: its size is i/4, and its world is empty,
// so no case sees another's file system or output.
func (r *Rand) Start(i int) {
	r.stream.Start(i)
	r.size = i / 4
}

// Built is the case's one value of the builder key, which build makes on
// the case's first use of it.
func (r *Rand) Built(key string, build func() any) any {
	return r.stream.Built(key, build)
}

// NewRand is the generator of the test name under seed: each property
// draws its own stream, so adding a test changes no other test's cases.
func NewRand(seed uint64, name string) *Rand {
	return &Rand{stream: testgen.New(seed, name), seed: seed}
}

// Intn records its draw reduced below n, so a shrink lowering a recorded
// draw lowers the value it gives.
func (r *Rand) Intn(n int) int { return r.stream.Intn(n) }

// Bool is a drawn bool.
func (r *Rand) Bool() bool { return r.stream.Bool() }

// Integer is a drawn integer narrowed to bits (0: int), recorded on the
// tape as sign and magnitude so a shrink moves toward zero
// (testgen.Stream.Integer).
func (r *Rand) Integer(bits uint, signed bool) uint64 {
	return r.stream.Integer(bits, signed)
}

// F64 is always finite: a small half-integer half the time.
func (r *Rand) F64() float64 {
	return r.stream.F64()
}

// Str is a string biased to short ones: half the time 0..5 units, else
// 0..size. Each unit is drawn from a class a codec treats apart, so every
// class appears in a run: half the time a rune of a fixed set, else a quote, a
// backslash, a control byte (0x00..0x1F), DEL, a byte that is not UTF-8
// (a lone continuation byte 0x80..0xBF, or 0xFE or 0xFF), an astral rune
// (U+10000..U+10FFFF), another BMP rune (no surrogate) or printable ASCII.
func (r *Rand) Str() string {
	r.stream.SetSize(r.size)
	return r.stream.Str()
}

// GenIn draws an integer of one of the closed spans of a refinement
// (types.md, Refinements 9): a span, each as likely, then its low end, its
// high end, or any value in it, half the time an end. An unsigned type's
// spans hold its values' bits.
func GenIn(r *Rand, spans [][2]int64) int64 {
	return r.stream.In(spans)
}

// GenStrLen is a string of n bytes, of Str's units; a unit that would
// pass n is cut, as a codec meets a cut rune.
func GenStrLen(r *Rand, n int) string {
	return r.stream.StrLen(n)
}

// GenSliceLen is a slice of n elements.
func GenSliceLen[T any](r *Rand, d int, n int, elem func(*Rand, int) T) []T {
	xs := make([]T, n)
	for i := range xs {
		xs[i] = elem(r, d-1)
	}
	return xs
}

// limit is the largest collection length at depth d: the case's size at
// the top (testgen.Depth), halved at each level below it, so nested
// collections stay small.
func (r *Rand) limit(d int) int {
	r.stream.SetSize(r.size)
	return r.stream.Limit(d)
}

// GenSlice is a slice of at most limit(d) elements, empty at d <= 0.
func GenSlice[T any](r *Rand, d int, elem func(*Rand, int) T) []T {
	if d <= 0 {
		return []T{}
	}
	xs := make([]T, r.Intn(r.limit(d)+1))
	for i := range xs {
		xs[i] = elem(r, d-1)
	}
	return xs
}

// GenMap is a Map of at most limit(d) entries, empty at d <= 0.
func GenMap[K comparable, V any](r *Rand, d int, key func(*Rand, int) K, val func(*Rand, int) V) map[K]V {
	m := map[K]V{}
	if d <= 0 {
		return m
	}
	for n := r.Intn(r.limit(d) + 1); n > 0; n-- {
		m[key(r, d-1)] = val(r, d-1)
	}
	return m
}

// LitFloat is the shortest text that reads back as v, with a decimal
// point or an exponent, so it is a float literal in any context.
func LitFloat(v float64, bits int) string {
	s := strconv.FormatFloat(v, 'g', -1, bits)
	if !strings.ContainsAny(s, ".eEnN") {
		s += ".0"
	}
	return s
}

// LitComplex is Go's form of a complex value, each part of bits: Ergo has
// no complex literal.
func LitComplex(v complex128, bits int) string {
	return "complex(" + LitFloat(real(v), bits) + ", " + LitFloat(imag(v), bits) + ")"
}

// LitDuration writes a duration in its largest exact unit: 1500ms, 2h.
func LitDuration(n int64) string {
	if n == -1<<63 {
		return "-9223372036854775807ns - 1ns"
	}
	units := []struct {
		suffix string
		size   int64
	}{{"h", 3600e9}, {"m", 60e9}, {"s", 1e9}, {"ms", 1e6}, {"us", 1e3}}
	for _, u := range units {
		if n != 0 && n%u.size == 0 {
			return strconv.FormatInt(n/u.size, 10) + u.suffix
		}
	}
	return strconv.FormatInt(n, 10) + "ns"
}

// LitEntries writes a Map literal of the type typ, its keys sorted: by
// less when the key type is ordered, else by the keys' text.
func LitEntries[K comparable, V any](typ string, m map[K]V, key func(K) string, val func(V) string, less func(a, b K) bool) string {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	if less == nil {
		less = func(a, b K) bool { return key(a) < key(b) }
	}
	sort.Slice(keys, func(i, j int) bool { return less(keys[i], keys[j]) })
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = key(k) + ": " + val(m[k])
	}
	return typ + "{" + strings.Join(parts, ", ") + "}"
}

// Only is the one test or law that --run NAME selects; "" runs every one.
var Only string

// Want reports whether the test or law name runs: every one runs when
// --run names none.
func Want(name string) bool { return Only == "" || Only == name }

// Flag is the value of the test binary's flag --name, given as --name V
// or --name=V, and whether it is given; given twice, the last value
// counts. The flags are --seed, --states, --law, --skip-law, --run,
// --source, --receipt and --revision; any other argument, or a flag with
// no value, is a usage error (exit 2).
func Flag(name string) (string, bool) {
	value, given := "", false
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		key, v, joined := strings.Cut(args[i], "=")
		switch key {
		case "--seed", "--states", "--law", "--skip-law", "--run", "--source", "--receipt", "--revision":
		default:
			fmt.Fprintln(os.Stderr, "usage: [--seed N] [--states N] [--law NAME] [--skip-law NAME] [--run NAME] [--source PATH] [--receipt FILE] [--revision R], not "+args[i])
			os.Exit(2)
		}
		if !joined {
			if i+1 == len(args) {
				fmt.Fprintln(os.Stderr, "usage: "+key+" requires a value")
				os.Exit(2)
			}
			i++
			v = args[i]
		}
		if key == "--"+name {
			value, given = v, true
		}
	}
	return value, given
}

// Seed reads --seed N, N a decimal uint64, the seed of every property;
// 1 by default. --receipt FILE, --source PATH and --revision R fill
// Receipt (L10); --run NAME fills Only (X8).
func Seed() uint64 {
	Only, _ = Flag("run")
	Receipt.Path, _ = Flag("receipt")
	Receipt.Source, _ = Flag("source")
	Receipt.Revision, _ = Flag("revision")
	v, given := Flag("seed")
	if !given {
		return 1
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, "usage: [--seed N], N a decimal number, not "+v)
		os.Exit(2)
	}
	return n
}

// Source is the source as ergo test was given it (--source), the file or
// the folder a replay command names; file, the law's own file, when the
// test binary runs by itself.
func Source(file string) string {
	if v, given := Flag("source"); given {
		return v
	}
	return file
}

// Replay is the line that reruns one law: ergo test on the source, only
// the law (--law), with the flags of the case (a seed or a budget), none
// for a law whose values were listed.
func Replay(file, law, flags string) string {
	line := "\treplay: ergo test " + Source(file) + " --law " + law
	if flags != "" {
		line += " " + flags
	}
	return line
}
