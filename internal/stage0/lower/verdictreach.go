package lower

import (
	"slices"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Reach of a test's and a law run's verdict (`ergo test --affected`,
// CI-SELECT CS-AFFECTED). A test block's digest follows TargetDigest's
// rule: the test's declaration, every function, type and package let it
// reaches at any depth and in any package, the types of its parameters,
// and the generators of every type reached, each by its tokens (no
// position, space or comment). Reach lists those declarations, so a
// reader can name the one whose edit changed a digest.

// ReachedDecl is one declaration a verdict reads: its key (kind, package
// path and name, "func ergo.local/m/lib.tally"), its token text, its
// package and its node.
type ReachedDecl struct {
	Key  string
	Text string
	Pkg  *check.Package
	Node syntax.Node
}

// Position is the declaration's file name and 1-based line, from the file
// of its package that holds it; "" and 0 when no file does.
func (r ReachedDecl) Position() (string, int) {
	if r.Pkg == nil || r.Node == nil {
		return "", 0
	}
	for _, f := range r.Pkg.Files() {
		for _, decl := range f.Decls {
			if syntax.Node(decl) == r.Node && int(r.Node.Pos()) <= len(f.Src) && r.Node.Pos() >= 0 {
				return f.Name, strings.Count(f.Src[:r.Node.Pos()], "\n") + 1
			}
		}
	}
	return "", 0
}

// TestLabel is the name the report gives the test t: `test NAME`.
func TestLabel(t *check.Test) string { return "test " + t.Name }

// TestDigest is the digest of every input of the test t's verdict in the
// test build of pkg.
func TestDigest(pkg *check.Package, t *check.Test) string {
	return testWalk(pkg, t).sum(pkg, nil)
}

// TestReach is the declarations TestDigest reads, in walk order, each
// once.
func TestReach(pkg *check.Package, t *check.Test) []ReachedDecl {
	d := testWalk(pkg, t)
	d.generators(pkg)
	return d.nodes
}

// Reach is the declarations t.Digest reads, in walk order, each once.
func (t RunTarget) Reach(pkg *check.Package) []ReachedDecl {
	var d *digester
	if t.Context != nil {
		d, _ = contextWalk(nil, t.Law, *t.Context)
	} else {
		d, _ = targetWalk(nil, t.Law, t.Binding)
	}
	d.generators(pkg)
	return d.nodes
}

// ProofReach is what a stored proof of a test's or a law run's verdict
// rests on (ergo test's default run, cmd/ergo affected.go): its digest,
// the declarations the digest reads, and Ambient, the test grant a
// context it builds holds, which no digest covers.
//
// The digest follows TestDigestIn's and RunTarget.DigestIn's walks with
// two more edges, so that every declaration whose edit can change the
// verdict is in it: the code a value reaches with no name in the source
// (the derived walk, which TargetDigest already takes and TestDigest does
// not), and the named contexts a reached declaration's with builds, each
// with its declaration, its provider expressions and the contexts it
// embeds. It is not the ledger's digest, and no ledger reads it.
type ProofReach struct {
	Digest string
	Reach  []ReachedDecl
	// Ambient is "TestAmbient" or "TestLoopback" when a context the
	// verdict builds takes the test runner's grant (a fresh folder, the
	// loopback network), with the context's name; "" when none does.
	Ambient string
}

// TestProof is the ProofReach of the test t of pkg, read through the
// memo m with the foreign keys keys.
func TestProof(m *Digests, pkg *check.Package, t *check.Test, keys ForeignKeys) ProofReach {
	d := newDigesterIn(m)
	d.derived = true
	if t.Decl != nil {
		d.decl("test "+d.names.Of(pkg)+"."+t.Name, pkg, t.Decl)
	} else {
		d.decls["test "+t.Name] = true
	}
	for _, p := range t.Params {
		if n, ok := p.Type.(*check.Named); ok {
			d.typ(n.Obj)
		}
	}
	return d.proof(pkg, nil, keys)
}

// Proof is the ProofReach of the run t of pkg, read through the memo m
// with the foreign keys keys.
func (t RunTarget) Proof(m *Digests, pkg *check.Package, keys ForeignKeys) ProofReach {
	var d *digester
	var slots []string
	if t.Context != nil {
		d, slots = contextWalk(m, t.Law, *t.Context)
	} else {
		d, slots = targetWalk(m, t.Law, t.Binding)
	}
	return d.proof(pkg, slots, keys)
}

// proof closes the walk over the generators of the types it reached and
// the named contexts its declarations build, to a fixpoint, and sums it.
func (d *digester) proof(pkg *check.Package, slots []string, keys ForeignKeys) ProofReach {
	for scanned := 0; ; {
		d.generators(pkg)
		if scanned == len(d.nodes) {
			break
		}
		for ; scanned < len(d.nodes); scanned++ {
			n := d.nodes[scanned]
			for _, c := range contextsBuilt(n.Pkg, n.Node) {
				d.context(c)
			}
		}
	}
	var grants []string
	for k := range d.seen {
		if c, ok := k.(*check.Context); ok {
			switch {
			case c.TestAmbient != nil:
				grants = append(grants, "TestAmbient (context "+c.Name+")")
			case c.TestLoopback != nil:
				grants = append(grants, "TestLoopback (context "+c.Name+")")
			}
		}
	}
	slices.Sort(grants)
	digest := d.withForeign(d.sum(pkg, slots), keys)
	return ProofReach{Digest: digest, Reach: d.nodes, Ambient: strings.Join(grants, ", ")}
}

// contextsBuilt are the named contexts the declaration n of p builds or
// names: each with's contexts, and each name that resolves to a context
// (an embedding, a context made a value).
func contextsBuilt(p *check.Package, n syntax.Node) []*check.Context {
	if p == nil || p.Info == nil || n == nil {
		return nil
	}
	var out []*check.Context
	syntax.Inspect(n, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.CallExpr:
			for w := p.Info.Withs[n]; w != nil; w = w.Next {
				out = append(out, w.Contexts...)
			}
		case *syntax.Ident:
			if c, ok := p.Info.Uses[n].(*check.Context); ok {
				out = append(out, c)
			}
		}
		return true
	})
	return out
}

func testWalk(pkg *check.Package, t *check.Test) *digester {
	d := newDigester()
	if t.Decl != nil {
		d.decl("test "+d.names.Of(pkg)+"."+t.Name, pkg, t.Decl)
	} else {
		d.decls["test "+t.Name] = true
	}
	for _, p := range t.Params {
		if n, ok := p.Type.(*check.Named); ok {
			d.typ(n.Obj)
		}
	}
	return d
}
