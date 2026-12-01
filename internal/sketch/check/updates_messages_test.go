package check_test

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
)

// TestUpdatesMessages pins the text and line of the refusals of an
// updates function (grammar.md, Declarations 20; syntax/updates.go,
// check/updates.go), which the agreement folders updates-neg compare by
// code and position only. Mutants (check ledger): G missing is not reported
// (rsi-updates-missing); a G that writes its receiver is admitted
// (rsi-updates-ptr); a failing G is admitted (rsi-updates-fails); other
// parameters are admitted (rsi-updates-params); another result is
// admitted (rsi-updates-result); syntax ledger: a first parameter without
// mut is admitted (rsi-updates-shape-mut); a result is admitted
// (rsi-updates-shape-result).
func TestUpdatesMessages(t *testing.T) {
	const decls = "type Stack { Items []int }\ntype Bad {}\nfunc Pushed(s Stack, x int) Stack { Stack{Items: s.Items.Append(x)} }\nfunc Count(s Stack, x int) int { x }\nfunc Named(s Stack, x string) Stack { s }\nfunc Grow(s mut Stack, x int) { s.Items = s.Items.Append(x) }\nfunc Checked(s Stack, x int) Stack fails Bad { s }\n"
	cases := []struct {
		name, src string
		line      int
		code, has string
	}{
		{"no mut", decls + "func Push(s Stack, x int) updates Pushed\n", 8, "S001",
			"an updates function takes the place it updates as its first parameter, written mut T"},
		{"a result", decls + "func Push(s mut Stack, x int) int updates Pushed\n", 8, "S001",
			"an updates function has no result and fails nothing"},
		{"G missing", decls + "func Push(s mut Stack, x int) updates Nope\n", 8, "S104",
			"Push updates with Nope, and Stack has no function Nope"},
		{"G writes", decls + "func Push(s mut Stack, x int) updates Grow\n", 8, "S108",
			"Grow takes mut Stack and writes it itself"},
		{"G fails", decls + "func Push(s mut Stack, x int) updates Checked\n", 8, "S108",
			"Push updates with Checked, which fails or needs a capability"},
		{"other parameters", decls + "func Push(s mut Stack, x int) updates Named\n", 8, "S108",
			"Push updates with Named, whose parameters after the first are (string), and Push's are (int)"},
		{"another result", decls + "func Push(s mut Stack, x int) updates Count\n", 8, "S108",
			"Push updates with Count, whose result is int, not the Stack it updates"},
		{"on a plain let", decls + "func Push(s mut Stack, x int) updates Pushed\nfunc f() int {\n\tlet s = Stack{Items: []int{}}\n\ts.Push(1)\n\ts.Items.Len()\n}\n", 11, "S108",
			"s cannot be passed to Push, which takes a pointer and could change it; declare s with let mut"},
	}
	for _, c := range cases {
		_, diags := check.CheckSource(c.src + "func main() {}\n")
		ok := false
		for _, d := range diags {
			if d.Code == c.code && d.Line == c.line && strings.Contains(d.Message, c.has) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s: want %s at line %d with %q, got %s\n%s", c.name, c.code, c.line, c.has, describe(diags), c.src)
		}
	}
}
