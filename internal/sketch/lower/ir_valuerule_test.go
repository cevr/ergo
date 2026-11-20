package lower

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var valueIRSeed = flag.Uint64("valueir.seed", 0, "run TestValueRuleIRAgrees on this seed only")

// TestValueRuleIRAgrees is SB-FLOOR's property of the value rule on the
// IR path (values.go): on seeded programs that alias a slice, a []byte or
// a Map and then write it, each function with an IR body copies (Go's
// slices.Clone, slices.Clip, maps.Clone or a generated copy function)
// exactly as often as the text path's Go body of the same function. The
// copies are the rule's decisions (values.go decides each place once, both
// paths read the decision), so a call path of the IR builder that drops one
// (PORT-CALLS's std call on a receiver dropped V3's clip: an appender
// wrote into the room another binding saw) shows as a count that differs,
// in process, with no Go build.
//
// The programs are a matrix: each value rule a call site applies (V1 an
// element entering a root, V2 an operand kept while its root is written
// after, V3 an appender's or a Map write's source, V5 an owned
// parameter's argument, V7 a rebinding that hands over, V8 a Go call's
// operand, and a pure call's result that shares its argument) at each
// call path the IR builder has (a slice or Map operation on its receiver,
// a std function, a user function, a method, a function value, a Go
// function, a call that passes witnesses). The seed picks each cell's
// operation, values and spelling; every cell is in every program, and the
// test fails when a cell's rule is not decided on the text path (its
// function copies nothing there, except the hand-over cells, whose rule is
// to copy nothing). The seeded programs of TestValueRuleAgrees
// (valueProgram) are compared too, every function of them.
//
// Why no earlier property saw the dropped clip: TestValueRuleAgrees and
// TestCopyRuleAgrees build the text path only (lowerValueMode), and the
// irspike agreement tests run fixed repros and examples, none of which
// appended to a []byte on its receiver after another binding took it.
func TestValueRuleIRAgrees(t *testing.T) {
	seeds := []uint64{1, 2, 3, 4}
	if *valueIRSeed != 0 {
		seeds = []uint64{*valueIRSeed}
	}
	table := map[string]string{}
	fills := 0   // the expected extra copy calls (valueRuleCount.fills)
	inlined := 0 // the text's copies in inlined frames (valueRuleCount.inlined)
	for _, seed := range seeds {
		src, cells := valueIRProgram(seed)
		replay := fmt.Sprintf("replay: go test -run '^TestValueRuleIRAgrees$' ./internal/sketch/lower -args -valueir.seed=%d", seed)
		cmp := valueRuleCompare(t, src)
		for _, c := range cells {
			r, ok := cmp[c.fn]
			switch {
			case !ok:
				t.Fatalf("seed %d: no text body of %s\n%s", seed, c.fn, src)
			case r.text == 0 && !c.none:
				t.Errorf("seed %d: cell %s/%s (%s) copies nothing on the text path: the cell does not reach its rule\n%s\n%s", seed, c.rule, c.path, c.fn, src, replay)
			case r.text != 0 && c.none:
				t.Errorf("seed %d: cell %s/%s (%s) copies %d times on the text path, want none (hand-over)\n%s\n%s", seed, c.rule, c.path, c.fn, r.text, src, replay)
			case r.ir && r.irCopies != r.text+r.fills:
				t.Errorf("seed %d: cell %s/%s (%s): the IR body copies %d times, the text path %d\n%s\n%s", seed, c.rule, c.path, c.fn, r.irCopies, r.text, src, replay)
			}
			cell := c.rule + "\t" + c.path
			switch {
			case !r.ir:
				table[cell] = "text (no IR body: " + r.reason + ")"
			case table[cell] == "" || strings.HasPrefix(table[cell], "text"):
				table[cell] = fmt.Sprintf("IR applies it (%d = %d)", r.irCopies, r.text)
			}
		}
		for _, d := range valueRuleDiffs(cmp) {
			t.Errorf("seed %d: %s\n%s\n%s", seed, d, src, replay)
		}
		for _, shared := range []bool{true, false} {
			vsrc, _ := valueProgram(seed, shared, map[string]bool{})
			vcmp := valueRuleCompare(t, vsrc)
			for _, r := range vcmp {
				if r.ir {
					fills += r.fills
					inlined += r.inlined
				}
			}
			for _, d := range valueRuleDiffs(vcmp) {
				t.Errorf("seed %d (valueProgram, shared %v): %s\n%s\nreplay: go test -run '^TestValueRuleIRAgrees$' ./internal/sketch/lower -args -valueir.seed=%d", seed, shared, d, vsrc, seed)
			}
		}
	}
	rows := make([]string, 0, len(table))
	for cell, v := range table {
		rows = append(rows, cell+"\t"+v)
	}
	sort.Strings(rows)
	t.Logf("expected differences: %d Repeat calls the text writes as SlicesFill and the IR calls through the Repeat copy (a Clip, no copy)", fills)
	t.Logf("expected differences: %d text copies in frames of a function the text inlines and the IR calls (the copy is in that function's own row)", inlined)
	t.Logf("value rule × IR call path (rule, path, decision):\n%s", strings.Join(rows, "\n"))
}

