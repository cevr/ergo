package compiler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	Source   string `json:"source"`
	Target   string `json:"target"`
	RootSeed string `json:"rootSeed"`
	// Live records a run under `ef test --live`, which admits live
	// capabilities, so its verdict depends on the host. A build never reads a
	// live receipt as current (review 3, q2).
	Live bool         `json:"live,omitempty"`
	Laws []LawReceipt `json:"laws"`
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

// LawRefutations is the refutation ledger for one set of inputs: the
// source digest and the root seed (L2 adds the toolchain). A refutation is
// a counterexample already established, and another passing sample cannot
// invalidate it, so the ledger only grows while its inputs stay the same:
//   - a single-target run adds its own refutations and never removes one;
//   - a complete run on both targets that disagrees adds its disagreements
//     as refutations that hold on both targets (EF172);
//   - only a complete run on both targets that agrees replaces the ledger,
//     with that run's agreed refutations;
//   - a changed source digest or root seed is new inputs: the old ledger no
//     longer applies. A change to a dependency alone keeps the ledger, which
//     is the conservative side; L2 binds the full input identity (source,
//     dependencies, toolchain).
//
// Every receipt written for these inputs, and every build verdict, applies
// the ledger, so neither can read `tested` for a law it refutes.
type LawRefutations struct {
	SchemaVersion int             `json:"schemaVersion"`
	Source        string          `json:"source"`
	RootSeed      string          `json:"rootSeed"`
	Refutations   []LawRefutation `json:"refutations"`
}

// LawRefutation is one standing refutation.
type LawRefutation struct {
	// Key is the comparison key: the logical law and its provider, or "*"
	// for a disagreement about the whole suite.
	Key string `json:"key"`
	// ID is the law instance on Target, for a single-target refutation.
	ID string `json:"id,omitempty"`
	// Target is where the refutation holds: go, js, or both for a
	// cross-target disagreement.
	Target         string `json:"target"`
	Counterexample string `json:"counterexample,omitempty"`
	Failure        string `json:"failure"`
}

// decodeLawFile decodes exactly one JSON value into out, refusing unknown
// fields and anything after the value. Decoder.More reports only whether
// another array element or object member follows, so a stray `}` or `]`
// after the value passes it; decoding a second value and requiring io.EOF
// refuses every trailing token (review 4, m4).
func decodeLawFile(data []byte, out any, kind string) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	var rest json.RawMessage
	if err := decoder.Decode(&rest); !errors.Is(err, io.EOF) {
		return fmt.Errorf("data after the %s object", kind)
	}
	return nil
}

// DecodeLawReceiptFile reads a receipt file strictly, as a ledger is read
// (review 4, m3): one JSON object of schema 2, with no unknown field and
// nothing after it, naming its revision, source, target and root seed, with
// a laws list whose every entry names its law instance, logical law and
// provider and has a known status. Anything else is an error, which the CLI
// refuses (EF191): `null` or `{}` read as a zero receipt would be stale,
// which a build that gates no evidence admits with only the EF173 note.
func DecodeLawReceiptFile(data []byte) (*LawReceipts, error) {
	var out LawReceipts
	if err := decodeLawFile(data, &out, "receipt"); err != nil {
		return nil, err
	}
	switch {
	case out.SchemaVersion != 2:
		return nil, fmt.Errorf("schemaVersion %d, want 2", out.SchemaVersion)
	case out.Revision == "":
		return nil, fmt.Errorf("no revision")
	case out.Source == "":
		return nil, fmt.Errorf("no source digest")
	case out.Target != "go" && out.Target != "js":
		return nil, fmt.Errorf("target %q, want go or js", out.Target)
	case out.RootSeed == "":
		return nil, fmt.Errorf("no root seed")
	case out.Laws == nil:
		return nil, fmt.Errorf("no laws list")
	}
	for i, law := range out.Laws {
		switch {
		case law.ID == "" || law.Law == "" || law.Provider == "":
			return nil, fmt.Errorf("law %d does not name its instance, logical law and provider", i)
		case !slices.Contains([]string{"tested", "refuted", "trusted", "unresolved"}, law.Status):
			return nil, fmt.Errorf("law %d has status %q, want tested, refuted, trusted or unresolved", i, law.Status)
		case law.BoundTarget != "" && law.BoundTarget != "go" && law.BoundTarget != "js":
			return nil, fmt.Errorf("law %d is bound to %q, want go or js", i, law.BoundTarget)
		case (law.Status == "trusted" || law.Status == "unresolved") && law.Justifier == "":
			return nil, fmt.Errorf("law %d is %s with no justifier", i, law.Status)
		case law.Cases < 0 || law.Digest == "":
			return nil, fmt.Errorf("law %d has no case count or digest", i)
		}
	}
	return &out, nil
}

