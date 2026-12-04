package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cevr/ergo/scripts/mutants/suitename"
)

// Ledger is a package's mutant ledger, testdata/mutants.json and/or
// testdata/mutants/*.json: the mutants that the package's tests, the laws
// and the examples must kill. A test may be deleted only when every mutant
// of the ledger is still killed without it (docs/tooling.md, "Mutant ledger").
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
	// the rows that name it, in phase A, never in the coverage pass.
	Commands map[string][]string `json:"commands,omitempty"`
	Mutants  []*Mutant           `json:"mutants"`

	// parts holds the underlying files when readLedger loaded a split
	// ledger, so writeLedger preserves the file partition.
	parts []*ledgerPart
}

type ledgerPart struct {
	path   string
	ledger *Ledger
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

	// source is the file path this row was loaded from (unexported, not serialized).
	source string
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

// isPackageLedgerPath reports whether path is PKG/testdata/mutants.json.
func isPackageLedgerPath(path string) bool {
	return filepath.Base(path) == "mutants.json" && filepath.Base(filepath.Dir(path)) == "testdata"
}

// isSplitLedgerFile reports whether path is PKG/testdata/mutants/<name>.json.
func isSplitLedgerFile(path string) bool {
	return strings.HasSuffix(filepath.Base(path), ".json") &&
		filepath.Base(filepath.Dir(path)) == "mutants" &&
		filepath.Base(filepath.Dir(filepath.Dir(path))) == "testdata"
}

// isAnyLedgerFile reports whether path is a package ledger file
// (testdata/mutants.json or testdata/mutants/*.json).
func isAnyLedgerFile(path string) bool {
	return isPackageLedgerPath(path) || isSplitLedgerFile(path)
}

// canonicalLedgerPath returns PKG/testdata/mutants.json for a split file
// under PKG/testdata/mutants/*.json, and path unchanged otherwise.
func canonicalLedgerPath(path string) string {
	if isSplitLedgerFile(path) {
		return filepath.Join(filepath.Dir(filepath.Dir(path)), "mutants.json")
	}
	return path
}

// ledgerPkgDir returns the package directory owning a ledger file path.
func ledgerPkgDir(path string) string {
	return filepath.Dir(filepath.Dir(canonicalLedgerPath(path)))
}

// splitDirFiles returns the sorted *.json files in testdata/mutants/
// beside path (PKG/testdata/mutants.json), or nil when the directory does
// not exist.
func splitDirFiles(path string) ([]string, error) {
	dir := filepath.Join(filepath.Dir(path), "mutants")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, filepath.Join(dir, name))
	}
	return out, nil
}

// ledgerSourceFiles returns the ordered JSON files that make up the ledger
// at path: for PKG/testdata/mutants.json, path itself (if present) followed
// by PKG/testdata/mutants/*.json in filename order; for any other explicit
// .json path, just that file.
func ledgerSourceFiles(path string) ([]string, error) {
	if !isPackageLedgerPath(path) {
		return []string{path}, nil
	}
	var files []string
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		files = append(files, path)
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	splitFiles, err := splitDirFiles(path)
	if err != nil {
		return nil, err
	}
	files = append(files, splitFiles...)
	if len(files) == 0 {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
	}
	return files, nil
}

func readLedger(root, path string, notes io.Writer) (*Ledger, error) {
	files, err := ledgerSourceFiles(path)
	if err != nil {
		return nil, err
	}
	names := suitename.At(root)
	combined := &Ledger{}
	seen := map[string]string{}
	envByKey := map[string]struct{ val, src string }{}
	cmdSrc := map[string]string{}

	for _, src := range files {
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		var l Ledger
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&l); err != nil {
			return nil, fmt.Errorf("%s: %w", src, err)
		}
		if combined.About == "" && l.About != "" {
			combined.About = l.About
		}
		for _, kv := range l.Env {
			name, val, ok := strings.Cut(kv, "=")
			if !ok || name == "" {
				return nil, fmt.Errorf("%s: env entry %q is not NAME=VALUE", src, kv)
			}
			if prev, exists := envByKey[name]; exists {
				if prev.val != val {
					return nil, fmt.Errorf("%s and %s: conflicting env %q", prev.src, src, name)
				}
				continue
			}
			envByKey[name] = struct{ val, src string }{val, src}
			combined.Env = append(combined.Env, kv)
		}
		for name, words := range l.Commands {
			if name == "" || strings.ContainsAny(name, ": ") || len(words) == 0 {
				return nil, fmt.Errorf("%s: command %q needs a name without a colon or a space, and words", src, name)
			}
			if combined.Commands == nil {
				combined.Commands = map[string][]string{}
			}
			if prevWords, exists := combined.Commands[name]; exists {
				if !slices.Equal(prevWords, words) {
					return nil, fmt.Errorf("%s and %s: conflicting command %q", cmdSrc[name], src, name)
				}
				continue
			}
			combined.Commands[name] = words
			cmdSrc[name] = src
		}
		legacy := map[string]string{}
		for i, m := range l.Mutants {
			switch {
			case m.Name == "":
				return nil, fmt.Errorf("%s: mutant %d has no name", src, i)
			case m.File == "" || m.From == "":
				return nil, fmt.Errorf("%s: mutant %q needs a file and a from", src, m.Name)
			case m.From == m.To:
				return nil, fmt.Errorf("%s: mutant %q changes nothing", src, m.Name)
			}
			if prev, dup := seen[m.Name]; dup {
				if prev == src {
					return nil, fmt.Errorf("%s: two mutants are named %q", src, m.Name)
				}
				return nil, fmt.Errorf("%s and %s: duplicate mutant %q", prev, src, m.Name)
			}
			for _, ids := range [][]string{m.Killers, anchorTests(m)} {
				for i, id := range ids {
					canonical, err := names.Resolve(id)
					if err != nil {
						return nil, fmt.Errorf("%s: mutant %q: %w", src, m.Name, err)
					}
					if canonical != id {
						old, _ := splitID(id)
						dir, _ := splitID(canonical)
						legacy[old] = dir
						ids[i] = canonical
					}
				}
			}
			seen[m.Name] = src
			m.source = src
			combined.Mutants = append(combined.Mutants, m)
		}
		if notes != nil && len(legacy) > 0 {
			changes := make([]string, 0, len(legacy))
			for _, old := range slices.Sorted(maps.Keys(legacy)) {
				changes = append(changes, old+" → "+legacy[old])
			}
			fmt.Fprintf(notes, "mutants: %s: legacy suite names (%s); run -canonical-killers -write\n", src, strings.Join(changes, ", "))
		}
		combined.parts = append(combined.parts, &ledgerPart{path: src, ledger: &l})
	}
	return combined, nil
}

func anchorTests(m *Mutant) []string {
	if m.Anchor == nil {
		return nil
	}
	return m.Anchor.Tests
}

func writeSingleLedger(path string, l *Ledger) error {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(l); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

func writeLedger(path string, l *Ledger) error {
	if len(l.parts) > 0 {
		for _, part := range l.parts {
			if err := writeSingleLedger(part.path, part.ledger); err != nil {
				return err
			}
		}
		return nil
	}
	return writeSingleLedger(path, l)
}
