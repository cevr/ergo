package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cevr/ergo/scripts/mutants/suitename"
)

// Ledger is a package's mutant ledger, testdata/mutants.json: the mutants
// that the package's tests, the laws and the examples must kill. A test
// may be deleted only when every mutant of the ledger is still killed
// without it (docs/tooling.md, "Mutant ledger").
type Ledger struct {
	// About says what the file is, for a reader who opens it cold.
	About string `json:"about"`
	// Env is NAME=VALUE entries that the runner gives every run of the
	// ledger's own suite, coverage pass and mutant pass: the switches its
	// killers need (ERGO_TS_TEST=1 for tsproj's TS leg), so that a plain
	// `go run ./scripts/mutants DIR` judges them. Only a package ledger
	// has one; check and lower share the ergo suites.
	Env []string `json:"env,omitempty"`
	// Commands are killers that are not a go test: a row names one as
	// command:NAME, and the runner runs its words in the mutated copy (the
	// words {root} and {bin:TOOL} as a suite's; a ledger's tool is one of
	// its scope). A command that fails kills, as a test does: the closure
	// sweep of cmd/ergo (rm-cgo-link-input) is one. A command runs only for
	// the rows that name it, in phase A, never in the coverage pass. The
	// shared commands of scripts/mutants/commands.json are merged in by
	// readLedger; a ledger that redeclares one is refused, and writeLedger
	// strips the merged names again, so they live in that one table only.
	Commands map[string][]string `json:"commands,omitempty"`
	// sharedCommands are the names loadSharedCommands merged into
	// Commands at read time, sorted; writeLedger removes them.
	sharedCommands []string
	// all are the ledger's rows before a mixed ledger's .ergo rows were
	// filtered out for this runner (goOnly); writeLedger writes them back
	// so -write never drops the Ergo runner's rows.
	all     []*Mutant
	Mutants []*Mutant `json:"mutants"`
}

// Mutant is one edit of the package's source that some test must notice.
type Mutant struct {
	Name string `json:"name"`
	// Origin is the owner to tell when the mutant goes stale: the unit or
	// file that wrote it.
	Origin string `json:"origin"`
	// File is the mutated file, relative to the module root. From must
	// occur exactly once in it, or, when Decl names one of its top-level
	// declarations, exactly once in that declaration (MN0, package anchor);
	// the mutant replaces it with To.
	File string `json:"file"`
	Decl string `json:"decl,omitempty"`
	From string `json:"from"`
	To   string `json:"to"`
	// Rule is the rule of the language or the tool that the edit breaks.
	Rule string `json:"rule"`
	// Killers are the tests known to kill the mutant, as SUITE:NAME; the
	// runner tries them first. make:DIR:TARGET is the make target TARGET
	// of DIR's Makefile (a C file's killer: make:compiler/nativert:test-host),
	// run as make -C DIR TARGET; a failure kills. An empty list with no Gap is a mutant the
	// runner has not judged yet.
	Killers []string `json:"killers"`
	// Gap, when set, says why no test kills the mutant: a known survivor,
	// a gap of the suite that a new test may name. It is not a failure.
	Gap string `json:"gap,omitempty"`
	// Hangs, when set, says why the mutant makes its killers hang rather
	// than fail (a call never answered, a worker never woken): a named
	// killer stopped by the runner's deadline kills the row, with reason
	// deadline and the killer named. Without it a deadline kills nothing
	// and the row is hung. The deadline is the runner's, derived from the
	// killer's run on the unmutated tree: the ledger holds no time.
	Hangs string `json:"hangs,omitempty"`
	// Anchor is set for an edit that has no coverage block of its own (a
	// string literal: an emitted Go template, a rule-text constant).
	Anchor *Anchor `json:"anchor,omitempty"`
	// Refused, when set, says why the formatter's or the compiler's
	// refusal of the mutated source is the rule the mutant breaks (a
	// diagnostic mutant). Without it, a source the formatter would rewrite
	// or the compiler refuses is invalid, never killed (Config.Sources).
	Refused string `json:"refused,omitempty"`
	// Regenerate, for a mutant of a generator, is the step that writes the
	// generator's output again (go generate): the runner runs it on the
	// mutated copy before the killers, and restores the files it wrote
	// after, so the killers judge what the mutated generator writes
	// (MUT-REGEN: H3f-consts-dropped survived, its killers reading the
	// unmutated output).
	Regenerate *Regenerate `json:"regenerate,omitempty"`
}

// Regenerate is a command run in Dir (relative to the module root, the
// directory of a nested module included); a failure makes the row
// invalid, as a mutated tree that does not build is.
type Regenerate struct {
	Dir  string   `json:"dir"`
	Argv []string `json:"argv"`
}

// Anchor names the code that uses a mutated literal: the lines of Text (a
// string that occurs once in File) stand for the mutant's lines, and Tests
// (SUITE:NAME) cover it too, such as the tests that parse the source file.
type Anchor struct {
	File  string   `json:"file,omitempty"`
	Text  string   `json:"text,omitempty"`
	Tests []string `json:"tests,omitempty"`
}

