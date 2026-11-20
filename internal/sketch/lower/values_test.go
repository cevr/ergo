package lower

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The value rule's elisions, its -race guard, its mutants and its
// benchmark (values.go).

const valueElideSource = `import maps
import slices
import strings
import sync
import tasks
import utf8

type Box { M Map[int, int], S []int }

func bump(old Option[int]) int {
	match old {
	case Some[int] as v:
		v.Value + 1
	case None:
		1
	}
}

func put(m Map[int, int], k int) Map[int, int] {
	let mut c = m
	c[k] = k
	c
}

func each(xs []int, f func(x int)) {
	for x in xs {
		f(x)
	}
}

// joinedPut reads m in a callback each runs and in one tasks.Transform
// runs on the children it joins: both end before the bind, so m is owned.
func joinedPut(m Map[int, int], k int) Map[int, int] {
	each([]int{1, 2}, func(x int) {
		let _ = len(m) + x
	})
	let sizes = tasks.Transform([]int{1, 2}, 2, func(x int) int { len(m) + x })
	let mut c = m
	c[k] = len(sizes)
	c
}

func count(n int) Map[int, int] {
	let mut m = Map[int, int]{}
	for i in 0..n {
		m = maps.Update(m, i % 7, bump)
	}
	m
}

func build(n int) Map[int, int] {
	let mut m = Map[int, int]{}
	for i in 0..n {
		m[i] = i
	}
	m
}

func roomy(n int) []int {
	let mut out = slices.WithCapacity[int](n)
	for i in 0..n {
		out = out.Append(i)
	}
	out
}

func collect(n int) []int {
	let mut out = []int{}
	for i in 0..n {
		out = out.Append(i)
	}
	out
}

func drop(n int) Map[int, int] {
	let mut m = build(n)
	for i in 0..n {
		m = m.Delete(i)
	}
	m
}

func puts(n int) Map[int, int] {
	let mut m = Map[int, int]{}
	for i in 0..n {
		m = m.Put(i, i)
	}
	m
}

func boxed(n int) Box {
	let mut b = Box{M: build(n), S: collect(n)}
	b.S[0] = 7
	b.M[0] = 7
	b.S = b.S.Append(n)
	b.M = put(b.M, n)
	b
}

type Text { B []byte }

func addRune(r rune, t *Text) { t.B = utf8.AppendRune(t.B, r) }

func runes(n int) Text {
	let mut p = []byte{}
	for i in 0..n {
		p = utf8.AppendRune(p, rune(i))
	}
	let mut t = Text{B: []byte{}}
	for _ in 0..len(p) {
		addRune('x', &t)
	}
	t
}

// addByte is a pure user function whose result shares only b: a
// rebinding p = addByte(p, c) hands p over (V7).
func addByte(b []byte, c int) []byte { utf8.AppendRune(b, rune(c)) }

func bytesOf(n int) []byte {
	let mut p = []byte{}
	for i in 0..n {
		p = addByte(p, i + 65)
	}
	p
}

// tag's result shares only its receiver b: the dot rebinding
// x = x.tag(i) hands x over (V7), and the field's Append writes in place.
func tag(b Box, k int) Box {
	if k > 90 {
		return Box{M: Map[int, int]{}, S: []int{}}
	}
	b
}

func tagged(n int) Box {
	let mut x = Box{M: Map[int, int]{}, S: []int{}}
	for i in 0..n {
		x = x.tag(i)
		x.S = x.S.Append(i)
	}
	x
}

// joined's builder is dead at String: String's receiver is consumed, so
// the text shares the buffer (Bindings 2, consumed arguments). kept's is
// read after String, so its call copies the builder first.
func joined(n int) string {
	let mut b = strings.NewBuilder()
	for i in 0..n {
		b.WriteByte(byte(i + 65))
	}
	b.String()
}

// sortedDown's slice is dead at slices.Sort, which hands it to Go's
// slices.Sort to sort in place (GBX2-OWN: the written argument is a
// consumed position, so Sort's parameter is owned).
func sortedDown(n int) []int {
	let mut xs = []int{}
	for i in 0..n {
		xs = xs.Append(n - i)
	}
	slices.Sort(xs)
}

func reversedDown(n int) []int {
	let mut xs = []int{}
	for i in 0..n {
		xs = xs.Append(i)
	}
	slices.Reverse(xs)
}

func sortedSeq(n int) []int { slices.Sorted(slices.Values(reversedDown(n))) }

func keptText(n int) string {
	let mut b = strings.NewBuilder()
	b.WriteByte(byte(n + 65))
	let s = b.String()
	b.WriteByte(byte(n + 66))
	s + b.String()
}

// bytesOf's result is fresh: p's handed reads leave it unshared.
func bytesTwice(n int) []byte {
	let mut x = bytesOf(n)
	x[0] = 1
	x
}

func moved(n int) []int {
	let xs = collect(n)
	let mut ys = xs
	ys[0] = 5
	ys
}

func kept(xs []int) int {
	let mut c = xs
	c[0] = 1
	let snap = c
	c[1] = 2
	snap[1] + c[0]
}

func tally(n int) int {
	let r = sync.NewRef[Map[int, int]](Map[int, int]{})
	for i in 0..n {
		r.Update(func(m Map[int, int]) Map[int, int] {
			let mut c = m
			c[i] = i
			c
		})
	}
	sync.Modify(r, func(m Map[int, int]) (int, Map[int, int]) {
		let mut c = m
		c[n] = n
		(len(c), c)
	})
}

func shelfAt(all Map[int, Box], k int) Box {
	match all.Get(k) {
	case Some[Box] as b:
		b.Value
	case None:
		Box{M: Map[int, int]{}, S: []int{}}
	}
}

func shelve(r sync.Ref[Map[int, Box]], k int) int {
	sync.Modify(r, func(all Map[int, Box]) (int, Map[int, Box]) {
		let s = shelfAt(all, k)
		let mut next = all
		next[k] = Box{M: s.M, S: s.S.Append(k)}
		(len(s.S), next)
	})
}

func shelveArms(r sync.Ref[Map[int, Box]], k int, deny bool) int {
	sync.Modify(r, func(all Map[int, Box]) (int, Map[int, Box]) {
		let s = shelfAt(all, k)
		match deny {
		case true:
			let mut opened = all
			opened[k] = Box{M: Map[int, int]{}, S: []int{}}
			(0, opened)
		case false:
			let mut next = all
			next[k] = Box{M: s.M, S: s.S.Append(k)}
			(len(s.S), next)
		}
	})
}

func bottoms(bottom int, k int) int {
	let mut a = slices.Repeat([]int{bottom}, 12)
	a[k % 12] = k
	a[0] + a[k % 12]
}

func growB(b Box, v int) Box {
	Box{..b, S: b.S.Append(v)}
}

type Two { A []int, B []int }

func growT(t Two, v int) Two {
	Two{..t, A: t.A.Append(v)}
}

func regrowT(n int) int {
	let mut t = Two{A: []int{}, B: []int{1}}
	for i in 0..n {
		t = growT(t, i)
	}
	len(t.A) + len(t.B)
}

type Tally { S []int, Best Map[int, int], Log []int }

func note(t Tally, v int) Tally {
	for x in t.Log {
		if x == v {
			return t
		}
	}
	Tally{..t, Log: t.Log.Append(v)}
}

func audit(t Tally, n int) Tally {
	let s = t.S
	let mut at = t
	let mut best = t.Best
	for i in 0..n {
		if i < len(s) {
			at = note(at, s[i])
		}
		best[i] = i
	}
	at = Tally{..at, Best: best}
	at
}

func setBest(t Tally, k int) Tally {
	Tally{..t, Best: t.Best.Put(k, k)}
}

func keepBest(t Tally, k int) int {
	let b = t.Best
	let mut at = t
	at.Best[k] = k
	len(b) + len(at.Best)
}

func handBest(t Tally, k int) int {
	let b = t.Best
	let mut at = t
	at = setBest(at, k)
	len(b) + len(at.Best)
}

func peekTake(t Tally, k int) int {
	let mut at = t
	let mut best = t.Best
	best[k] = k
	let n = len(at.Best)
	at = Tally{..at, Best: best}
	n + len(at.Best)
}

func handTake(t Tally, k int) int {
	let mut at = t
	let mut best = t.Best
	best[k] = k
	at = setBest(at, k + 1)
	at = Tally{..at, Best: best}
	len(at.Best)
}

func viaBest(t Tally, k int) Tally { setBest(t, k) }

func handVia(t Tally, k int) int {
	let b = t.Best
	let mut at = t
	at = viaBest(at, k)
	len(b) + len(at.Best)
}

func peekLate(t Tally, k int) int {
	let mut at = t
	let mut best = t.Best
	best[k] = k
	at = Tally{..at, Log: []int{k}}
	let n = len(at.Best)
	at = Tally{..at, Best: best}
	n + len(at.Best)
}

func loopTake(t Tally, n int) int {
	let mut at = t
	let mut total = 0
	for i in 0..n {
		let mut best = at.Best
		best[i] = i
		total = total + len(best)
	}
	at = Tally{..at, Best: Map[int, int]{}}
	total + len(at.Best)
}

func liveAfter(t Tally, k int) int {
	let mut at = t
	at.Best[k] = k
	len(t.Best) + len(at.Best)
}

func tallies(k int) int {
	let t = Tally{S: []int{1}, Best: Map[int, int]{}, Log: []int{}}
	keepBest(Tally{..t, Best: Map[int, int]{}}, k) + handBest(Tally{..t, Best: Map[int, int]{}}, k) + peekTake(Tally{..t, Best: Map[int, int]{}}, k) + handTake(Tally{..t, Best: Map[int, int]{}}, k) + liveAfter(Tally{..t, Best: Map[int, int]{}}, k) + handVia(Tally{..t, Best: Map[int, int]{}}, k) + peekLate(Tally{..t, Best: Map[int, int]{}}, k) + loopTake(Tally{..t, Best: Map[int, int]{}}, k)
}

func audits(n int) int {
	let mut t = Tally{S: []int{1, 2}, Best: Map[int, int]{}, Log: []int{}}
	for i in 0..n {
		t = audit(t, i)
	}
	len(t.Log) + len(t.Best)
}

func regrow(n int) int {
	let mut b = Box{M: Map[int, int]{}, S: []int{}}
	for i in 0..n {
		b = growB(b, i)
		b = Box{..b, M: Map[int, int]{i: i}}
	}
	len(b.S) + len(b.M)
}

func main() needs Console {
	let mut m = build(3)
	m[9] = 9
	Console.Println("\(len(m)) \(len(drop(3))) \(len(boxed(2).S)) \(moved(2)[0]) \(kept([]int{4, 4})) \(len(count(9))) \(len(puts(4))) \(len(roomy(3))) \(tally(3)) \(len(runes(3).B)) \(len(bytesTwice(3))) \(joined(3)) \(keptText(1)) \(sortedDown(3)[0]) \(reversedDown(3)[0]) \(sortedSeq(3)[0]) \(len(tagged(3).S)) \(shelve(sync.NewRef[Map[int, Box]](Map[int, Box]{}), 2)) \(shelveArms(sync.NewRef[Map[int, Box]](Map[int, Box]{}), 2, true)) \(bottoms(-1, 5)) \(len(joinedPut(build(2), 5))) \(regrow(3)) \(regrowT(3)) \(audits(3)) \(tallies(3))")
}
`

