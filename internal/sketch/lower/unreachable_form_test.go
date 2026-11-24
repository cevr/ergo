package lower

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Compare the two source spellings at the emitted IR boundary. The keyword
// must terminate a value arm, not supply a value or fall through to its peer.
func TestUnreachableFormKeepsPositionedDefect(t *testing.T) {
	const src = `func pick(n int) int {
	let result = match n {
	case 0:
		unreachable "zero: \(n)"
	case _:
		n + 1
	}
	result
}

func main() needs Console {
	Console.Println("\(pick(1))")
}
`
	irOf := func(src string) irFile {
		t.Helper()
		u := factsUnit(t, src)
		u.NoFallback = true
		files, _, err := LowerIR(u)
		if err != nil {
			t.Fatal(err)
		}
		var ir irFile
		for _, f := range files {
			if f.Path == IRFileName {
				if err := json.Unmarshal(f.Data, &ir); err != nil {
					t.Fatal(err)
				}
				return ir
			}
		}
		t.Fatal("IR is missing")
		return ir
	}
	old := strings.Replace(src, `unreachable "zero: \(n)"`, `Unreachable("zero: \(n)")`, 1)
	got, want := irOf(src), irOf(old)
	if !reflect.DeepEqual(got, want) {
		j, _ := json.Marshal(got)
		k, _ := json.Marshal(want)
		t.Fatalf("IR changes when the compatibility call becomes the keyword:\nnew: %s\nold: %s", j, k)
	}
}
