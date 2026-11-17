package lower

import (
	"regexp"
	"testing"
)

// tempReturn is a return of a temporary the line before wrote with no
// //line directive between: `t := f(x)` then `return t` (or `return t,
// nil`) at the same depth.
var tempReturn = regexp.MustCompile(`(?m)^(\t+)(\w+) := .*\n(\t+)return (\w+)(, nil)?\n`)

// TestStdTailCallsReturnDirectly (REUSE POLL-ENTRY) checks the promised
// form of tailCall (body.go): no body returns a temporary it bound on the
// line before; it returns the call itself. The form is the spec here: Go's
// inliner charges the temporary, and a body of one Go call must stay
// within the budget a large caller inlines (atomic's Bool.Swap costs 25
// with it and 20 without). The program imports std packages whose bodies
// end in a value call; std is ordinary, so a user copy lowers the same
// (TestStdCopyAgrees).
//
// Mutant: poll-entry-tail-temp (tailCall keeps the temporary).
func TestStdTailCallsReturnDirectly(t *testing.T) {
	o := mustLower(t, "tailcall", tailCallSource)
	src := o.mainGo()
	for _, m := range tempReturn.FindAllStringSubmatch(src, -1) {
		if m[1] == m[3] && m[2] == m[4] {
			t.Errorf("a std body returns its temporary:\n%s", m[0])
		}
	}
}

const tailCallSource = `import strings
import strconv
import time
import math

func main() needs Console {
	Console.Println(strings.ToUpper(strings.TrimSpace(" a ")) + strconv.Itoa(len(strings.Fields("a b"))))
	Console.Println("\(math.Abs(-1.5)) \(time.Count(3s, 1s))")
}
`
