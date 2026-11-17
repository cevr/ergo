package irspike

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// assertEqualBodies is the number of tests GenerateAssertEqual writes:
// each gets an IR body in every seed (B-ASSERTEQ).
const assertEqualBodies = 6

// GenerateAssertEqual is a program of tests whose asserts compare values
// of types that are not basic and show their operands when they fail
// (B-ASSERTEQ): a record Go compares (==), a record with a slice field,
// which its equality function compares, a union against one of its
// variants, either side, and two values of a union, each with == and !=;
// and a test that drops the value of a generic fallible call whose row is
// empty at its site.
// The seed decides which asserts hold, so a run reports passes and
// failures, with their texts.
func GenerateAssertEqual(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, seed^0x5bd1e9955bd1e995))
	var b strings.Builder
	pick := func(right, wrong string) string {
		if r.IntN(3) == 0 {
			return wrong
		}
		return right
	}
	k := 1 + r.IntN(5)
	b.WriteString("type Point { X int, Name string }\n\n")
	b.WriteString("type Bag { Items []int, Name string }\n\n")
	b.WriteString("type Ending = Won{Moves int} | Stopped{Moves int, At string}\n\n")
	fmt.Fprintf(&b, "func point(n int) Point {\n\tPoint{X: n * %d, Name: \"p\"}\n}\n\n", k)
	b.WriteString("func bag(n int) Bag {\n\tlet mut xs = []int{}\n\tfor i in []int{1, 2, 3} {\n\t\tif i <= n {\n\t\t\txs = xs.Append(i)\n\t\t}\n\t}\n\tBag{Items: xs, Name: \"b\"}\n}\n\n")
	b.WriteString("func end(n int) Ending {\n\tif n > 2 {\n\t\treturn Won{Moves: n}\n\t}\n\tStopped{Moves: n, At: \"gate\"}\n}\n\n")
	x := r.IntN(6)
	fmt.Fprintf(&b, "test Points {\n\tlet p = point(%d)\n\tassert p == %s\n\tassert point(%s) != p\n}\n\n", x, pick(fmt.Sprintf("Point{X: %d, Name: \"p\"}", x*k), fmt.Sprintf("Point{X: %d, Name: \"p\"}", x*k+1)), pick(fmt.Sprint(x+1), fmt.Sprint(x)))
	n := r.IntN(4)
	items := []string{}
	for i := 1; i <= min(n, 3); i++ {
		items = append(items, fmt.Sprint(i))
	}
	fmt.Fprintf(&b, "test Bags {\n\tassert bag(%d) == %s\n\tassert bag(%d) != bag(%d)\n}\n\n", n, pick(fmt.Sprintf("Bag{Items: []int{%s}, Name: \"b\"}", strings.Join(items, ", ")), "Bag{Items: []int{9}, Name: \"b\"}"), r.IntN(4), r.IntN(4))
	m := r.IntN(5)
	won := fmt.Sprintf("Won{Moves: %d}", m)
	stopped := fmt.Sprintf("Stopped{Moves: %d, At: \"gate\"}", m)
	right, wrong := stopped, won
	if m > 2 {
		right, wrong = won, stopped
	}
	fmt.Fprintf(&b, "test VariantRight {\n\tlet e = end(%d)\n\tassert e == %s\n}\n\n", m, pick(right, wrong))
	fmt.Fprintf(&b, "test VariantLeft {\n\tassert %s != end(%d)\n}\n\n", pick(wrong, right), m)
	fmt.Fprintf(&b, "test Unions {\n\tassert end(%d) %s end(%d)\n}\n\n", r.IntN(5), pick("==", "!="), r.IntN(5))
	// A test whose fallible call has an empty row at its site and whose
	// value is dropped: Go's (value, error) pair bound and dropped
	// (lru's memo tests).
	b.WriteString("func apply[E](n int, f func(n int) int fails E) int fails E {\n\ttry f(n)\n}\n\n")
	fmt.Fprintf(&b, "test Dropped {\n\tlet _ = apply(%d, func(n int) int { n + 1 })\n\tassert point(apply(%d, func(n int) int { n * 2 })) == %s\n}\n\n", x, x, pick(fmt.Sprintf("Point{X: %d, Name: \"p\"}", 2*x*k), fmt.Sprintf("Point{X: %d, Name: \"q\"}", 2*x*k)))
	b.WriteString("func main() needs Console {\n\tConsole.Println(\"\\(point(2).X)\")\n}\n")
	return b.String()
}