// TestValueRuleElides: a fresh value enters a root with no copy (a
// literal, a call whose result is fresh, a local dead after the bind) and
// writes in place (m[k] = v, out = out.Append(x), m = m.Delete(k),
// m = m.Put(k, v), a field's Append); a read kept while the root is
// written later is copied.
// An owned parameter (V5) copies nothing on a rebinding: m =
// maps.Update(m, k, f) in a loop and b.M = put(b.M, n) call the owned
// bodies with no copy, as hand Go writes m[k] = f(m[k]) (integration r1
// F2), and the parameter's copy moves to the wrapper, which only an
// indirect call reaches. With a named pure callback the rebinding is inlined
// (inline.go) with the callback called through its site adapter; with inlineLowering
// "call" it calls the owned body, uncopied. A rebinding p = f(p, …) of a
// pure body hands p over with no copy (V7), through a let mut local and
// through a borrow, so a loop of utf8.AppendRune appends in place, and so
// does a loop of the user function addByte, whose result shares only its
// parameter (freshFrom), and so does the dot rebinding x = x.tag(i).
// It reads the emitted Go only: the copies' meaning
// is TestValueRuleAgrees', which passes with every copy in place, so only
// the Go text tells this rule from the one that copies everywhere and from
// the copying lowering "copy" (the mutant "never elide"); the
// zero-allocation claims of BenchmarkValueRule rest on it.
// sortsInPlace reports whether the Go body of a function that sorts a
// slice it owns calls Go's slices.Sort, or Sort's owned copy SortOwned,
// with no copy of the slice (GBX2-OWN).
func sortsInPlace(body string) bool {
	return (strings.Contains(body, "slices.Sort(") || strings.Contains(body, "SortOwned[")) &&
		!strings.Contains(body, "Clone") && !strings.Contains(body, "Clip(")
}

