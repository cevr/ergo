package residue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/cevr/ergo/internal/lawledger"
	"github.com/cevr/ergo/scripts/mutants/anchor"
	"github.com/cevr/ergo/scripts/mutants/suitename"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ledgerFile is the schema of a package's testdata/mutants.json, as
// scripts/mutants (ledger.go, Ledger and Mutant) reads it. A field the
// runner does not know is an error there, so it is one here.
// ledgerNamed is the files the tree's ledgers name in their rows' file
// fields, as paths from root: LedgerEditsApplyOnce reads them.
func ledgerNamed(root string) []string {
	var out []string
	for _, p := range inputsOf([]string{"*testdata/mutants.json"}) {
		data, err := readFile(filepath.Join(root, p))
		if err != nil {
			continue
		}
		var ledger struct {
			Mutants []struct {
				File string `json:"file"`
			} `json:"mutants"`
		}
		if json.Unmarshal(data, &ledger) != nil {
			continue
		}
		for _, m := range ledger.Mutants {
			if m.File != "" {
				out = append(out, path.Clean(m.File))
			}
		}
	}
	return out
}

type ledgerFile struct {
	About string `json:"about"`
	// Env is the NAME=VALUE switches the runner gives the ledger's own
	// suite (scripts/mutants Ledger.Env).
	Env []string `json:"env"`
	// Commands are the killers that are not a go test, command:NAME
	// (scripts/mutants Ledger.Commands). The shared commands of
	// scripts/mutants/commands.json are merged in before killers are
	// judged; a ledger redeclaring one is an error.
	Commands map[string][]string `json:"commands"`
	Mutants  []struct {
		Name    string   `json:"name"`
		Origin  string   `json:"origin"`
		File    string   `json:"file"`
		Decl    string   `json:"decl"` // scripts/mutants Mutant.Decl (MN0)
		From    string   `json:"from"`
		To      string   `json:"to"`
		Rule    string   `json:"rule"`
		Killers []string `json:"killers"`
		Gap     string   `json:"gap"`
		Hangs   string   `json:"hangs"`   // scripts/mutants Mutant.Hangs
		Refused string   `json:"refused"` // scripts/mutants Mutant.Refused
		// Regenerate is scripts/mutants Mutant.Regenerate (MUT-REGEN).
		Regenerate *struct {
			Dir  string   `json:"dir"`
			Argv []string `json:"argv"`
		} `json:"regenerate"`
		Anchor *struct {
			File  string   `json:"file"`
			Text  string   `json:"text"`
			Tests []string `json:"tests"`
		} `json:"anchor"`
	} `json:"mutants"`
}

// loadSharedCommands reads the shared command table at
// scripts/mutants/commands.json under root (scripts/mutants loadSharedCommands):
// the one definition of the commands ledgers share. A tree without the
// table (a test fixture's root) has no shared commands, and its command
// rows then fail as missing commands; a malformed table is an error.
func loadSharedCommands(root string) (map[string][]string, error) {
	path := filepath.Join(root, "scripts", "mutants", "commands.json")
	data, err := readFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cmds map[string][]string
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&cmds); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for name, words := range cmds {
		if name == "" || strings.ContainsAny(name, ": ") || len(words) == 0 {
			return nil, fmt.Errorf("%s: command %q needs a name without a colon or a space, and words", path, name)
		}
	}
	return cmds, nil
}

// mergeSharedCommands folds the shared table into a ledger's own commands
// and names every command the ledger redeclared (sorted), so the caller can
// refuse it. The shared words win in the merged map: a redeclared command is
// already an error, and its rows' killers are still judged against the words
// the runner would run.
func mergeSharedCommands(local, shared map[string][]string) (map[string][]string, []string) {
	merged := make(map[string][]string, len(local)+len(shared))
	for name, words := range local {
		merged[name] = words
	}
	var redeclared []string
	for name, words := range shared {
		if _, ok := local[name]; ok {
			redeclared = append(redeclared, name)
		}
		merged[name] = words
	}
	slices.Sort(redeclared)
	return merged, redeclared
}

