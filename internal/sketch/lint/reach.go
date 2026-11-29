package lint

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"ergo.local/prototype/internal/linked/compiler"
	"ergo.local/prototype/internal/sketchfront"
)

// Proofs of `ergo lint` and `ergo fix` (AFFECTED-BY-DEFAULT; docs/testing.md,
// "What ergo lint and ergo fix skip"). A proof is a rule's raw findings
// over one piece of its reach, kept in the shared verdict store under the
// one key of every proof (sketchfront.ProofKey). A rule whose piece holds
// a proof is not run over it: its findings are the stored ones, which the
// run then stamps and suppresses as it would the rule's own.
//
// Reach is the piece a rule's findings read, the one declaration the key
// takes: a file (its name and bytes), a package (its files and the files
// of every package it imports, transitively), or the program the run loads
// (every file of every package). A built-in rule's reach is the reach the
// Ergo linter declares for the rule of the same name (compiler/lint,
// RuleMeta.Reach, read through the linked export LintRuleReach), a claim
// TestDeclaredReachHolds tests against the Go rule itself; reach.json
// widens a rule that fails it and narrows a program rule to its package
// where that is sound by construction (TestPackageReachReadsItsPackage).
// A workspace rule, a pack's rule and a run with --diff take no proofs.

// Reach is what a rule's findings read.
type Reach uint8

// The reaches, narrowest first.
const (
	// FileReach is the file a finding stands in, alone.
	FileReach Reach = iota + 1
	// PackageReach is the package and every package it imports.
	PackageReach
	// ProgramReach is every package the run loads.
	ProgramReach
	// NoReach takes no proof: the rule runs on every request.
	NoReach
)

func (r Reach) String() string {
	switch r {
	case FileReach:
		return "file"
	case PackageReach:
		return "package"
	case ProgramReach:
		return "program"
	}
	return "none"
}

func reachNamed(word string) (Reach, bool) {
	for r := FileReach; r <= NoReach; r++ {
		if r.String() == word {
			return r, true
		}
	}
	return 0, false
}

// reachRow is a row of reach.json: a rule whose reach is not its claim.
type reachRow struct {
	Rule  string `json:"rule"`
	Reach string `json:"reach"`
	Why   string `json:"why"`
}

//go:embed reach.json
var reachTable []byte

var reaches = sync.OnceValue(func() map[string]Reach {
	var rows []reachRow
	if err := json.Unmarshal(reachTable, &rows); err != nil {
		panic(fmt.Sprintf("lint: reach.json: %v", err))
	}
	out := map[string]Reach{}
	for _, row := range rows {
		r, ok := reachNamed(row.Reach)
		if !ok || row.Why == "" {
			panic(fmt.Sprintf("lint: reach.json: rule %s: reach %q, why %q", row.Rule, row.Reach, row.Why))
		}
		out[row.Rule] = r
	}
	return out
})

// ClaimedReach is the reach the Ergo linter declares for name, or false
// for a name it has no rule of. A workspace rule is NoReach here: the Go
// linter has none, and a run loads no workspace.
func ClaimedReach(name string) (Reach, bool) {
	word, err := compiler.LintRuleReach(context.Background(), name)
	switch {
	case err != nil || word == "":
		return 0, false
	case word == "workspace":
		return NoReach, true
	}
	return reachNamed(word)
}

// ReachOf is the reach a proof of the built-in rule name keys on: its row
// in reach.json, else its claim, else (a rule the Ergo linter does not
// have) the program, which TestDeclaredReachHolds holds it to.
func ReachOf(name string) Reach {
	if r, ok := reaches()[name]; ok {
		return r
	}
	if r, ok := ClaimedReach(name); ok {
		return r
	}
	return ProgramReach
}

// Proofs is where a run reads and keeps its rules' proofs.
type Proofs struct {
	Get  func(key string) (string, bool)
	Keep func(key, text string)
	// Fresh reads no proof and still keeps them (--fresh).
	Fresh bool
	// Config is the run's other inputs: the tool and the load's flags.
	Config []string
	// Hits and Pieces count the pieces a proof answered and every piece a
	// rule took a key for; Earlier counts the hits on proofs an earlier
	// request kept (the others are this request's: a file or a package
	// two of its programs load). Dropped says why a stored entry was no
	// proof.
	Hits, Earlier, Pieces int
	Dropped               []string
	kept                  map[string]bool
}

// WithProofs makes c's runs read and keep proofs in p (nil: none).
func (c *Configuration) WithProofs(p *Proofs) { c.proofs = p }

// piece is one key's worth of a rule's run: the passes it runs (unit,
// file) and the digest of what they read.
type piece struct {
	name   string
	digest string
	passes [][2]int
}