// valueRuleDiffs are the functions whose IR body copies a different number
// of times than their text body.
func valueRuleDiffs(cmp map[string]valueRuleCount) []string {
	var out []string
	for name, r := range cmp {
		if r.ir && r.irCopies != r.text+r.fills {
			out = append(out, fmt.Sprintf("%s: the IR body copies %d times, the text path %d and %d SlicesFill", name, r.irCopies, r.text, r.fills))
		}
	}
	sort.Strings(out)
	return out
}

// valueIRCell is one cell of the matrix: the function fn reaches rule at
// path; none marks a cell whose rule copies nothing.
type valueIRCell struct {
	rule, path, fn string
	none           bool
}

// valueIRProgram is the matrix program of seed and its cells.
func valueIRProgram(seed uint64) (string, []valueIRCell) {
	r := rand.New(rand.NewPCG(seed, 0x7669725f))
	v := func() int { return 2 + r.IntN(90) }
	pick := func(xs ...string) string { return xs[r.IntN(len(xs))] }
	var b strings.Builder
	var cells []valueIRCell
	var calls []string
	cell := func(rule, path, name, sig, body string, none bool) {
		fn := fmt.Sprintf("c%d_%s", len(cells), name)
		cells = append(cells, valueIRCell{rule: rule, path: path, fn: fn, none: none})
		fmt.Fprintf(&b, "func %s%s {\n%s}\n\n", fn, sig, body)
		call := fn + "(" + fmt.Sprint(v()) + ")"
		if strings.HasPrefix(sig, "(s string)") {
			call = fn + "(\"" + pick("x", "yz", "q") + "\")"
		}
		calls = append(calls, call)
	}
	// A slice with room past its length, so an append in place writes the
	// array another binding sees.
	room := func(x string) string {
		return fmt.Sprintf("\tlet mut %s = MakeSlice[int](%d)\n\t%s = %s.Append(n)\n", x, 8+r.IntN(8), x, x)
	}
	appendOp := func(x string) string {
		return pick(fmt.Sprintf("%s.Append(%d)", x, v()), fmt.Sprintf("%s.Concat([]int{%d, %d})", x, v(), v()))
	}
	bytesOp := func(x string) string {
		return pick(fmt.Sprintf("%s.AppendString(%q)", x, pick("a", "bc")), fmt.Sprintf("%s.AppendBytes([]byte{%d})", x, 97+r.IntN(20)))
	}
	mapOp := func(x string) string {
		return pick(fmt.Sprintf("%s.Put(%d, %d)", x, r.IntN(4), v()), fmt.Sprintf("%s.Delete(%d)", x, r.IntN(4)))
	}
	// V3: the source of an appender or a Map write that a later binding
	// still reads.
	cell("V3", "receiver op", "appendDot", "(n int) int", room("a")+"\tlet c = "+appendOp("a")+"\n\ta = a.Append(n)\n\tds(c) + ds(a)\n", false)
	cell("V3", "receiver op", "bytesDot", "(s string) string", fmt.Sprintf("\tlet mut bs = []byte{}\n\tbs = bs.Grow(%d)\n\tlet cs = %s\n\tbs = bs.AppendString(s)\n\t\"\\(cs.Text()) \\(bs.Text())\"\n", 16+r.IntN(16), bytesOp("bs")), false)
	cell("V3", "receiver op", "mapDot", "(n int) int", fmt.Sprintf("\tlet mut m = Map[int, int]{0: n, 1: %d}\n\tlet c = %s\n\tm[2] = n\n\tlen(c) + len(m)\n", v(), mapOp("m")), false)
	cell("V3", "std function", "appendStd", "(n int) int", room("a")+fmt.Sprintf("\tlet c = slices.Insert(a, 0, []int{%d})\n\ta = a.Append(n)\n\tds(c) + ds(a)\n", v()), false)
	cell("V3", "user function", "appendUser", "(n int) int", room("a")+"\tlet c = appU(a, n)\n\ta = a.Append(n)\n\tds(c) + ds(a)\n", false)
	cell("V3", "method", "appendMethod", "(n int) int", fmt.Sprintf("\tlet mut g = Bag{Xs: MakeSlice[int](%d)}\n\tg.Xs = g.Xs.Append(n)\n\tlet c = g.added(n)\n\tg.Xs = g.Xs.Append(n)\n\tds(c.Xs) + ds(g.Xs)\n", 8+r.IntN(8)), false)
	cell("V3", "function value", "appendValue", "(n int) int", room("a")+"\tlet f = appU\n\tlet c = f(a, n)\n\ta = a.Append(n)\n\tds(c) + ds(a)\n", false)
	// V2: an operand the callee keeps, whose root is written after.
	keepWrite := fmt.Sprintf("\ta[0] = %d\n", v())
	cell("V2", "user function", "keepUser", "(n int) int", "\tlet mut a = []int{n, 1, 2}\n\tlet g = box(a)\n"+keepWrite+"\tds(g.Xs) + ds(a)\n", false)
	cell("V2", "method", "keepMethod", "(n int) int", "\tlet mut a = []int{n, 1, 2}\n\tlet g = Bag{Xs: []int{}}.holding(a)\n"+keepWrite+"\tds(g.Xs) + ds(a)\n", false)
	cell("V2", "function value", "keepValue", "(n int) int", "\tlet mut a = []int{n, 1, 2}\n\tlet f = box\n\tlet g = f(a)\n"+keepWrite+"\tds(g.Xs) + ds(a)\n", false)
	cell("V2", "witness", "keepWitness", "(n int) int", "\tlet mut a = []int{n, 1, 2}\n\tlet g = Bag{Xs: a}\n\tlet w = itemsOf(g)\n"+keepWrite+"\tds(w) + ds(a)\n", false)
	// A pure call's result that shares its argument, kept while the root
	// is written.
	cell("alias", "receiver op", "sliceDot", "(n int) int", "\tlet mut a = []int{n, 1, 2}\n\tlet w = a.Slice(0, 2)\n"+keepWrite+"\tds(w) + ds(a)\n", false)
	cell("alias", "std function", "sliceStd", "(n int) int", "\tlet mut a = []int{n, 1, 2}\n\tlet w = slices.Slice(a, 0, 2)\n"+keepWrite+"\tds(w) + ds(a)\n", false)
	cell("alias", "user function", "sliceUser", "(n int) int", "\tlet mut a = []int{n, 1, 2}\n\tlet w = head(a)\n"+keepWrite+"\tds(w) + ds(a)\n", false)
	// V5: the argument of an owned parameter, shared by the caller.
	cell("V5", "user function", "ownUser", "(n int) int", "\tlet mut a = []int{n, 1}\n\tlet c = upS(a, n)\n"+keepWrite+"\tds(c) + ds(a)\n", false)
	cell("V5", "method", "ownMethod", "(n int) int", "\tlet mut g = Bag{Xs: []int{n, 1}}\n\tlet c = g.grown(n)\n\tg.Xs[0] = n\n\tds(c.Xs) + ds(g.Xs)\n", false)
	cell("V5", "std function", "ownStd", "(n int) int", fmt.Sprintf("\tlet mut m = Map[int, int]{0: n}\n\tlet c = maps.Update(m, %d, bump)\n\tm[1] = n\n\tlen(c) + len(m)\n", r.IntN(3)), false)
	// V1: an element entering a root while another binding holds it.
	cell("V1", "receiver op", "elemDot", "(n int) int", "\tlet mut e = []int{n}\n\tlet mut ys = [][]int{}\n\tys = ys.Append(e)\n\te[0] = n + 1\n\tlen(ys) + ds(e)\n", false)
	cell("V1", "user function", "elemUser", "(n int) int", "\tlet mut e = []int{n}\n\tlet mut ys = [][]int{}\n\tys = appSS(ys, e)\n\te[0] = n + 1\n\tlen(ys) + ds(e)\n", false)
	// V7: a rebinding of a pure call that hands its root over: no copy.
	cell("V7", "user function", "handUser", "(n int) int", "\tlet mut a = []int{n, 1}\n\ta = upS(a, n)\n\ta = upS(a, n + 1)\n\tds(a)\n", true)
	cell("V7", "std function", "handStd", "(n int) int", "\tlet mut m = Map[int, int]{0: n}\n\tm = maps.Update(m, 0, bump)\n\tm = maps.Update(m, 1, bump)\n\tlen(m)\n", true)
	// V8: a Go call's operand, which Go may write or keep.
	cell("V8", "Go function", "goArg", "(n int) int needs go.Foreign", "\tlet mut a = []byte{97, 98}\n\tlet u = bytes.ToUpper(a)\n\ta[0] = byte(n)\n\tlen(u) + len(a)\n", false)
	var src strings.Builder
	src.WriteString(valueIRPrelude)
	src.WriteString(b.String())
	src.WriteString("func main() needs Console | go.Foreign {\n")
	for _, c := range calls {
		fmt.Fprintf(&src, "\tConsole.Println(\"\\(%s)\")\n", c)
	}
	src.WriteString("}\n")
	return src.String(), cells
}

