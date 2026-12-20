package stage0front

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/report"
	"github.com/cevr/ergo/internal/stage0/lawcache"
	"github.com/cevr/ergo/internal/stage0/lower"
)

// Proofs (AFFECTED-BY-DEFAULT; owner, 2026-11-29: "it only runs that which
// was changed by default"). A proof is a pass a run printed, kept in the
// shared verdict store (lawcache, the one every lane and command reads)
// under the key of the full input of its verdict (ProofKey). `ergo test`
// reads proofs by default: an obligation whose key holds a proof is not
// run again, and its stored line is printed with the proof that answered
// it. Only a pass is a proof; a failure, a skip or a defect is never kept.
//
// ProofKey is the one key of every kind of proof (a test, a law run; the
// formatter, the linter and the checker take it too): the kind, the unit
// (a package and a label), the unit's semantic digest (lower.ProofReach:
// every declaration whose edit can change the verdict, across packages),
// the surface (the bytes of every file beside the declarations the verdict
// reads: bindings, assets, the module's own files), and the
// configuration (the flags that change a verdict, the toolchain, the
// environment). The tool's own identity is the store's: an entry of
// another compiler is another file (lawcache.Store).

// ProofVersion names the key's parts and the encoding of a stored proof:
// a change of either makes every proof a miss.
const ProofVersion = "ergo-proof/1"

// ProofInput is the full input of one verdict.
type ProofInput struct {
	// Kind is the kind of verdict: "test" or "law".
	Kind string
	// Unit is the verdict's place: a package's import path and a label.
	Unit string
	// Digest is the unit's semantic digest (lower.ProofReach.Digest).
	Digest string
	// Surface is the digest of the files beside its declarations.
	Surface string
	// Config are the verdict's other inputs, in a fixed order: its flags,
	// the toolchain and the environment.
	Config []string
}

// ProofKey is the store's key of a proof of in: every part framed by its
// length, so two inputs that differ in any part have different keys.
func ProofKey(in ProofInput) string {
	parts := []string{ProofVersion, in.Kind, in.Unit, in.Digest, in.Surface, strconv.Itoa(len(in.Config))}
	return lawcache.Key(append(parts, in.Config...)...)
}

// The reach of each kind is one function: what its verdict reads, and
// nothing else, so a change outside it cannot change the verdict.
//
//   - test and law: Analysis.ProofPlan (lower.ProofReach).
//   - fmt: FormatProof, the file's bytes alone; the formatter is
//     syntax-only (it reads no other file and no package).
//   - check: CheckProof, the package's own source; the imports' bodies
//     when its answer holds an obligation (cmd/ergo checkcut.go keeps
//     those beside the proof). Its static half is the check of every run
//     (a package with a diagnostic now takes no proof), so no import's
//     interface is in it.

// FormatProof is the input of "source is formatted" (`ergo fmt`): its
// bytes, by the formatter's digest, and tool, the formatter's identity.
func FormatProof(source, tool string) ProofInput {
	return ProofInput{Kind: "fmt", Digest: report.FormatDigest(source), Config: []string{tool}}
}

// CheckProof is the input of a package's check answer (`ergo check`):
// unit names the package and its folder, source is its source
// fingerprint, and config the request's options, environment and tool.
func CheckProof(unit, source string, config []string) ProofInput {
	return ProofInput{Kind: "check", Unit: unit, Digest: source, Config: config}
}

// proofIndexKey is the key of a unit's last kept proof's reach (ProofIndex):
// the unit alone, so a miss can name what changed since.
func proofIndexKey(kind, unit string) string {
	return lawcache.Key(ProofVersion, "index", kind, unit)
}

// Obligation is one test block or law run of a package, as a proof keys
// it and as the runners name it.
type Obligation struct {
	// Kind is "test" or "law".
	Kind string
	// Label is the obligation's name across tools: "test NAME" or the law
	// run's label ("law TITLE…", lower.RunTarget.Label).
	Label string
	// Line is the name its verdict line prints after "ok " and "FAIL ",
	// and the name the evaluator's selection takes (eval.Budget.Select).
	Line string
	// Native is the name the test binary's --select takes: a test's name,
	// a law's title (every run of the law).
	Native string
	// Proof is its digest, its reach and its test grant.
	Proof lower.ProofReach
}