func TestValueRuleElides(t *testing.T) {
	p := lowerValueMode(t, "velide", valueElideSource, true)
	code := p.mainGo()
	for _, fn := range []string{"build", "collect", "roomy", "drop", "puts", "boxed", "moved", "count", "putOwned", "runes", "addRune", "bytesOf", "bytesTwice", "tagged"} {
		if body := goFunc(t, code, fn); strings.Contains(body, "Clone") || strings.Contains(body, "Clip(") {
			t.Errorf("%s copies a fresh value:\n%s", fn, body)
		}
	}
	// A parameter read in callbacks before its bind is owned when every
	// callback has ended by then: each's (non-escaping) and
	// tasks.Transform's (its children are joined; joinedBefore). The
	// owned body takes m with no copy; the wrapper copies it once.
	if body := goFunc(t, code, "joinedPutOwned"); body == "" || strings.Contains(body, "Clone") {
		t.Errorf("joinedPut does not own m, whose callbacks end before its bind:\n%s", body)
	}
	// A consumed receiver (Bindings 2): String's owned body shares the
	// buffer through the runtime/v1 owned form; joined calls it with no
	// copy, and keptText copies the builder it reads again.
	if body := goFunc(t, code, "joined"); !strings.Contains(body, ".StringOwned(") || strings.Contains(body, "Clone") {
		t.Errorf("joined does not hand its dead builder to String:\n%s", body)
	}
	if body := goFunc(t, code, "sortedDown"); !sortsInPlace(body) {
		t.Errorf("sortedDown does not sort its dead slice in place:\n%s", body)
	}
	// Reverse's owned form (SB4), and Sorted's Sort of the fresh slice
	// Collect returns, through the same rule (no std-only extern).
	if body := goFunc(t, code, "reversedDown"); !strings.Contains(body, "SlicesReverseOwned[") {
		t.Errorf("reversedDown does not reverse its dead slice in place:\n%s", body)
	}
	if body := regexp.MustCompile(`(?s)\nfunc Sorted\[.*?\n}\n`).FindString(code); !sortsInPlace(body) {
		t.Errorf("slices.Sorted does not sort the slice it collects in place:\n%s", body)
	}
	if body := goFunc(t, code, "keptText"); strings.Count(body, "ergoCloneBuilder(") != 1 {
		t.Errorf("keptText should copy the builder it writes after String, once:\n%s", body)
	}
	if !strings.Contains(code, "ergo.StringsBuilderTextOwned(") {
		t.Errorf("String's owned body does not call the owned form StringsBuilderTextOwned")
	}
	// The method String itself, which a method value or a host protocol
	// reaches, copies its receiver before the owned body takes it.
	if !regexp.MustCompile(`\) String\(env \*Env\) string \{\n\treturn \(ergoCloneBuilder\(\w+\)\)\.StringOwned\(env\)`).MatchString(code) {
		t.Errorf("the method String does not copy its receiver for the owned body")
	}
	if body := goFunc(t, code, "keptOwned"); strings.Count(body, "slices.Clone(") != 1 {
		t.Errorf("kept should copy the kept read once:\n%s", body)
	}
	// kept is inlined into main, its own copy of a slice with it; build's
	// Map is not copied.
	if body := goFunc(t, code, "main_1"); strings.Contains(body, "maps.Clone") {
		t.Errorf("main copies build's fresh result:\n%s", body)
	}
	// A literal given to a Ref's Update or to sync.Modify takes the held
	// value over: the call is the runtime body's owned form, told that
	// the literal returns a fresh value (refown.go). tally's literals hold
	// the value in one let mut from first to last, so both take the
	// in-place form, with no copy of the Map in or out (inPlaceLit, ST G1).
	if body := goFunc(t, code, "tally"); !strings.Contains(body, "RefUpdateInPlace[") || !strings.Contains(body, "RefModifyInPlace[") || strings.Count(body, ", true)") != 2 {
		t.Errorf("tally's Update and Modify do not hand the value over:\n%s", body)
	}
	// shelve's literal reads one entry, then writes one key back (wf10 ST
	// X1, pinata's payments): the bind takes the Map whole, and the entry
	// the read kept is copied instead (moveOver). The Map's copy is only
	// the cell's clone argument, once: maps.Clone under MAPCOPY's entry
	// rule (V8), whose entries have no write path, else ergoCloneMap.
	mapCopies := func(body string) int { return strings.Count(body, "ergoCloneMap") + strings.Count(body, "maps.Clone(") }
	if body := goFunc(t, code, "shelve"); mapCopies(body) != 1 || !strings.Contains(body, "ergoCloneBox(") {
		t.Errorf("shelve copies the whole Map at the bind, not the entry it read:\n%s", body)
	}
	// shelveArms binds all in each of two arms (pinata's Change): a use
	// in the other arm never follows, so each arm moves it (exclusive).
	if body := goFunc(t, code, "shelveArms"); mapCopies(body) != 1 {
		t.Errorf("shelveArms copies the whole Map in an arm, as if the other arm's use followed:\n%s", body)
	}
	// bottoms is mdhtml's openersBottom (PA3): a Repeat of a literal and a
	// constant count makes its result in the caller with a make of
	// constant length, which Go keeps on the stack (repeat.go).
	if body := goFunc(t, code, "bottoms"); !strings.Contains(body, ".SlicesFill[int](make([]int, 12), ") {
		t.Errorf("bottoms does not make its Repeat with a constant length:\n%s", body)
	}
	// A record update hands its base over (update.go): b = Box{..b, M: …}
	// rebinds b, and growB's result shares only b's storage, so b = growB(b, i)
	// hands b over (V7); neither copies the Box, its Map or its slice. The
	// call stays (growB, or its owned variant growBOwned when b is handed).
	if body := goFunc(t, code, "regrow"); strings.Contains(body, "Clone") || !strings.Contains(body, "growB") {
		t.Errorf("regrow copies the Box its record updates hand over:\n%s", body)
	}
	// Two's fields have one type, so only the unshared premise (growT's
	// parameter, handed over) makes t.A apart from the base's B.
	if body := goFunc(t, code, "regrowT"); strings.Contains(body, "Clone") {
		t.Errorf("regrowT copies the Two it hands over:\n%s", body)
	}
	// An owned parameter with field lets around its bind (ownedBind):
	// audit takes t whole with no copy, s keeps t.S, which no write
	// through at reaches, and best takes at.Best, which nothing reads
	// before Tally{..at, Best: best} replaces it (moves.go, a late take).
	if body := goFuncBody(t, code, "auditOwned"); strings.Contains(body, "Clone") {
		t.Errorf("audit copies the Tally it owns:\n%s", body)
	}
	// And where a use reaches the field, the let copies it: keepBest's b
	// beside a write at.Best[k], handBest's beside setBest(at, k), whose
	// parameter selects Best; peekTake's best beside a read of at.Best,
	// handTake's beside setBest; handVia's beside viaBest, which hands
	// its parameter to setBest; peekLate's beside a read of at.Best after
	// an update that sets another field; loopTake's, which a loop takes
	// again before the update. liveAfter reads t after at's write, so t
	// is not owned.
	for _, fn := range []string{"keepBestOwned", "handBestOwned", "peekTakeOwned", "handTakeOwned", "handViaOwned", "peekLateOwned", "loopTakeOwned"} {
		if body := goFuncBody(t, code, fn); !strings.Contains(body, "maps.Clone(") {
			t.Errorf("%s shares a field a use of the record reaches:\n%s", fn, body)
		}
	}
	if strings.Contains(code, "liveAfterOwned") {
		t.Errorf("liveAfter owns a parameter it reads after its bind's write")
	}
	// m = maps.Update(m, k, bump) is inlined at its site (inline.go):
	// Update's body takes the Map as it is passed, unshared, and calls
	// bump through its plain site adapter (plainAdapter), with no copy.
	// With every call a Go call (inlineLowering "call"), it calls the
	// owned body.
	if body := goFunc(t, code, "count"); strings.Contains(body, "Update") || !strings.Contains(body, "{ return bump(") {
		t.Errorf("m = maps.Update(m, k, bump) is not inlined with bump called directly:\n%s", body)
	}
	called := lowerValueMode(t, "velidecall", valueElideSource, true, "call").mainGo()
	update := regexp.MustCompile(`(?s)\nfunc UpdateOwned\[.*?\n}\n`).FindString(called)
	if update == "" || strings.Contains(update, "Clone") || !strings.Contains(goFunc(t, called, "count"), "UpdateOwned[") || strings.Contains(goFunc(t, called, "count"), "Clone") {
		t.Errorf("m = maps.Update(m, k, f) copies the Map:\n%s\n%s", update, goFunc(t, called, "count"))
	}
	// The copying lowering keeps a copy on the same rebinding.
	ref := lowerValueMode(t, "velidecopy", valueElideSource, true, "copy").mainGo()
	if body := goFunc(t, ref, "count"); !strings.Contains(body, "Clone") || strings.Contains(ref, "Owned") {
		t.Errorf("the copying lowering elides the copy of m = maps.Update(m, k, f):\n%s", body)
	}
}

