package residue

import (
	"fmt"
	"strings"

	"github.com/cevr/ergo/scripts/mutants/suitename"
)

// killerInputs is what judging a ledger's killers reads besides the
// ledger: the tests, the Ergo sources and the modules' and suites' files.
var killerInputs = []string{"*_test.go", "*.ergo", "*ergo.mod", "*Makefile"}

// killerVerdict is one finding on a ledger row's killers: a fault the
// drift list may hold (Fault), or an error.
type killerVerdict struct {
	Fault bool
	Name  string
	Msg   string
}

// judgeKillers is the verdicts on the killers and anchor tests of the
// rows of ledger, the file at path: each is SUITE:NAME, a command the
// ledger declares, or a test the runner can run (killerMissing).
func judgeKillers(root, path string, ledger *ledgerFile, names *suitename.Resolver, testFiles map[string][]testFile) []killerVerdict {
	var out []killerVerdict
	for _, m := range ledger.Mutants {
		tests := append([]string(nil), m.Killers...)
		if m.Anchor != nil {
			tests = append(tests, m.Anchor.Tests...)
		}
		for _, k := range tests {
			if !strings.Contains(k, ":") {
				out = append(out, killerVerdict{Msg: fmt.Sprintf("%s: mutant %q: test %q is not SUITE:NAME", path, m.Name, k)})
			} else if name, ok := strings.CutPrefix(k, "command:"); ok {
				if name, _, _ = strings.Cut(name, " "); ledger.Commands[name] == nil {
					out = append(out, killerVerdict{Msg: fmt.Sprintf("%s: %s: killer %q: the ledger has no command %q", path, m.Name, k, name)})
				}
			} else {
				id, err := names.Resolve(k)
				if err != nil {
					out = append(out, killerVerdict{Fault: true, Name: m.Name, Msg: fmt.Sprintf("%s: %s: %v", path, m.Name, err)})
				} else if why := killerMissing(root, id, testFiles); why != "" {
					out = append(out, killerVerdict{Fault: true, Name: m.Name, Msg: fmt.Sprintf("%s: %s: killer %q: %s", path, m.Name, k, why)})
				}
			}
		}
	}
	return out
}
