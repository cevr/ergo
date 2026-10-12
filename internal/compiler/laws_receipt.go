package compiler

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// CanonicalLawSeed is the root seed of a gating receipt. A run under any
// other root seed is exploration: its receipt is written to its own path and
// never gates a build.
const CanonicalLawSeed = "0"

// LawReceipt is one law's discharge record under one target. It maps onto
// the lawful-runtime-contract receipt fields: identity (ID, Law, Provider),
// source revision and target (on the enclosing LawReceipts), seed, outcome
// (Status: tested, refuted, trusted, unresolved), and justifier for trusted
// or unresolved.
type LawReceipt struct {
	ID string `json:"id"`
	// Law is the logical law (contract, type arguments, law); Provider is the
	// subject that discharged it. Seeds derive from Law, so providers of one
	// logical law run the same scenarios.
	Law      string `json:"law"`
	Provider string `json:"provider"`
	// BoundTarget is set for a target-bound provider such as GoRuntime.
	BoundTarget       string `json:"boundTarget,omitempty"`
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

// LawReceipts is the receipt ef test writes beside the source.
type LawReceipts struct {
	SchemaVersion int `json:"schemaVersion"`
	// Revision binds the receipt to the generated program: the user source
	// and the target's bundled interfaces. A build reads only a receipt whose
	// revision is the current one.
	Revision string `json:"revision"`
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

// LawDisagreement is one difference between two targets' receipts.
type LawDisagreement struct {
	// Key is the logical law and provider; a target-bound provider pairs
	// with the other target's bound provider under "<target-bound>".
	Key    string
	Detail string
}

func (d LawDisagreement) String() string { return d.Key + ": " + d.Detail }

// comparisonKey pairs receipts across targets by logical law identity: the
// same provider on both targets, or the two target-bound providers of one
// logical law (GoRuntime on go, EffectRuntime on js).
func comparisonKey(law LawReceipt) string {
	if law.BoundTarget != "" {
		return law.Law + "@<target-bound>"
	}
	return law.Law + "@" + law.Provider
}

// CompareLawReceipts returns each disagreement between two targets' receipts
// of the same source and root seed. Both targets interpret one law plan
// with one generator and shrinker, so any difference in outcome, case count,
// case digest or shrunk counterexample is a refutation of the law suite on
// at least one target, never noise. The failure text is compared as well:
// it is the failure tag ("raised JsonDecodeFailure", "returned false",
// "defect"), not target-specific message text.
func CompareLawReceipts(left, right LawReceipts) []LawDisagreement {
	var out []LawDisagreement
	if left.Source != right.Source {
		return []LawDisagreement{{Key: "*", Detail: "receipts are for different source revisions"}}
	}
	if left.RootSeed != right.RootSeed {
		return []LawDisagreement{{Key: "*", Detail: "receipts use different root seeds"}}
	}
	index := map[string]LawReceipt{}
	for _, law := range right.Laws {
		index[comparisonKey(law)] = law
	}
	keys := []string{}
	for _, law := range left.Laws {
		key := comparisonKey(law)
		keys = append(keys, key)
		other, ok := index[key]
		if !ok {
			out = append(out, LawDisagreement{key, "missing on " + right.Target})
			continue
		}
		field := func(name, a, b string) {
			if a != b {
				out = append(out, LawDisagreement{key, fmt.Sprintf("%s differs (%s %q, %s %q)", name, left.Target, a, right.Target, b)})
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
		if key := comparisonKey(law); !slices.Contains(keys, key) {
			out = append(out, LawDisagreement{key, "missing on " + left.Target})
		}
	}
	return out
}

// RecordDisagreements persists a cross-target disagreement: every law it
// names becomes refuted in the receipt, with the disagreement as its
// failure, so a later build on either target is refused (EF170) instead of
// reading a passing receipt the other target contradicts.
func RecordDisagreements(receipts *LawReceipts, disagreements []LawDisagreement) {
	details := map[string][]string{}
	for _, d := range disagreements {
		details[d.Key] = append(details[d.Key], d.Detail)
	}
	for i := range receipts.Laws {
		law := &receipts.Laws[i]
		found := append(append([]string{}, details[comparisonKey(*law)]...), details["*"]...)
		if len(found) == 0 {
			continue
		}
		law.Status = "refuted"
		law.Failure = "cross-target disagreement (EF172): " + strings.Join(found, "; ")
		if law.Counterexample == "" {
			law.Counterexample = "(none on " + receipts.Target + "; the other target refuted it)"
		}
	}
}

// ProviderComparison groups receipts by logical law. A logical law with
// more than one provider (two codecs for one type; GoRuntime and
// EffectRuntime; a userland provider) lists every provider's outcome. All
// providers of one logical law share its seed, so their scenarios are the
// same: equal case counts give equal digests.
func ProviderComparison(receipts ...LawReceipts) []map[string]any {
	type row struct {
		provider, target, status, digest string
		cases                            int
		seed                             uint32
	}
	rows := map[string][]row{}
	seen := map[string]bool{}
	for _, receipt := range receipts {
		for _, law := range receipt.Laws {
			key := law.Law + "@" + law.Provider + "@" + receipt.Target
			if seen[key] || law.Law == "" {
				continue
			}
			seen[key] = true
			rows[law.Law] = append(rows[law.Law], row{law.Provider, receipt.Target, law.Status, law.Digest, law.Cases, law.Seed})
		}
	}
	laws := []string{}
	for law, list := range rows {
		providers := map[string]bool{}
		for _, r := range list {
			providers[r.provider] = true
		}
		if len(providers) > 1 {
			laws = append(laws, law)
		}
	}
	sort.Strings(laws)
	out := []map[string]any{}
	for _, law := range laws {
		list := rows[law]
		same := true
		byCases := map[int]string{}
		for _, r := range list {
			if r.status == "trusted" || r.status == "unresolved" {
				continue
			}
			if r.seed != list[0].seed {
				same = false
			}
			if digest, ok := byCases[r.cases]; ok && digest != r.digest {
				same = false
			}
			byCases[r.cases] = r.digest
		}
		providers := []map[string]any{}
		for _, r := range list {
			providers = append(providers, map[string]any{"provider": r.provider, "target": r.target, "status": r.status, "cases": r.cases, "seed": r.seed, "digest": r.digest})
		}
		out = append(out, map[string]any{"law": law, "sameScenarios": same, "providers": providers})
	}
	return out
}

// gatingSatisfactions lists, for each satisfaction whose lawfulness some
// evidence in this program rests on, the sites that rest on it: every mint
// and every admission whose index the satisfaction binds.
func (r *Result) gatingSatisfactions() map[*Satisfaction][]string {
	out := map[*Satisfaction][]string{}
	if r.Program == nil || r.Program.semantic == nil {
		return out
	}
	c := r.Program.semantic
	decls := map[string]*EvidenceDecl{}
	for _, d := range r.Program.EvidenceDecls {
		decls[d.Name] = d
	}
	add := func(ref *EvidenceRef, site string) {
		if decl := decls[ref.Name]; decl != nil {
			if s := c.satisfactionFor(decl, ref); s != nil {
				out[s] = append(out[s], site)
			}
		}
	}
	for _, ref := range r.Program.Mints {
		add(ref, "a mint of "+ref.String())
	}
	for _, admission := range r.Program.Admissions {
		add(admission.Ref, "the admission of "+admission.Ref.String())
	}
	for s := range out {
		slices.Sort(out[s])
		out[s] = slices.Compact(out[s])
	}
	return out
}

// LawBuildVerdict decides what ef build does with the gating receipt.
//   - A receipt is current when its revision and target are the build's and
//     its root seed is the canonical one.
//   - A refuted law in a current receipt refuses the build (EF170); a
//     persisted cross-target disagreement is a refuted law.
//   - Evidence rests on laws: when a mint or an admission binds an index
//     whose satisfaction has no current receipt in which every law is tested
//     or trusted, the build is refused (EF174). A build never projects, or
//     brands, evidence whose laws have not passed on its target.
//   - Laws that gate no evidence and have no current receipt are reported
//     (EF173) and the build proceeds.
func (r *Result) LawBuildVerdict(receipts *LawReceipts) (refusal error, notes []string) {
	if !r.runnableLaws() {
		return nil, nil
	}
	gating := r.gatingSatisfactions()
	gatingText := func() string {
		parts := []string{}
		for s, sites := range gating {
			parts = append(parts, s.Subject+" satisfies "+s.Contract+" (for "+strings.Join(sites, ", ")+")")
		}
		sort.Strings(parts)
		return strings.Join(parts, "; ")
	}
	reason := ""
	switch {
	case receipts == nil:
		reason = "no receipt"
	case receipts.Target != r.Target:
		reason = "the receipt is for " + receipts.Target
	case receipts.Revision != r.Revision:
		reason = "the receipt is for another revision"
	case receipts.RootSeed != CanonicalLawSeed:
		reason = "the receipt is from exploration seed " + receipts.RootSeed
	}
	if reason != "" {
		if len(gating) > 0 {
			return fmt.Errorf("EF174 evidence rests on laws with no current passing receipt on %s (%s): %s; run ef test on this target", r.Target, reason, gatingText()), nil
		}
		return nil, []string{"EF173 laws are unresolved for this revision on " + r.Target + " (" + reason + "): run ef test to discharge them"}
	}
	refuted := []string{}
	status := map[string]string{}
	for _, law := range receipts.Laws {
		status[law.ID] = law.Status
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
	missing := []string{}
	for s := range gating {
		for _, instance := range s.Instances {
			if s.Target != "" && s.Target != r.Target {
				continue
			}
			got := status[instance.ID()]
			if got == "" {
				missing = append(missing, instance.ID()+" is absent")
			} else if got != "tested" && got != "trusted" {
				missing = append(missing, instance.ID()+" is "+got)
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("EF174 evidence rests on laws that have not passed on %s: %s; %s", r.Target, strings.Join(missing, ", "), gatingText()), notes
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