// LedgerEditsApplyOnce checks the public ledger contract against the
// checkout: every package ledger has the runner's schema (readLedger: no
// unknown field, a unique name, a file and a from, a to that differs from
// the from, each test SUITE:NAME), each edit applies once, so the mutant
// runner can judge it, and each killer and anchor test names a test the
// runner can run (killerMissing). It catches embed-duplicate-ledger-anchor
// and ledger-killer-alias; the
// runner's own tests use generated ledgers and cannot catch a stale edit in
// the repository's ledgers. It lives in residue, which reads every file by
// design, so scripts/mutants' tests keep to their closure. It walks the
// tree rather than asking git, so it runs in the mutant runner's copy too.
//
// A row whose edit no longer applies once, or whose killer names no test,
// is a fault unless testdata/ledger-drift.txt holds it: that file is the
// ratchet of the rows a sweep or a rewrite left behind (wf10 MAIN-REDS-2),
// which only shrinks. A row it holds that is no longer a fault fails too;
// a run of the command drops it and names it; a new fault is never
// written there.
func LedgerEditsApplyOnce(t TB) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("no module root at %s: %v", root, err)
	}
	shared, err := loadSharedCommands(root)
	if err != nil {
		t.Fatal(err)
	}
	ledgers := 0
	var faults []ledgerFault
	fault := func(path, name, class, file, msg string) {
		rel, _ := filepath.Rel(root, filepath.Dir(filepath.Dir(path)))
		faults = append(faults, ledgerFault{key: filepath.ToSlash(rel) + "\t" + name + "\t" + class, file: file, msg: msg})
	}
	testFiles := map[string][]testFile{}
	names := suitename.At(root)
	err = walkTree(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "tmp") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "mutants.json" || filepath.Base(filepath.Dir(path)) != "testdata" {
			return nil
		}
		ledgers++
		data, err := readFile(path)
		if err != nil {
			return err
		}
		var ledger ledgerFile
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&ledger); err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		var redeclared []string
		ledger.Commands, redeclared = mergeSharedCommands(ledger.Commands, shared)
		for _, name := range redeclared {
			t.Errorf("%s: command %q redeclares the shared command in scripts/mutants/commands.json", path, name)
		}
		// The rows' killers are judged by the test files, kept by them
		// and the ledger's bytes; the anchors below by the named files.
		rel, _ := filepath.Rel(root, path)
		verdicts := memoGlobs("ledger-killers", []string{filepath.ToSlash(rel)}, killerInputs, func() []killerVerdict {
			return judgeKillers(root, path, &ledger, names, testFiles)
		})
		for _, v := range verdicts {
			if v.Fault {
				fault(path, v.Name, "killer", "", v.Msg)
			} else {
				t.Error(v.Msg)
			}
		}
		seen := map[string]bool{}
		for i, m := range ledger.Mutants {
			switch {
			case m.Name == "":
				t.Errorf("%s: mutant %d has no name", path, i)
			case seen[m.Name]:
				t.Errorf("%s: two mutants are named %q", path, m.Name)
			case m.File == "" || m.From == "":
				t.Errorf("%s: mutant %q needs a file and a from", path, m.Name)
			case m.From == m.To:
				t.Errorf("%s: mutant %q changes nothing", path, m.Name)
			}
			seen[m.Name] = true
			if m.File == "" || m.From == "" {
				continue
			}
			located := memoFile("anchor\x00"+m.Decl+"\x00"+m.From, m.File, func() [2]string {
				src, err := readFile(filepath.Join(root, filepath.FromSlash(m.File)))
				if err != nil {
					return [2]string{err.Error(), ""}
				}
				if _, err := anchor.Locate(m.File, src, m.Decl, m.From); err != nil {
					return [2]string{"", err.Error()}
				}
				return [2]string{}
			})
			if located[0] != "" {
				t.Errorf("%s: %s: %s", path, m.Name, located[0])
				continue
			}
			if located[1] != "" {
				fault(path, m.Name, "from", m.File, fmt.Sprintf("%s: %s: %s, want exactly once", path, m.Name, located[1]))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if ledgers == 0 {
		t.Fatal("no testdata/mutants.json below the module root")
	}
	holdLedgerDrift(t, root, faults)
}

type ledgerFault struct{ key, file, msg string }

const (
	ledgerDriftPath    = "testdata/ledger-drift.txt"
	ledgerDriftCommand = "go run ./scripts/residue -fix"
)

func holdLedgerDrift(t TB, root string, faults []ledgerFault) {
	t.Helper()
	now := map[string]bool{}
	for _, f := range faults {
		now[f.key] = true
	}
	b, err := readFile(ledgerDriftPath)
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]bool{}
	var kept, fixed []string
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 4 || f[0] != "row" {
			kept = append(kept, l)
			continue
		}
		key := strings.Join(f[1:4], "\t")
		held[key] = true
		if now[key] {
			kept = append(kept, l)
		} else {
			fixed = append(fixed, key)
		}
	}
	for _, f := range faults {
		if !held[f.key] {
			t.Error(f.msg)
		}
	}
	if len(fixed) == 0 {
		return
	}
	if fixing {
		if err := writeChanged(ledgerDriftPath, strings.Join(kept, "\n")+"\n"); err != nil {
			t.Fatal(err)
		}
		sayDriftDropped(fixed)
		return
	}
	slices.Sort(fixed)
	t.Errorf("%d rows of %s are judged again (drop them: %s):\n%s", len(fixed), ledgerDriftPath, ledgerDriftCommand, strings.Join(fixed, "\n"))
}