// ProofPlan is the test blocks and the law runs of a's root package, in
// run order, when they are every verdict line its run prints; else why
// not, and the run is not split by proofs: a package with an instance
// check, a postcondition, an imported law, a law that runs no binding or
// a machine's search prints lines no obligation names.
func (a Analysis) ProofPlan(admitted string) ([]Obligation, string) {
	pkg := a.rootPackage()
	if pkg == nil {
		return nil, "the package does not check"
	}
	unit, err := analysisUnit(a, admitted)
	if err != nil {
		return nil, err.Error()
	}
	plan := lower.TestLinesOf(unit)
	if !plan.Plain {
		return nil, "its run prints lines no test or law run names (an instance check, a postcondition, an imported law, a skip or a search)"
	}
	memo := lower.NewDigests()
	foreign := foreignKeys(a, nil)
	var out []Obligation
	for _, t := range pkg.Tests {
		out = append(out, Obligation{Kind: "test", Label: lower.TestLabel(t), Line: t.Name, Native: t.Name, Proof: lower.TestProof(memo, pkg, t, foreign)})
	}
	for _, t := range lower.RunTargets(pkg) {
		out = append(out, Obligation{Kind: "law", Label: t.Label, Line: t.Label, Native: t.Law.Title(pkg), Proof: t.Proof(memo, pkg, foreign)})
	}
	return proofsPairLines(out, plan.Names)
}

// proofsPairLines is out in the order of names, the run's verdict lines,
// each obligation paired with its line by name (the names are unique: a
// plain plan has no two runs of one label). RunTargets lists the law runs
// in the checker's order and the runner prints them in canonical order,
// so the two orders differ while every obligation runs; only a name on
// one side and not the other refuses the split, and the reason names it.
func proofsPairLines(out []Obligation, names []string) ([]Obligation, string) {
	byLine := make(map[string]Obligation, len(out))
	for _, o := range out {
		byLine[o.Line] = o
	}
	paired := make([]Obligation, 0, len(names))
	for _, name := range names {
		o, ok := byLine[name]
		if !ok {
			return nil, "its run prints " + strconv.Quote(name) + ", which no obligation names"
		}
		delete(byLine, name)
		paired = append(paired, o)
	}
	for _, o := range out {
		if _, ok := byLine[o.Line]; ok {
			return nil, "its obligation " + strconv.Quote(o.Line) + " is no line of its run"
		}
	}
	if len(paired) != len(out) {
		return nil, "two of its obligations name one line"
	}
	return paired, ""
}

// Proof is a stored pass: the inputs it was kept at and the verdict line
// the run printed, its runner's mark cut, with the lines that continue it.
type Proof struct {
	Digest  string
	Surface string
	Line    string
}

// Encode is the proof's stored text.
func (p Proof) Encode() string {
	return ProofVersion + "\n" + p.Digest + "\n" + p.Surface + "\n" + p.Line
}

// DecodeProof reads the stored text of a proof kept under in's key. A text
// of another version, or one whose inputs are not in's, is no proof: the
// error says why, and the caller runs the obligation.
func DecodeProof(text string, in ProofInput) (Proof, error) {
	version, rest, ok := strings.Cut(text, "\n")
	if !ok || version != ProofVersion {
		return Proof{}, fmt.Errorf("unknown version %q", version)
	}
	parts := strings.SplitN(rest, "\n", 3)
	if len(parts) != 3 || !strings.HasPrefix(parts[2], "ok ") {
		return Proof{}, fmt.Errorf("malformed entry")
	}
	p := Proof{Digest: parts[0], Surface: parts[1], Line: parts[2]}
	if p.Digest != in.Digest || p.Surface != in.Surface {
		return Proof{}, fmt.Errorf("its inputs are not the key's")
	}
	return p, nil
}

