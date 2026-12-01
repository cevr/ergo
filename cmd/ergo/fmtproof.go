package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/cevr/ergo/internal/report"
	"github.com/cevr/ergo/internal/stage0/lawcache"
	"github.com/cevr/ergo/internal/stage0front"
)

// Proofs of `ergo fmt` and `ergo check` (AFFECTED-BY-DEFAULT items 7-11;
// docs/testing.md, "What ergo fmt and ergo check skip"). They take the
// one key of every proof (stage0front.ProofKey) and the shared verdict
// store `ergo test`'s proofs live in.
//
// A fmt proof says "these bytes are formatted": its reach is the file
// alone (stage0front.FormatProof), since the formatter is syntax-only. A
// file whose bytes hold a proof is not formatted again: its result is
// the unchanged source, as the formatter would answer. Only an unchanged
// file is kept; a file the run rewrote is proved by the next run. A kept
// entry that is not a fmt proof of its own bytes is dropped, said and
// formatted. --fresh reads no proof and still keeps them.

// proofTool is the tool identity in the key of a proof of kind beside
// the store's (which is per compiler): the formatter's for fmt. A test
// replaces it to stand for a new tool version.
var proofTool = func(kind string) string {
	if kind == "fmt" {
		return stage0front.FormatterIdentity
	}
	return ""
}

// fmtProofs are one `ergo fmt` request's proofs.
type fmtProofs struct {
	store *lawcache.Store
	fresh bool
	// hits, files and dropped are the account the run prints.
	hits, files int
	dropped     []string
}

// startFmtProofs is the request's proofs; nil when the store is off.
func startFmtProofs(fresh bool) *fmtProofs {
	store := lawStore()
	if store == nil {
		return nil
	}
	return &fmtProofs{store: store, fresh: fresh}
}

// fmtProofText is the stored text of the proof of in.
func fmtProofText(in stage0front.ProofInput) string {
	return stage0front.ProofVersion + "\nfmt\n" + in.Digest + "\n"
}

// formatted is the formatter's answer for source, at path, and the key of
// the proof it comes from: false when no proof answers.
func (p *fmtProofs) formatted(path, source string) (report.FormatResult, string, bool) {
	if p == nil {
		return report.FormatResult{}, "", false
	}
	p.files++
	if p.fresh {
		return report.FormatResult{}, "", false
	}
	in := stage0front.FormatProof(source, proofTool("fmt"))
	key := stage0front.ProofKey(in)
	text, ok := p.store.Get(key)
	if !ok {
		return report.FormatResult{}, "", false
	}
	if text != fmtProofText(in) {
		p.dropped = append(p.dropped, fmt.Sprintf("%s: its proof was dropped: not a fmt proof of %s", path, in.Digest))
		return report.FormatResult{}, "", false
	}
	p.hits++
	return report.FormatResult{SchemaVersion: report.FormatterSchemaVersion, InputDigest: in.Digest, OutputDigest: in.Digest, Text: source}, key, true
}

// keep keeps the proof that source, which the formatter left unchanged,
// is formatted.
func (p *fmtProofs) keep(source string, result report.FormatResult) {
	if p == nil || result.Changed {
		return
	}
	in := stage0front.FormatProof(source, proofTool("fmt"))
	p.store.Keep(stage0front.ProofKey(in), fmtProofText(in))
}

// report says on w what the run skipped and each dropped proof, when
// any was skipped or dropped.
func (p *fmtProofs) report(w io.Writer) {
	if p == nil || p.hits == 0 && len(p.dropped) == 0 {
		return
	}
	fmt.Fprintf(w, "ergo fmt: %d of %d files proved formatted and skipped (--fresh formats every one)\n", p.hits, p.files)
	for _, d := range p.dropped {
		fmt.Fprintln(w, "ergo fmt: "+strings.TrimSpace(d))
	}
}