// TestValueRuleRace: the probe that sends a value to two tasks, built with
// -race, reports no race and prints the values (map-alias P6: a DATA RACE
// in 3 of 3 runs before the rule). Only Go's race detector, in a built
// binary, observes the race. A task that captures a let mut written after
// it is S108 now (types.md, Function values 3).
//
// It builds Go because only Go's race detector, in a built binary, sees
// the race.
func TestValueRuleRace(t *testing.T) {
	needsBuild(t)
	if testing.Short() {
		t.Skip("-race build")
	}
	for _, p := range valueProbes {
		if !strings.HasPrefix(p.name, "P6") {
			continue
		}
		o := lowerValueMode(t, "vrace"+p.name, p.src, true)
		root := t.TempDir()
		write := func(rel string, data []byte) {
			path := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write("go.mod", []byte(goMod))
		for _, f := range Runtime() {
			write(f.Path, f.Data)
		}
		write("p/main.go", []byte(o.mainGo()))
		exe := filepath.Join(root, "race")
		build := exec.Command("go", "build", "-race", "-trimpath", "-o", exe, "./p")
		build.Dir = root
		build.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "CGO_ENABLED=1")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("%s: go build -race: %v\n%s", p.name, err, out)
		}
		for i := range 3 {
			run := exec.Command(exe)
			run.Env = append(os.Environ(), "GORACE=halt_on_error=1", "GOMAXPROCS=4")
			var stdout, stderr bytes.Buffer
			run.Stdout, run.Stderr = &stdout, &stderr
			err := run.Run()
			if err != nil || strings.Contains(stderr.String(), "DATA RACE") || stdout.String() != p.want {
				t.Errorf("%s run %d: %v, got %q, want %q\n%s", p.name, i, err, stdout.String(), p.want, firstLines(stderr.String(), 40))
			}
		}
	}
}