const valueIRPrelude = `import maps
import slices
import go bytes

type Held { Items() []int, }

type Bag { Xs []int } implements Held

func Items(g Bag) []int { g.Xs }

func itemsOf[T Held](h T) []int { h.Items() }

func ds(s []int) int {
	let mut d = len(s)
	for x in s {
		d = d * 31 + x
	}
	d
}

func appU(xs []int, x int) []int { xs.Append(x) }

func appSS(ys [][]int, e []int) [][]int { ys.Append(e) }

func box(xs []int) Bag { Bag{Xs: xs} }

func head(xs []int) []int { xs.Slice(0, 1) }

func added(g Bag, x int) Bag { Bag{Xs: g.Xs.Append(x)} }

func holding(g Bag, xs []int) Bag { Bag{Xs: xs} }

func grown(g Bag, x int) Bag {
	let mut c = g.Xs
	c = c.Append(x)
	c[0] = x
	Bag{Xs: c}
}

func upS(s []int, v int) []int {
	let mut c = s
	c = c.Append(v)
	c[0] = v
	c
}

func bump(old Option[int]) int {
	match old {
	case Some[int] as v:
		v.Value + 7
	case None:
		3
	}
}

`

// valueRuleCount is one function's copies on each path: ir reports an IR
// body, reason the census's reasons when there is none.
type valueRuleCount struct {
	text, irCopies int
	// fills are the text's Repeat calls written as SlicesFill (std.go repeatFill: a
	// literal operand, a constant count). The IR has no such form: it calls
	// the Repeat copy, whose slices.Clip of the fresh literal is a reslice,
	// no copy. Each is one expected extra copy call on the IR (counted).
	fills int
	// inlined are the text's copies in a frame of a user function it
	// inlined (a line marked #ergo-inline-N): the IR calls that function
	// instead, whose own row counts the copy (seed 4 shared: viewS's
	// `let mut c = slices.Slice(s, 0, 1)`, inlined 5 times). They do not
	// count on the text side (counted, logged).
	inlined int
	ir      bool
	reason  string
}

