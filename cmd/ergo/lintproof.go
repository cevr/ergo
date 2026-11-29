package main

import (
	"fmt"
	"io"

	"ergo.local/prototype/internal/sketch/lawcache"
	"ergo.local/prototype/internal/sketch/lint"
)

// Proofs of `ergo lint` and `ergo fix` (AFFECTED-BY-DEFAULT; docs/testing.md,
// "What ergo lint and ergo fix skip"). Each built-in rule's findings over
// one piece of its reach (internal/sketch/lint, reach.go: a file, a
// package and its imports, or the program) are kept in the shared verdict
// store under sketchfront.ProofKey, with the rule, its options, the tool
// and the load's target; a piece whose key holds them is not linted again.
// --fresh reads no proof and still keeps them.

// lintProofs are one request's proofs, across the packages it lints.
type lintProofs struct {
	store  *lawcache.Store
	proofs *lint.Proofs
}

// startLintProofs is the request's proofs; nil when the store is off.
func startLintProofs(opts fileOptions) *lintProofs {
	store := lawStore()
	if store == nil {
		return nil
	}
	return &lintProofs{store: store, proofs: &lint.Proofs{
		Get:    store.Get,
		Keep:   store.Keep,
		Fresh:  opts.fresh,
		Config: []string{proofTool("lint"), opts.target, opts.platform.String()},
	}}
}

// attach makes conf's runs read and keep the request's proofs.
func (p *lintProofs) attach(conf *lint.Configuration) {
	if p != nil {
		conf.WithProofs(p.proofs)
	}
}

// report prints the request's account on w: how many pieces a proof
// answered, and each stored entry that was no proof.
// lintAccounted, when set, is told each request's proofs (a test's hook).
var lintAccounted func(*lint.Proofs)

func (p *lintProofs) report(w io.Writer, command string) {
	if p != nil && lintAccounted != nil {
		lintAccounted(p.proofs)
	}
	if p == nil || p.proofs.Pieces == 0 {
		return
	}
	for _, d := range p.proofs.Dropped {
		fmt.Fprintf(w, "ergo %s: %s\n", command, d)
	}
	fresh := ""
	if p.proofs.Fresh {
		fresh = " (--fresh lints every one)"
	}
	fmt.Fprintf(w, "ergo %s: %d of %d rule runs proved and skipped, %d linted%s\n", command, p.proofs.Hits, p.proofs.Pieces, p.proofs.Pieces-p.proofs.Hits, fresh)
}