func readLedger(root, path string, notes io.Writer) (*Ledger, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var l Ledger
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&l); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, kv := range l.Env {
		if name, _, ok := strings.Cut(kv, "="); !ok || name == "" {
			return nil, fmt.Errorf("%s: env entry %q is not NAME=VALUE", path, kv)
		}
	}
	for name, words := range l.Commands {
		if name == "" || strings.ContainsAny(name, ": ") || len(words) == 0 {
			return nil, fmt.Errorf("%s: command %q needs a name without a colon or a space, and words", path, name)
		}
	}
	shared, err := loadSharedCommands(root)
	if err != nil {
		return nil, err
	}
	for name := range l.Commands {
		if _, ok := shared[name]; ok {
			return nil, fmt.Errorf("%s: command %q redeclares the shared command in scripts/mutants/commands.json", path, name)
		}
	}
	if len(shared) > 0 {
		if l.Commands == nil {
			l.Commands = map[string][]string{}
		}
		for name, words := range shared {
			l.Commands[name] = words
			l.sharedCommands = append(l.sharedCommands, name)
		}
		slices.Sort(l.sharedCommands)
	}
	names := suitename.At(root)
	legacy := map[string]string{}
	seen := map[string]bool{}
	for i, m := range l.Mutants {
		switch {
		case m.Name == "":
			return nil, fmt.Errorf("%s: mutant %d has no name", path, i)
		case seen[m.Name]:
			return nil, fmt.Errorf("%s: two mutants are named %q", path, m.Name)
		case m.File == "" || m.From == "":
			return nil, fmt.Errorf("%s: mutant %q needs a file and a from", path, m.Name)
		case m.From == m.To:
			return nil, fmt.Errorf("%s: mutant %q changes nothing", path, m.Name)
		}
		for _, ids := range [][]string{m.Killers, anchorTests(m)} {
			for i, id := range ids {
				canonical, err := names.Resolve(id)
				if err != nil {
					return nil, fmt.Errorf("%s: mutant %q: %w", path, m.Name, err)
				}
				if canonical != id {
					old, _ := splitID(id)
					dir, _ := splitID(canonical)
					legacy[old] = dir
					ids[i] = canonical
				}
			}
		}
		seen[m.Name] = true
	}
	if notes != nil && len(legacy) > 0 {
		changes := make([]string, 0, len(legacy))
		for _, old := range slices.Sorted(maps.Keys(legacy)) {
			changes = append(changes, old+" → "+legacy[old])
		}
		fmt.Fprintf(notes, "mutants: %s: legacy suite names (%s); run -canonical-killers -write\n", path, strings.Join(changes, ", "))
	}
	return &l, nil
}

// ergoRow reports whether m edits an .ergo file: the Ergo runner's row.
// Every other row (a Go, C, header, C++, shell or TypeScript file) is the
// Go runner's.
func ergoRow(m *Mutant) bool {
	return strings.HasSuffix(m.File, ".ergo")
}

// requireGoRow refuses a ledger none of whose rows this runner judges (a
// row whose file is not .ergo): an Ergo-only ledger is judged by the Ergo
// runner, bin/ergo-self verify mutants.
func requireGoRow(path string, l *Ledger) error {
	for _, m := range l.Mutants {
		if !ergoRow(m) {
			return nil
		}
	}
	return fmt.Errorf("%s: no row names a .go file: run bin/ergo-self verify mutants --fresh PATH", path)
}

// goRows returns the rows of l this runner judges and the count of .ergo
// rows left to the Ergo runner. A ledger with a .go row is the Go runner's
// whole: it judges every row, its .ergo rows too (the Go tests and laws the
// Go runner runs judge them). A ledger with no .go row is judged row by row:
// every row whose file is not .ergo is judged here, and the .ergo rows are
// the Ergo runner's; one line names the count left to it.
func goRows(path string, l *Ledger, notes io.Writer) ([]*Mutant, int, error) {
	if err := requireGoRow(path, l); err != nil {
		return nil, 0, err
	}
	for _, m := range l.Mutants {
		if strings.HasSuffix(m.File, ".go") {
			return l.Mutants, 0, nil
		}
	}
	rows := make([]*Mutant, 0, len(l.Mutants))
	left := 0
	for _, m := range l.Mutants {
		if ergoRow(m) {
			left++
			continue
		}
		rows = append(rows, m)
	}
	if left > 0 && notes != nil {
		fmt.Fprintf(notes, "mutants: %s: %d .ergo rows left to bin/ergo-self verify mutants --fresh PATH\n", path, left)
	}
	return rows, left, nil
}

// goOnly is l with only the rows this runner judges; all keeps the
// original slice for writeLedger so -write never drops the .ergo rows.
func (l *Ledger) goOnly(rows []*Mutant) *Ledger {
	out := *l
	out.all = l.Mutants
	out.Mutants = rows
	return &out
}

func anchorTests(m *Mutant) []string {
	if m.Anchor == nil {
		return nil
	}
	return m.Anchor.Tests
}

// loadSharedCommands reads the shared command table at
// scripts/mutants/commands.json under root: a name-to-words map, the one
// definition of the commands ledgers share (nb2agree, nb2asserts, residue,
// nb2agree-prebuilt). A tree without the file (a test fixture's root) has
// no shared commands; a malformed one is an error naming the file.
func loadSharedCommands(root string) (map[string][]string, error) {
	path := filepath.Join(root, "scripts", "mutants", "commands.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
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

func writeLedger(path string, l *Ledger) error {
	out := *l
	if l.all != nil {
		out.Mutants = l.all
	}
	if len(l.sharedCommands) > 0 {
		cmds := maps.Clone(l.Commands)
		for _, name := range l.sharedCommands {
			delete(cmds, name)
		}
		if len(cmds) == 0 {
			cmds = nil
		}
		out.Commands = cmds
	}
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(&out); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}