var valueMutants = flag.Bool("value.mutants", false, "run TestValueRuleMutants")

// TestValueRuleMutants switches off each rule of the analysis in turn
// (valueMutant) and requires the probes or the property's shared programs
// to print something else: each rule has a guard that fails without it.
// The never-elide mutant is the copying lowering "copy", which every
// run-based check passes; TestValueRuleElides guards it.
// The never-inline mutant is inlineLowering "call", which every run-based
// check passes; TestValueRuleElides guards it too.
// It builds eleven sets of programs, so it runs only with -value.mutants:
// go test -run '^TestValueRuleMutants$' ./internal/sketch/lower -args -value.mutants
//
// It builds Go because a guard of the value rule is a probe's output at
// run time (Go's map and slice sharing), which no in-process check of the
// emitted text observes.
func TestValueRuleMutants(t *testing.T) {
	if !*valueMutants {
		t.Skip("run with -value.mutants")
	}
	for _, m := range []string{"never-copy", "shallow", "elide-live", "elide-escape", "in-place", "consume-live", "consume-captured", "own-live", "hand-nonliteral", "store-unfresh", "share-blind", "return-blind", "hand-shared", "consume-any"} {
		t.Run(m, func(t *testing.T) {
			saved := valueMutant
			valueMutant = m
			defer func() { valueMutant = saved }()
			type want struct{ name, out, src string }
			var wants []want
			var programs []*lowered
			for _, p := range valueProbes {
				programs = append(programs, mustLower(t, "vm"+p.name, p.src))
				wants = append(wants, want{"vm" + p.name, p.want, p.src})
			}
			for _, seed := range []uint64{1, 2, 3, 4, 5, 6} {
				src, out := valueProgram(seed, true, map[string]bool{})
				name := fmt.Sprintf("vm%dshared", seed)
				programs = append(programs, mustLower(t, name, src))
				wants = append(wants, want{name, out, src})
			}
			exes := buildAll(t, programs, true)
			if exes == nil {
				t.Fatal("the mutant's programs do not build")
			}
			var killed []string
			for _, w := range wants {
				if out, _, code := runExe(t, exes[w.name]); out != w.out || code != 0 {
					killed = append(killed, w.name)
				}
			}
			if len(killed) == 0 {
				t.Errorf("mutant %s survives every probe and seed", m)
			}
			t.Logf("mutant %s killed by %v", m, killed)
		})
	}
}