// valueRuleCompare lowers src on the text path and on the IR path, in
// process, and counts each function's copy calls on both.
func valueRuleCompare(t *testing.T, src string) map[string]valueRuleCount {
	t.Helper()
	text, err := Lower(factsUnit(t, src))
	if err != nil {
		t.Fatalf("Lower: %v\n%s", err, src)
	}
	files, _, err := LowerIR(factsUnit(t, src))
	if err != nil {
		t.Fatalf("LowerIR: %v\n%s", err, src)
	}
	census, err := CensusIR(factsUnit(t, src), false)
	if err != nil {
		t.Fatalf("CensusIR: %v\n%s", err, src)
	}
	texts := goFuncTexts(fileText(text, "main.go"))
	irc := irCopies(t, files, texts)
	out := map[string]valueRuleCount{}
	for name, body := range texts {
		c := valueRuleCount{fills: strings.Count(body, "SlicesFill[")}
		// A line is in an inlined frame when it, or the last line directive
		// before it, names one (seed 3 shared: peekM's maps.Clone sits on the
		// line after its frame's //line directive).
		inFrame := false
		for _, line := range strings.Split(body, "\n") {
			if m := goLineDirective.FindString(line); m != "" {
				inFrame = strings.Contains(m, "#ergo-inline-")
			}
			n := len(goCopyCall.FindAllString(line, -1))
			if inFrame {
				c.inlined += n
			} else {
				c.text += n
			}
		}
		if n, ok := irc[name]; ok {
			c.ir, c.irCopies = true, n
		} else {
			c.reason = fallbackOf(census, name)
		}
		out[name] = c
	}
	return out
}

func fileText(files []File, path string) string {
	for _, f := range files {
		if f.Path == path {
			return string(f.Data)
		}
	}
	return ""
}

