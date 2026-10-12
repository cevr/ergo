package compiler

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// LawReceipt is one law's discharge record under one target. It maps onto
// the lawful-runtime-contract receipt fields: identity (ID), source revision
// and target (on the enclosing LawReceipts), seed, outcome (Status: tested,
// refuted, trusted, unresolved), and justifier for trusted or unresolved.
type LawReceipt struct {
	ID                string `json:"id"`
	Status            string `json:"status"`
	Justifier         string `json:"justifier,omitempty"`
	Seed              uint32 `json:"seed"`
	Cases             int    `json:"cases"`
	Digest            string `json:"digest"`
	Original          string `json:"original,omitempty"`
	Counterexample    string `json:"counterexample,omitempty"`
	Failure           string `json:"failure,omitempty"`
	ShrinkEvaluations int    `json:"shrinkEvaluations"`
}

// LawReceipts is the receipt ef test writes beside its test binary.
type LawReceipts struct {
	SchemaVersion int    `json:"schemaVersion"`
	Revision      string `json:"revision"`
	// Source is the digest of the .ef source text. Revision also covers
	// target-specific bundled interfaces, so targets compare by Source.
	Source   string       `json:"source"`
	Target   string       `json:"target"`
	RootSeed string       `json:"rootSeed"`
	Laws     []LawReceipt `json:"laws"`
}

// HasLaws reports whether the checked program declares any law instance.
func (r *Result) HasLaws() bool { return r.runnableLaws() }

// DecodeLawReceipts reads the `laws` array of a test report.
func DecodeLawReceipts(raw any) ([]LawReceipt, error) {
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var out []LawReceipt
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CompareLawReceipts returns each disagreement between two targets' receipts
// of the same revision and root seed. Both targets interpret one law plan
// with one generator and shrinker, so any difference in outcome, case count,
// case digest or shrunk counterexample is a refutation of the law suite on
// at least one target, never noise. The failure text is compared as well:
// it is the failure tag ("raised JsonDecodeFailure", "returned false",
// "defect"), not target-specific message text.
func CompareLawReceipts(left, right LawReceipts) []string {
	var out []string
	if left.Source != right.Source {
		return []string{"receipts are for different source revisions"}
	}
	if left.RootSeed != right.RootSeed {
		return []string{"receipts use different root seeds"}
	}
	index := map[string]LawReceipt{}
	for _, law := range right.Laws {
		index[law.ID] = law
	}
	ids := []string{}
	for _, law := range left.Laws {
		ids = append(ids, law.ID)
		other, ok := index[law.ID]
		if !ok {
			out = append(out, law.ID+": missing on "+right.Target)
			continue
		}
		field := func(name, a, b string) {
			if a != b {
				out = append(out, fmt.Sprintf("%s: %s differs (%s %q, %s %q)", law.ID, name, left.Target, a, right.Target, b))
			}
		}
		field("status", law.Status, other.Status)
		field("seed", fmt.Sprint(law.Seed), fmt.Sprint(other.Seed))
		field("cases", fmt.Sprint(law.Cases), fmt.Sprint(other.Cases))
		field("digest", law.Digest, other.Digest)
		field("counterexample", law.Counterexample, other.Counterexample)
		field("failure", law.Failure, other.Failure)
	}
	for _, law := range right.Laws {
		if !slices.Contains(ids, law.ID) {
			out = append(out, law.ID+": missing on "+left.Target)
		}
	}
	return out
}

// LawBuildVerdict decides what ef build does with the current receipt: a
// refuted law of this revision refuses the build; a missing or stale
// receipt, or an unresolved law, is reported and the build proceeds, since
// the build then rests on unresolved laws and the report names them.
func (r *Result) LawBuildVerdict(receipts *LawReceipts) (refusal error, notes []string) {
	if !r.runnableLaws() {
		return nil, nil
	}
	if receipts == nil || receipts.Revision != r.Revision || receipts.Target != r.Target {
		return nil, []string{"EF173 laws are unresolved for this revision on " + r.Target + ": run ef test to discharge them"}
	}
	refuted := []string{}
	for _, law := range receipts.Laws {
		switch law.Status {
		case "refuted":
			refuted = append(refuted, law.ID+" at "+law.Counterexample)
		case "unresolved":
			notes = append(notes, "EF173 law "+law.ID+" is unresolved: "+law.Justifier)
		}
	}
	if len(refuted) > 0 {
		return fmt.Errorf("EF170 refuted laws refuse the build: %s", strings.Join(refuted, "; ")), notes
	}
	return nil, notes
}

// UserSourceDigest is the digest of the checked .ef source text.
func (r *Result) UserSourceDigest() string {
	for _, source := range r.Sources {
		if source.ID == userSourceID {
			return source.Digest
		}
	}
	return ""
}