// BenchmarkValueRule measures the value rule against hand Go: a loop that
// builds a Map (the copy is elided, so no allocation beyond Go's), the same
// loop with m = m.Put(i, i) (PutsErgo, in place: against BuildGo), a loop
// that appends (in place), and a real shared write, a parameter written
// through a let mut copy (one maps.Clone, as hand Go writes it), and
// m = maps.Update(m, k, f) over 1e5 new keys (Upsert, f sees None) and
// over 64 keys again and again (Again, f sees Some) against hand Go's
// v, ok := m[k]; m[k] = f(v, ok) (owned parameters, V5: no copy; the call
// inlined, inline.go, its callback called directly).
// go test -run '^$' -bench '^BenchmarkValueRule$' -benchmem ./internal/sketch/lower
func BenchmarkValueRule(b *testing.B) {
	const src = `import maps

func inc(old Option[int]) int {
	match old {
	case Some[int] as v:
		v.Value + 1
	case None:
		1
	}
}

func Upsert(n int) int {
	let mut m = Map[int, int]{}
	for i in 0..n {
		m = maps.Update(m, i, inc)
	}
	len(m)
}

func Again(n int) int {
	let mut m = Map[int, int]{}
	for i in 0..n {
		m = maps.Update(m, i % 64, inc)
	}
	len(m)
}

func Build(n int) int {
	let mut m = Map[int, int]{}
	for i in 0..n {
		m[i] = i
	}
	len(m)
}

func Puts(n int) int {
	let mut m = Map[int, int]{}
	for i in 0..n {
		m = m.Put(i, i)
	}
	len(m)
}

func Collect(n int) int {
	let mut out = []int{}
	for i in 0..n {
		out = out.Append(i)
	}
	len(out)
}

func Bump(m Map[int, int], k int) int {
	let mut c = m
	c[k] = k
	len(c)
}

func main() needs Console {
	Console.Println("\(Build(3)) \(Puts(3)) \(Collect(3)) \(Bump(Map[int, int]{}, 1)) \(Upsert(3)) \(Again(3))")
}
`
	emittedBench(b, "valuebench", src, func(mainGo string) string {
		return `package main

import (
	"maps"
	"testing"
)

var sink int
var shared = func() map[int]int {
	m := map[int]int{}
	for i := range 64 {
		m[i] = i
	}
	return m
}()

func BenchmarkBuildErgo(b *testing.B) {
	for range b.N {
		sink = ` + emittedCall(mainGo, "Build", "64") + `
	}
}

func BenchmarkBuildGo(b *testing.B) {
	for range b.N {
		m := map[int]int{}
		for i := range 64 {
			m[i] = i
		}
		sink = len(m)
	}
}

func BenchmarkPutsErgo(b *testing.B) {
	for range b.N {
		sink = ` + emittedCall(mainGo, "Puts", "64") + `
	}
}

func BenchmarkCollectErgo(b *testing.B) {
	for range b.N {
		sink = ` + emittedCall(mainGo, "Collect", "64") + `
	}
}

func BenchmarkCollectGo(b *testing.B) {
	for range b.N {
		var out []int
		out = []int{}
		for i := range 64 {
			out = append(out, i)
		}
		sink = len(out)
	}
}

func BenchmarkBumpErgo(b *testing.B) {
	for range b.N {
		sink = ` + emittedCall(mainGo, "Bump", "shared, 99") + `
	}
}

func BenchmarkBumpGo(b *testing.B) {
	for range b.N {
		c := maps.Clone(shared)
		c[99] = 99
		sink = len(c)
	}
}

func BenchmarkUpsertErgo(b *testing.B) {
	for range b.N {
		sink = ` + emittedCall(mainGo, "Upsert", "100000") + `
	}
}

//go:noinline
func incGo(v int, ok bool) int {
	if ok {
		return v + 1
	}
	return 1
}

func BenchmarkUpsertGo(b *testing.B) {
	for range b.N {
		m := map[int]int{}
		for i := range 100000 {
			v, ok := m[i]
			m[i] = incGo(v, ok)
		}
		sink = len(m)
	}
}

func BenchmarkAgainErgo(b *testing.B) {
	for range b.N {
		sink = ` + emittedCall(mainGo, "Again", "100000") + `
	}
}

func BenchmarkAgainGo(b *testing.B) {
	for range b.N {
		m := map[int]int{}
		for i := range 100000 {
			v, ok := m[i%64]
			m[i%64] = incGo(v, ok)
		}
		sink = len(m)
	}
}
`
	}, "BuildErgo", "BuildGo", "CollectErgo", "CollectGo", "BumpErgo", "BumpGo", "UpsertErgo", "UpsertGo", "AgainErgo", "AgainGo")
}
