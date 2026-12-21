// Package evalgen generates well-typed Ergo programs whose nested range
// loops leave early, together with the value each one must print.
//
// The programs are the generated half of the evaluator agreement
// (internal/selfhostcheck's TestCompilerEvalAgrees): an outer for x in xs
// loop calls helper functions whose inner for y in ys loops leave on a
// non-last element through a return, a typed failure the caller catches, or a
// failure the helper propagates with try. One helper nests its loop two
// deep (its own for calls a second helper that loops), the shape Landing
// 463's compiler/eval stack corruption needed. The outer loop folds each
// helper's value into an accumulator straight after the call, so a stack
// pointer or a loop state a nested early exit leaves behind changes the
// printed value at once.
//
// Every program is a seed's, and the seed decides where each inner loop
// leaves: index 0 or a middle element, never the last. The Go functions
// at the end of this file are an independent reference model: they read
// the exit index the generator records, while the Ergo source finds the
// element by value. A generator that emits the wrong offset or a helper
// that leaves at the wrong element therefore disagrees with the model,
// which the package's test notices before the evaluator agreement runs.
package evalgen

import (
	"fmt"
	"strconv"
	"strings"
)

// Count is the number of programs All returns, one per seed 0..Count-1.
const Count = 24

// Exit records one early exit from one of a program's inner loops.
type Exit struct {
	// Mechanism is how the loop leaves: "return", "fail" or "try".
	Mechanism string
	// Loop names the function whose loop leaves.
	Loop string
	// Index is the matching element's index in that loop's sequence, and
	// Length the sequence's length; Index < Length-1 says the exit is on a
	// non-last element.
	Index, Length int
}

// Program is one generated program.
type Program struct {
	// Seed is the program's seed; Name is "nested_exit_NN".
	Seed   uint64
	Name   string
	Source string
	// Want is what EvalMain prints: the reference model's value.
	Want string
	// Exits is every early exit the program makes, one per inner loop
	// (try names the propagating helper's loop and the loop it left).
	Exits []Exit
}

// All returns the Count programs of seeds 0..Count-1.
func All() []Program {
	out := make([]Program, Count)
	for i := range out {
		out[i] = Generate(uint64(i))
	}
	return out
}

// Generate returns the program of seed. Seeds 0..Count-1 are the corpus;
// any seed yields a deterministic program.
func Generate(seed uint64) Program {
	// The seed picks each exit: index 0 or a middle element, never last.
	retIdx := int(seed % 2)
	failIdx := int((seed / 2) % 2)
	strategy := int(seed % 4)
	deepIdx, innerIdx := strategy/2, strategy%2
	xsv := make([]int64, 3+int(seed%3))
	for i := range xsv {
		xsv[i] = 2 + int64(seed%9)*10 + int64(i)*13
	}
	xs := make([]string, len(xsv))
	for i, x := range xsv {
		xs[i] = strconv.FormatInt(x, 10)
	}
	src := strings.NewReplacer(
		"{{xs}}", strings.Join(xs, ", "),
		"{{retStop}}", strconv.Itoa(101*retIdx),
		"{{failStop}}", strconv.Itoa(17*failIdx),
		"{{deepStop}}", strconv.Itoa(41*deepIdx+innerIdx),
	).Replace(sourceTemplate)

	var out int64
	for _, x := range xsv {
		a := modelReturn(x, retIdx)
		out = (out*31 + a*7 + 1) % 1000003
		b := modelFail(x, failIdx)
		out = (out*31 + b*11 + 2) % 1000003
		c := modelDeep(x, deepIdx, innerIdx)
		out = (out*31 + c*13 + 3) % 1000003
	}

	return Program{
		Seed:   seed,
		Name:   fmt.Sprintf("nested_exit_%02d", seed),
		Source: src,
		Want:   strconv.FormatInt(out, 10),
		Exits: []Exit{
			{Mechanism: "return", Loop: "retEarly", Index: retIdx, Length: 4},
			{Mechanism: "fail", Loop: "failEarly", Index: failIdx, Length: 3},
			{Mechanism: "try", Loop: "deepEarly", Index: deepIdx, Length: 3},
			{Mechanism: "try", Loop: "innerEarly", Index: innerIdx, Length: 3},
		},
	}
}