// DecodeLawRefutations reads a ledger file strictly: one JSON object of
// schema 1, with no unknown field and nothing after it, naming its inputs,
// with every refutation keyed and placed on go, js or both, and a
// single-target one naming its law instance. Anything else is an error,
// which the CLI refuses (EF191) rather than reading as an empty ledger.
func DecodeLawRefutations(data []byte) (*LawRefutations, error) {
	var out LawRefutations
	if err := decodeLawFile(data, &out, "ledger"); err != nil {
		return nil, err
	}
	switch {
	case out.SchemaVersion != 1:
		return nil, fmt.Errorf("schemaVersion %d, want 1", out.SchemaVersion)
	case out.Source == "":
		return nil, fmt.Errorf("no source digest")
	case out.RootSeed == "":
		return nil, fmt.Errorf("no root seed")
	case out.Refutations == nil:
		return nil, fmt.Errorf("no refutations list")
	}
	for i, entry := range out.Refutations {
		switch {
		case entry.Key == "":
			return nil, fmt.Errorf("refutation %d has no key", i)
		case entry.Target != "go" && entry.Target != "js" && entry.Target != "both":
			return nil, fmt.Errorf("refutation %d holds on %q, want go, js or both", i, entry.Target)
		case entry.Target != "both" && entry.ID == "":
			return nil, fmt.Errorf("refutation %d on %s names no law instance", i, entry.Target)
		}
	}
	return &out, nil
}

// ForInputs is the ledger that applies to a run or build of source under
// seed: l when it binds the same inputs, otherwise a fresh, empty ledger.
func (l *LawRefutations) ForInputs(source, seed string) *LawRefutations {
	if l != nil && l.Source == source && l.RootSeed == seed {
		return l
	}
	return &LawRefutations{SchemaVersion: 1, Source: source, RootSeed: seed, Refutations: []LawRefutation{}}
}

func (l *LawRefutations) add(entry LawRefutation) {
	for _, have := range l.Refutations {
		if have.Key == entry.Key && have.Target == entry.Target {
			return
		}
	}
	l.Refutations = append(l.Refutations, entry)
}

// RecordRun adds every law a run refuted on its own target.
func (l *LawRefutations) RecordRun(receipts LawReceipts) {
	for _, law := range receipts.Laws {
		if law.Status == "refuted" {
			l.add(LawRefutation{Key: comparisonKey(law), ID: law.ID, Target: receipts.Target, Counterexample: law.Counterexample, Failure: law.Failure})
		}
	}
}

// RecordDisagreements adds a cross-target disagreement: each law it names
// is refuted on both targets.
func (l *LawRefutations) RecordDisagreements(disagreements []LawDisagreement) {
	details := map[string][]string{}
	keys := []string{}
	for _, d := range disagreements {
		if details[d.Key] == nil {
			keys = append(keys, d.Key)
		}
		details[d.Key] = append(details[d.Key], d.Detail)
	}
	for _, key := range keys {
		l.add(LawRefutation{Key: key, Target: "both", Failure: "cross-target disagreement (EF172): " + strings.Join(details[key], "; ")})
	}
}

// standing returns the refutations that hold for law on target.
func (l *LawRefutations) standing(law LawReceipt, target string) []LawRefutation {
	out := []LawRefutation{}
	if l == nil {
		return out
	}
	for _, entry := range l.Refutations {
		if (entry.Key == comparisonKey(law) || entry.Key == "*") && (entry.Target == target || entry.Target == "both") {
			out = append(out, entry)
		}
	}
	return out
}