// pieces are rule reach r's pieces of in, in the order the run's passes go.
func pieces(r Reach, in Input) []piece {
	var out []piece
	switch r {
	case FileReach:
		for u, unit := range in.Units {
			if !linted(unit) {
				continue
			}
			for i, f := range unit.Files {
				if f.Syntax != nil {
					out = append(out, piece{name: "file " + f.Rel, digest: digestOf(unit.Path, f.Rel, f.Syntax.Src), passes: [][2]int{{u, i}}})
				}
			}
		}
	case PackageReach:
		for u, unit := range in.Units {
			if linted(unit) {
				out = append(out, piece{name: "package " + unit.Path, digest: unitsDigest(closure(in, u)), passes: passesOf(in, u)})
			}
		}
	case ProgramReach:
		var all [][2]int
		var units []Unit
		for u, unit := range in.Units {
			units = append(units, unit)
			if linted(unit) {
				all = append(all, passesOf(in, u)...)
			}
		}
		out = append(out, piece{name: "program", digest: unitsDigest(units), passes: all})
	}
	return out
}

func linted(u Unit) bool { return u.Package != nil && u.Package.Info != nil && !u.Dependency }

func passesOf(in Input, u int) [][2]int {
	var out [][2]int
	for i, f := range in.Units[u].Files {
		if f.Syntax != nil {
			out = append(out, [2]int{u, i})
		}
	}
	return out
}

// closure is unit u and every unit of in it imports, transitively, in
// in's order.
func closure(in Input, u int) []Unit {
	index := map[string]int{}
	for i, unit := range in.Units {
		if unit.Package != nil {
			index[unit.Package.Path] = i
		}
	}
	seen := map[int]bool{u: true}
	work := []int{u}
	for len(work) > 0 {
		unit := in.Units[work[0]]
		work = work[1:]
		if unit.Package == nil {
			continue
		}
		for _, f := range unit.Files {
			if f.Syntax == nil {
				continue
			}
			for _, imp := range unit.Package.ImportsOf(f.Syntax) {
				if imp.Pkg == nil {
					continue
				}
				if j, ok := index[imp.Pkg.Path]; ok && !seen[j] {
					seen[j] = true
					work = append(work, j)
				}
			}
		}
	}
	var out []Unit
	for i, unit := range in.Units {
		if seen[i] {
			out = append(out, unit)
		}
	}
	return out
}

// unitsDigest is the digest of every file of units, each with its
// package's place.
func unitsDigest(units []Unit) string {
	var parts []string
	for _, u := range units {
		parts = append(parts, u.Path, u.Module, strconv.FormatBool(u.Dependency), strconv.Itoa(len(u.Files)))
		for _, f := range u.Files {
			src := "\x00unparsed"
			if f.Syntax != nil {
				src = f.Syntax.Src
			}
			parts = append(parts, f.Rel, src)
		}
	}
	return digestOf(parts...)
}

func digestOf(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// proofText is the stored text of a rule's findings over a piece.
func proofText(digest string, found []Finding) string {
	data, err := json.Marshal(found)
	if err != nil {
		return ""
	}
	return sketchfront.ProofVersion + "\nlint\n" + digest + "\n" + string(data)
}

// readProof is the findings text holds, when it is a lint proof of digest.
func readProof(text, digest string) ([]Finding, error) {
	head := sketchfront.ProofVersion + "\nlint\n" + digest + "\n"
	body, ok := strings.CutPrefix(text, head)
	if !ok {
		return nil, fmt.Errorf("not a lint proof of %s", digest)
	}
	var found []Finding
	if err := json.Unmarshal([]byte(body), &found); err != nil {
		return nil, fmt.Errorf("malformed: %v", err)
	}
	return found, nil
}

// runProved is runRule through c's proofs: each piece of the rule's reach
// whose key holds a proof is answered by it, the others run and, when the
// rule completes, are kept.
func (c *Configuration) runProved(rule *Rule, options any, in Input, shared *runShared) ([]Finding, error) {
	p := c.proofs
	reach := ReachOf(rule.Name)
	if p == nil || in.Change != nil || reach == NoReach {
		return runRule(rule, options, in, shared)
	}
	config := append([]string{reach.String(), fmt.Sprintf("%#v", options)}, p.Config...)
	run := &ruleRun{in: in, shared: shared}
	var found []Finding
	type kept struct{ key, text string }
	var keep []kept
	for _, pc := range pieces(reach, in) {
		key := sketchfront.ProofKey(sketchfront.ProofInput{Kind: "lint", Unit: rule.Name + " " + pc.name, Digest: pc.digest, Config: config})
		p.Pieces++
		if !p.Fresh {
			if text, ok := p.Get(key); ok {
				stored, err := readProof(text, pc.digest)
				if err == nil {
					p.Hits++
					if !p.kept[key] {
						p.Earlier++
					}
					found = append(found, stored...)
					continue
				}
				p.Dropped = append(p.Dropped, fmt.Sprintf("%s over %s: its proof was dropped: %v", rule.Name, pc.name, err))
			}
		}
		got, err := runPasses(rule, options, run, pc.passes)
		if err != nil {
			return nil, err
		}
		found = append(found, got...)
		if text := proofText(pc.digest, got); text != "" {
			keep = append(keep, kept{key, text})
		}
	}
	for _, k := range keep {
		p.Keep(k.key, k.text)
		if p.kept == nil {
			p.kept = map[string]bool{}
		}
		p.kept[k.key] = true
	}
	return found, nil
}