// sourceTemplate is the Ergo program, with the seed's sequences and exit
// offsets put in by Generate. Its helpers are deliberately small: the
// arithmetic is the model's, so a wrong exit changes the value.
const sourceTemplate = `type Exit { At int, Code int, }

// retEarly leaves its inner loop through a return on a non-last element.
func retEarly(ys []int, stop int) int {
	let mut acc = 3
	for y in ys {
		acc = acc*7 + y
		if y == stop {
			return acc*10 + 1
		}
		acc = acc + 2
	}
	acc
}

// failEarly leaves its inner loop by returning a typed failure the caller
// catches.
func failEarly(ys []int, stop int) int fails Exit {
	let mut acc = 5
	for y in ys {
		acc = acc*11 + y
		if y == stop {
			return Exit{At: y, Code: acc*10 + 2}
		}
		acc = acc + 3
	}
	acc
}

// innerEarly is the second loop of the two-deep helper.
func innerEarly(ys []int, stop int) int fails Exit {
	let mut acc = 11
	for y in ys {
		acc = acc*17 + y
		if y == stop {
			return Exit{At: y, Code: acc*10 + 3}
		}
		acc = acc + 5
	}
	acc
}

// deepEarly runs a loop that calls innerEarly with try, so innerEarly's
// failure leaves this loop too, on a non-last element.
func deepEarly(ys []int, stop int) int fails Exit {
	let mut acc = 7
	for y in ys {
		acc = acc + try innerEarly([]int{y, y + 1, y + 2}, stop)
		acc = acc*13 + y
	}
	acc
}

func EvalMain() string {
	let xs = []int{ {{xs}} }
	let mut out = 0
	for x in xs {
		let a = retEarly([]int{x, x + 101, x + 202, x + 303}, x + {{retStop}})
		out = (out*31 + a*7 + 1) % 1000003
		let b = failEarly([]int{x, x + 17, x + 34}, x + {{failStop}}) catch {
		case Exit as e: e.Code
		}
		out = (out*31 + b*11 + 2) % 1000003
		let c = deepEarly([]int{x, x + 41, x + 82}, x + {{deepStop}}) catch {
		case Exit as e: e.Code
		}
		out = (out*31 + c*13 + 3) % 1000003
	}
	"\(out)"
}
`

// modelReturn is retEarly in Go: it derives the stop value from the exit
// index the generator records and holds the loop to leaving at that index.
func modelReturn(x int64, idx int) int64 {
	stop := x + int64(101*idx)
	ys := []int64{x, x + 101, x + 202, x + 303}
	acc := int64(3)
	for i, y := range ys {
		acc = acc*7 + y
		if y == stop {
			if i != idx {
				panic("evalgen: retEarly left at an unexpected index")
			}
			return (acc * 10) + 1
		}
		acc = acc + 2
	}
	panic("evalgen: retEarly did not leave early")
}

// modelFail is failEarly in Go, derived from the recorded exit index.
func modelFail(x int64, idx int) int64 {
	stop := x + int64(17*idx)
	ys := []int64{x, x + 17, x + 34}
	acc := int64(5)
	for i, y := range ys {
		acc = acc*11 + y
		if y == stop {
			if i != idx {
				panic("evalgen: failEarly left at an unexpected index")
			}
			return (acc * 10) + 2
		}
		acc = acc + 3
	}
	panic("evalgen: failEarly did not leave early")
}

// modelInner is innerEarly in Go: it returns the matching index and
// whether the function left with a typed failure.
func modelInner(y, stop int64) (int64, int, bool) {
	ys := []int64{y, y + 1, y + 2}
	acc := int64(11)
	for i, z := range ys {
		acc = acc*17 + z
		if z == stop {
			return (acc * 10) + 3, i, true
		}
		acc = acc + 5
	}
	return acc, -1, false
}

// modelDeep is deepEarly in Go: innerEarly's failure, when it leaves the
// loop, is deepEarly's own, and both loops must leave at the recorded
// indices.
func modelDeep(x int64, outerIdx, innerIdx int) int64 {
	stop := x + int64(41*outerIdx+innerIdx)
	ys := []int64{x, x + 41, x + 82}
	acc := int64(7)
	for i, y := range ys {
		v, at, failed := modelInner(y, stop)
		if failed {
			if i != outerIdx || at != innerIdx {
				panic("evalgen: deepEarly left at an unexpected index")
			}
			return v
		}
		acc = acc + v
		acc = acc*13 + y
	}
	panic("evalgen: deepEarly did not leave early")
}
