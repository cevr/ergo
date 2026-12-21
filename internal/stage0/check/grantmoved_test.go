package check_test

import (
	"strings"
	"testing"
)

// TestLeftoverFstestGrantNamesTheFix: a test grant spelled through fstest,
// where it lived before it moved to os, gets an S104 that names the new
// spelling and the tool that writes it, at the grant's name.
func TestLeftoverFstestGrantNamesTheFix(t *testing.T) {
	const src = `import fstest

func folder() string needs fstest.TestAmbient { "" }

func main() {}
`
	const want = "3:35: S104 fstest.TestAmbient moved to os: write os.TestAmbient; ergo fix rewrites it"
	for _, d := range checkOne(t, src) {
		if strings.HasPrefix(d.String(), want) {
			return
		}
	}
	t.Fatalf("want %q, got %v", want, checkOne(t, src))
}