// fallbackOf is the reason the IR census gives for name's body, if any.
func fallbackOf(census IRCensus, name string) string {
	for _, f := range census.Funcs {
		if f.Name == name || strings.HasSuffix(f.Name, "."+name) {
			return strings.Join(f.Reasons, "; ")
		}
	}
	return "?"
}

var goFuncHead = regexp.MustCompile(`(?m)^func (\([^)]*\) )?(\w+)(\[[^\]]*\])?\(`)

// goFuncTexts are the Go text's top-level functions by name.
func goFuncTexts(src string) map[string]string {
	out := map[string]string{}
	end := regexp.MustCompile(`(?m)^(/\*line [^*]*\*/)?}$`)
	for _, m := range goFuncHead.FindAllStringSubmatchIndex(src, -1) {
		rest := src[m[0]:]
		e := end.FindStringIndex(rest)
		if e == nil {
			continue
		}
		out[src[m[4]:m[5]]] = rest[:e[1]]
	}
	return out
}

// goLineDirective is a line directive of the lowered Go text, //line or
// /*line, whose file part names an inlined frame as main.ergo#ergo-inline-N.
var goLineDirective = regexp.MustCompile(`(?://|/\*)line [^ :*]+:\d+`)

// goCopyCall is a copy call of the value rule in the lowered Go text: Go's
// slices.Clone, slices.Clip or maps.Clone under any import name, or a
// generated copy function (cloneFunc), as copyKind reads them.
var goCopyCall = regexp.MustCompile(`\b(\w*slices\.(Clone|Clip)|\w*maps\.Clone|ergoClone\w*)(\[[^\]]*\])?\(`)

// irCopies counts the copy calls of each IR function by its Go name: a
// pcall of slices.Clone, slices.Clip or maps.Clone, or a call of a
// generated copy function. A call of a function the text path has no
// function for (texts) counts that function's copies at the call: the
// text path inlines the body (std's Repeat[T] { xs.Repeat(n) }) where the
// IR calls its monomorphic copy (RepeatMono_i1), and the copy holds the
// clip that the text writes at the call site. Without it main_1 of every
// valueProgram seed read as "the IR copies fewer times" (SB-FLOOR, the
// seed 1 dump: four clips in RepeatMono_i1's one body).
func irCopies(t *testing.T, files []File, texts map[string]string) map[string]int {
	t.Helper()
	var ir irFile
	if err := json.Unmarshal([]byte(fileText(files, IRFileName)), &ir); err != nil {
		t.Fatal(err)
	}
	own, calls := map[string]int{}, map[string][]string{}
	for _, f := range ir.Funcs {
		name := f.Name
		if i := strings.LastIndex(name, "."); i >= 0 {
			name = name[i+1:]
		}
		n := 0
		var expr func(e *irExpr)
		var stmts func(list []*irStmt)
		expr = func(e *irExpr) {
			if e == nil {
				return
			}
			switch {
			case e.K == "pcall" && (e.T == "slices" && (e.Name == "Clone" || e.Name == "Clip") || e.T == "maps" && e.Name == "Clone"):
				n++
			case e.K == "call" && strings.HasPrefix(e.Name, "ergoClone"):
				n++
			case e.K == "call" || e.K == "mcall":
				calls[name] = append(calls[name], e.Name[strings.LastIndex(e.Name, ".")+1:])
			}
			expr(e.X)
			expr(e.Y)
			for _, a := range e.Args {
				expr(a)
			}
			for _, a := range e.Elems {
				expr(a)
			}
			stmts(e.Body)
		}
		stmts = func(list []*irStmt) {
			for _, s := range list {
				expr(s.X)
				expr(s.Y)
				stmts(s.Then)
				stmts(s.Else)
				stmts(s.Body)
				for _, c := range s.Cases {
					for _, v := range c.Vals {
						expr(v)
					}
					stmts(c.Body)
				}
			}
		}
		stmts(f.Body)
		own[name] += n
	}
	// A callee with an IR body and no text function was inlined by the
	// text path: its copies count at each call, transitively.
	var total func(name string, depth int) int
	total = func(name string, depth int) int {
		n := own[name]
		if depth > 8 {
			return n
		}
		for _, c := range calls[name] {
			if _, inText := texts[c]; !inText && c != name {
				if _, isIR := own[c]; isIR {
					n += total(c, depth+1)
				}
			}
		}
		return n
	}
	out := map[string]int{}
	for name := range own {
		out[name] = total(name, 0)
	}
	return out
}