// Apply marks refuted every law of receipts that a standing refutation for
// the same inputs covers, and returns the IDs it changed. It is a no-op for
// receipts of other inputs.
func (l *LawRefutations) Apply(receipts *LawReceipts) []string {
	changed := []string{}
	if l == nil || l.Source != receipts.Source || l.RootSeed != receipts.RootSeed {
		return changed
	}
	for i := range receipts.Laws {
		law := &receipts.Laws[i]
		found := l.standing(*law, receipts.Target)
		if len(found) == 0 || law.Status == "refuted" && strings.HasPrefix(law.Failure, found[0].Failure) {
			continue
		}
		failures := []string{}
		for _, entry := range found {
			failures = append(failures, entry.Failure)
		}
		if law.Status != "refuted" {
			changed = append(changed, law.ID)
		}
		law.Status = "refuted"
		law.Failure = strings.Join(failures, "; ")
		if law.Counterexample == "" || found[0].Counterexample != "" {
			law.Counterexample = found[0].Counterexample
		}
		if law.Counterexample == "" {
			law.Counterexample = "(none on " + receipts.Target + "; the other target refuted it)"
		}
	}
	return changed
}

// crossTarget reports the standing cross-target refutations that cover
// receipts' laws on their target.
func (l *LawRefutations) crossTarget(receipts *LawReceipts) []string {
	out := []string{}
	if l == nil || l.Source != receipts.Source || l.RootSeed != receipts.RootSeed {
		return out
	}
	for _, law := range receipts.Laws {
		for _, entry := range l.standing(law, receipts.Target) {
			if entry.Target == "both" {
				out = append(out, law.ID)
				break
			}
		}
	}
	return out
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
// and every admission whose index the satisfaction binds. Every satisfaction
// that binds an index gates it, not the first one declared.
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
			for _, s := range c.satisfactionsFor(decl, ref, r.Target) {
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
//   - Before any of this, the refutation ledger for the current source and
//     the canonical seed is read on its own: a standing refutation on this
//     target refuses the build whatever the receipt says (EF172 for a
//     cross-target disagreement, EF170 otherwise), so a later single-target
//     run, a deleted receipt or a stale one cannot clear it.
func (r *Result) LawBuildVerdict(receipts *LawReceipts, ledger *LawRefutations) (refusal error, notes []string) {
	if !r.runnableLaws() {
		return nil, nil
	}
	if ledger != nil && ledger.Source == r.UserSourceDigest() && ledger.RootSeed == CanonicalLawSeed {
		cross, own := []string{}, []string{}
		for _, entry := range ledger.Refutations {
			switch entry.Target {
			case "both":
				cross = append(cross, entry.Key+" ("+entry.Failure+")")
			case r.Target:
				own = append(own, entry.ID+" at "+entry.Counterexample)
			}
		}
		if len(cross) > 0 {
			return fmt.Errorf("EF172 a cross-target refutation stands for this source digest: %s; a single-target run never clears it, only an agreeing ef test --target both on the same inputs or a changed source digest does", strings.Join(cross, "; ")), nil
		}
		if len(own) > 0 {
			return fmt.Errorf("EF170 refuted laws refuse the build: %s; the refutation stands for this source digest until an agreeing ef test --target both on the same inputs", strings.Join(own, "; ")), nil
		}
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
		reason = "the receipt is for another revision (source and dependencies)"
	case receipts.RootSeed != CanonicalLawSeed:
		reason = "the receipt is from exploration seed " + receipts.RootSeed
	case receipts.Live:
		reason = "the receipt is from ef test --live, whose live capabilities make the verdict depend on the host"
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
				// Unreachable through the checker, which never lets a
				// satisfaction bound elsewhere gate evidence here (EF181).
				// A skipped obligation is a refusal, never a discharge.
				missing = append(missing, instance.ID()+" is bound to "+s.Target+" and never runs on "+r.Target)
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