// KeepProof keeps p under in's key in store, and the reach of o as the
// unit's index, so that a later miss can name what changed.
func KeepProof(store *lawcache.Store, in ProofInput, o Obligation, p Proof) {
	store.Keep(ProofKey(in), p.Encode())
	var b strings.Builder
	b.WriteString(ProofVersion + "\n" + in.Digest + "\n" + in.Surface + "\n")
	for _, d := range o.Proof.Reach {
		b.WriteString(d.Key + "\t" + textHash(d.Text) + "\n")
	}
	store.Keep(proofIndexKey(in.Kind, in.Unit), b.String())
}

// ProofIndex is the reach of the unit's last kept proof, each declaration
// with the hash of its tokens, and its digest and surface; ok is false when
// none is kept.
type ProofIndex struct {
	Digest, Surface string
	Reach           map[string]string
	Order           []string
}

// ReadProofIndex is the index of in's unit in store.
func ReadProofIndex(store *lawcache.Store, kind, unit string) (ProofIndex, bool) {
	text, ok := store.Get(proofIndexKey(kind, unit))
	if !ok {
		return ProofIndex{}, false
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) < 3 || lines[0] != ProofVersion {
		return ProofIndex{}, false
	}
	idx := ProofIndex{Digest: lines[1], Surface: lines[2], Reach: map[string]string{}}
	for _, l := range lines[3:] {
		k, h, ok := strings.Cut(l, "\t")
		if !ok {
			return ProofIndex{}, false
		}
		idx.Reach[k] = h
		idx.Order = append(idx.Order, k)
	}
	return idx, true
}

// Changed is the first declaration of reach whose tokens changed since the
// index was kept or that it newly reaches ("changed", "new"), else one it
// no longer reaches ("gone"); "" when the reach is the same.
func (idx ProofIndex) Changed(reach []lower.ReachedDecl) (lower.ReachedDecl, string) {
	now := map[string]bool{}
	for _, d := range reach {
		now[d.Key] = true
		h, had := idx.Reach[d.Key]
		switch {
		case !had:
			return d, "new"
		case h != textHash(d.Text):
			return d, "changed"
		}
	}
	for _, k := range idx.Order {
		if !now[k] {
			return lower.ReachedDecl{Key: k}, "gone"
		}
	}
	return lower.ReachedDecl{}, ""
}

func textHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:12])
}

// LineName is the obligation of obligations whose verdict line line is
// ("ok NAME", "ok NAME (…)", "FAIL NAME …"), by the longest name that
// matches; "" when none does.
func LineName(line string, obligations []Obligation) string {
	rest, ok := strings.CutPrefix(line, "ok ")
	if !ok {
		if rest, ok = strings.CutPrefix(line, "FAIL "); !ok {
			return ""
		}
	}
	best := ""
	for _, o := range obligations {
		if after, ok := strings.CutPrefix(rest, o.Line); ok && (after == "" || strings.HasPrefix(after, " (") || strings.HasPrefix(after, ":")) && len(o.Line) > len(best) {
			best = o.Line
		}
	}
	return best
}

// PassedLines are the verdict lines of out that passed, by the
// obligation's Line, each with its runner's mark cut and with the lines
// that continue it (indented). A test's line a store answered
// (StoredMark) is no run, and no proof is made of it; a law run's is the
// verdict store's, whose key is the run's digest (lower.RunTarget.Proof
// walks what it walks), so it is one.
func PassedLines(out string, obligations []Obligation) map[string]string {
	kinds := map[string]string{}
	for _, o := range obligations {
		kinds[o.Line] = o.Kind
	}
	lines := strings.Split(out, "\n")
	got := map[string]string{}
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "ok ") {
			continue
		}
		name := LineName(lines[i], obligations)
		if name == "" {
			continue
		}
		line := lines[i]
		stored := strings.HasSuffix(line, StoredMark)
		line = strings.TrimSuffix(strings.TrimSuffix(line, EvaluatedMark), StoredMark)
		for i+1 < len(lines) && strings.HasPrefix(lines[i+1], "\t") {
			i++
			line += "\n" + lines[i]
		}
		if stored && kinds[name] != "law" {
			continue
		}
		got[name] = line
	}
	return got
}