// sayDriftDropped names the rows a fixing run dropped from the ratchet,
// one line each: a landing log greps "ledger-drift: dropped" to see the
// file shrink by name, not only by count.
func sayDriftDropped(fixed []string) {
	slices.Sort(fixed)
	fmt.Fprintf(os.Stdout, "ledger-drift: dropped %d rows\n", len(fixed))
	for _, key := range fixed {
		f := strings.Split(key, "\t")
		fmt.Fprintf(os.Stdout, "ledger-drift: dropped %s:%s (%s)\n", f[0], f[1], f[2])
	}
}

// testFile is a _test.go file of a package: its build constraint's tag (a
// single custom tag, such as ergoexplore; empty when it has none) and its
// text.
type testFile struct {
	Tag string
	// funcs are the functions it declares, a family's parts (XPart0 …)
	// also under the family's name.
	Funcs map[string]bool
	// Constrained: the file has a build constraint of any form.
	Constrained bool
}

// hostWords are build constraint words the default build satisfies or
// that name a host, not a tag a suite selects.
var hostWords = []string{"linux", "darwin", "unix", "windows", "amd64", "arm64", "cgo"}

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

func killerMissing(root, id string, cache map[string][]testFile) string {
	if !strings.Contains(id, ":") {
		return "not SUITE:TEST"
	}
	suite, test := suitename.Split(id)
	if suite == "make" {
		// make:DIR:TARGET, a rule of DIR's Makefile (scripts/mutants
		// makeTarget).
		dir, target, ok := strings.Cut(test, ":")
		if !ok || dir == "" || target == "" {
			return "not make:DIR:TARGET"
		}
		data, err := readFile(filepath.Join(root, filepath.FromSlash(dir), "Makefile"))
		if err != nil {
			return "no Makefile in " + dir
		}
		if !regexp.MustCompile(`(?m)^([^\s:#=][^:#=]*\s)?` + regexp.QuoteMeta(target) + `(\s[^:#=]*)?:([^=]|$)`).Match(data) {
			return "the Makefile of " + dir + " has no rule for " + target
		}
		return ""
	}
	if suite == "examples" {
		// A program is a directory of examples with its ergo.mod; a
		// package or a case inside one is not (r3b-local-exit named
		// examples:limiter/loopback, which the examples runner refuses).
		dir, name := filepath.Join(root, "examples", test), test
		if mod, ok := strings.CutPrefix(test, "modules/"); ok {
			dir, name = filepath.Join(root, "modules", mod), mod // a module of modules/ (MK0)
		}
		if _, err := os.Stat(filepath.Join(dir, "ergo.mod")); err != nil || strings.Contains(name, "/") {
			return "no example program " + test + " (want examples:PROGRAM or examples:modules/MODULE, a directory with an ergo.mod)"
		}
		return ""
	}
	if prog, ok := strings.CutPrefix(suite, "examples/"); ok && strings.HasPrefix(test, "case:") {
		// examples/PROGRAM:case:CASE, one case of a program (scripts/mutants
		// exampleProgram).
		one := strings.TrimPrefix(test, "case:")
		if info, err := os.Stat(filepath.Join(root, "examples", prog, "cases", one)); one == "" || strings.ContainsAny(prog+one, "/\\") || err != nil || !info.IsDir() {
			return "no case " + one + " of examples/" + prog + " (want examples/PROGRAM:case:CASE, a folder of its cases)"
		}
		return ""
	}
	dir, tag := suite, ""
	if d, t, tagged := strings.Cut(suite, "["); tagged {
		dir, tag = d, strings.TrimSuffix(t, "]")
	}
	files, ok := cache[dir]
	if !ok {
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*_test.go"))
		if err != nil || dir == "" || strings.HasPrefix(dir, ".") {
			matches = nil
		}
		for _, f := range matches {
			rel, _ := filepath.Rel(root, f)
			tf := memoFile("test-file", filepath.ToSlash(rel), func() testFile {
				text, err := readFile(f)
				if err != nil {
					return testFile{}
				}
				tf := testFile{Funcs: funcNames(text)}
				for _, line := range strings.SplitN(string(text[:min(len(text), 4096)]), "\n", 4) {
					word, ok := strings.CutPrefix(line, "//go:build ")
					tf.Constrained = tf.Constrained || ok
					if ok && !strings.ContainsAny(word, " !|&()") && !slices.Contains(hostWords, word) {
						tf.Tag = word
					}
				}
				return tf
			})
			files = append(files, tf)
		}
		cache[dir] = files
	}
	if len(files) == 0 {
		if ergo, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*.ergo")); len(ergo) > 0 && tag == "" {
			return ergoKillerMissing(root, dir, test, ergo)
		}
		return "no test package " + dir + " (want DIR:Test, DIR[TAG]:Test, DIR:ErgoTest, DIR:law:L, an ergo suite, or examples:PROGRAM)"
	}
	// A family split into parts (TestXPart0 …) is run as all its parts
	// (scripts/mutants Suite.Families): a row names the family, so a split
	// leaves its rows as they are.
	for _, f := range files {
		if f.Funcs[test] {
			if f.Tag != tag && f.Constrained {
				return "its file is built with tag " + strconv.Quote(f.Tag) + ", the id names " + strconv.Quote(tag)
			}
			return ""
		}
	}
	return "no func " + test + " in " + dir
}

// funcNames is every function text declares at the start of a line
// ("func Name("; a method is not one), a family's part (XPart0 …,
// scripts/mutants Suite.Families) also under the family's name.
func funcNames(text []byte) map[string]bool {
	out := map[string]bool{}
	for _, name := range lineFuncs(text) {
		out[name] = true
		if i := strings.LastIndex(name, "Part"); i > 0 && i+4 < len(name) && strings.Trim(name[i+4:], "0123456789") == "" {
			out[name[:i]] = true
		}
	}
	return out
}

// lineFuncs is the name of each "func Name(" at the start of a line of
// text, in order.
func lineFuncs(text []byte) []string {
	var out []string
	for i := 0; ; {
		j := bytes.Index(text[i:], []byte("func "))
		if j < 0 {
			return out
		}
		at := i + j
		i = at + 5
		if at > 0 && text[at-1] != '\n' {
			continue
		}
		end := i
		for end < len(text) && wordByte(text[end]) {
			end++
		}
		if end > i && end < len(text) && text[end] == '(' {
			out = append(out, string(text[i:end]))
		}
	}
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
