package residue

import (
	"github.com/cevr/ergo/internal/lawledger"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The Ergo killer lookups the provider-law and declaration-span tests
// hold to: the ledger rule itself is compiler/hygiene's LedgerFindings.
// killerMissing says why a ledger's killer id names no test the mutant
// runner can run, or "" when it does: SUITE:TEST with SUITE an ergo suite,
// DIR or DIR[TAG] (a module directory, built with -tags=TAG) holding a
// top-level TEST in a _test.go file built under that tag (a file with no constraint is built under every tag: EXPLORE-rt runs all of runtime/v1 under ergoexplore); or
// examples:PROGRAM. TEST may be a family whose parts are TESTPart0 … (a
// test split to fit the gate's step limit). A note after the test, past a
// space, is the reader's.
// A DIR inside a nested Go module (selfhost's hostsyntax) is built in that
// module (scripts/mutants nestedModule; batch-18 r4 M2). An id the runner cannot resolve makes it refuse the whole run
// (fu-mutants-xpkg: 45 rows named v1:, main:, sched:, tsproj: … and were
// never run).
// ergoKillerMissing judges a killer of an Ergo package with no Go test
// (scripts/mutants runs it with scripts/ergotests, ST-0): Name is an Ergo
// test of the package, law:L (law:T.L) a law it declares (LAW-KILLER).
func ergoKillerMissing(root, dir, test string, files []string) string {
	if law, ok := strings.CutPrefix(test, "law:"); ok {
		// law:L, law:T.L, or law:pkg.T.L, a member law an imported
		// operation type declares that dir's providers run.
		if lawDeclared(root, dir, law) {
			return ""
		}
		return "no Ergo law " + law + " declared for " + dir
	}
	for _, f := range files {
		if slices.Contains(ergoTests(root, f), test) {
			return ""
		}
	}
	return "no Ergo test or law " + test + " in " + dir
}

var ergoTestDecl = regexp.MustCompile(`(?m)^test ([^\s{]+)\s*\{`)

// ergoTests is the tests the Ergo file f (absolute, under root) declares,
// kept by its bytes.
func ergoTests(root, f string) []string {
	rel, _ := filepath.Rel(root, f)
	return memoFile("ergo-tests", filepath.ToSlash(rel), func() []string {
		text, err := readFile(f)
		if err != nil {
			return nil
		}
		var out []string
		for _, m := range ergoTestDecl.FindAllSubmatch(text, -1) {
			out = append(out, string(m[1]))
		}
		return out
	})
}

// lawDeclared is lawledger.LawDeclared: a law L or T.L by the laws dir's
// .ergo files declare, each file's laws kept by its bytes; a law pkg.T.L of an
// imported package through lawledger.
func lawDeclared(root, dir, law string) bool {
	parts := strings.Split(law, ".")
	if len(parts) == 3 {
		return lawledger.LawDeclared(root, dir, law)
	}
	files, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*.ergo"))
	for _, f := range files {
		rel, _ := filepath.Rel(root, f)
		laws := memoFile("ergo-laws", filepath.ToSlash(rel), func() []string {
			data, err := readFile(f)
			if err != nil {
				return nil
			}
			var out []string
			for _, line := range strings.Split(string(data), "\n") {
				if rest, ok := strings.CutPrefix(strings.TrimLeft(line, " \t\r\f\v"), "law "); ok {
					end := 0
					for end < len(rest) && wordByte(rest[end]) {
						end++
					}
					out = append(out, rest[:end])
				}
			}
			return out
		})
		if slices.Contains(laws, parts[len(parts)-1]) {
			return true
		}
	}
	return false
}

func wordByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}
