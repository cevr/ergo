package lintpacks

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	sdk "ergo.local/prototype/lint"
)

// PackRunner runs one selected pack over a snapshot.
type PackRunner func(ctx context.Context, conf *sdk.Configuration, namespace string, snapshot *sdk.Snapshot, options sdk.RunOptions) (sdk.Report, error)

// ConfigDoc holds pack selections, qualified extends, and qualified rule settings read from ergo.lint.json.
type ConfigDoc struct {
	Version int
	Packs   []sdk.PackSelection
	Extends []string
	Rules   map[string]sdk.RuleConfig
	Dir     string
	RawJSON []byte
}

// ParseConfigMeta decodes pack selections, qualified extends, and qualified rule settings from JSON.
func ParseConfigMeta(data []byte, dir string) (ConfigDoc, error) {
	doc := ConfigDoc{Version: ConfigVersion, Dir: dir, RawJSON: data, Rules: map[string]sdk.RuleConfig{}}
	if len(data) == 0 {
		return doc, nil
	}
	var raw struct {
		Version int                        `json:"version"`
		Packs   []sdk.PackSelection        `json:"packs"`
		Extends []string                   `json:"extends"`
		Rules   map[string]json.RawMessage `json:"rules"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return ConfigDoc{}, err
	}
	doc.Version = raw.Version
	doc.Packs = raw.Packs
	for _, p := range raw.Extends {
		if Qualified(p) {
			doc.Extends = append(doc.Extends, p)
		}
	}
	for name, val := range raw.Rules {
		if !Qualified(name) {
			continue
		}
		var word string
		if err := json.Unmarshal(val, &word); err == nil {
			doc.Rules[name] = sdk.RuleConfig{Severity: sdk.Severity(word)}
			continue
		}
		var obj sdk.RuleConfig
		if err := json.Unmarshal(val, &obj); err != nil {
			return ConfigDoc{}, fmt.Errorf("rule %s: %w", name, err)
		}
		doc.Rules[name] = obj
	}
	return doc, nil
}

// Qualified reports a namespace/rule or namespace/preset identifier.
func Qualified(name string) bool { return strings.Contains(name, "/") }

// PackSet holds loaded external rule packs and their validated SDK configuration.
type PackSet struct {
	selected []sdk.SelectedPack
	config   *sdk.Configuration
	run      PackRunner
}

// LoadPacks reads manifests referenced by doc and extra --rules flags.
func LoadPacks(doc *ConfigDoc, extra []string) ([]sdk.SelectedPack, error) {
	for _, path := range extra {
		if len(path) == 0 {
			return nil, fmt.Errorf("--rules needs a manifest path")
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		doc.Packs = append(doc.Packs, sdk.PackSelection{Manifest: absolute})
	}
	var packs []sdk.SelectedPack
	for i, selection := range doc.Packs {
		path := selection.Manifest
		if !filepath.IsAbs(path) {
			path = filepath.Join(doc.Dir, path)
		}
		pack, err := sdk.LoadManifest(path)
		if err != nil {
			return nil, err
		}
		doc.Packs[i].Namespace = pack.Manifest.Namespace
		packs = append(packs, pack)
	}
	return packs, nil
}

// ConfigurePacks builds the SDK configuration for packs from doc and qualified --preset arguments.
func ConfigurePacks(doc ConfigDoc, presets []string, packs []sdk.SelectedPack) (*PackSet, error) {
	sdkDoc := sdk.Config{Version: sdk.ConfigVersion, Packs: doc.Packs, Rules: map[string]sdk.RuleConfig{}}
	sdkDoc.Extends = append(sdkDoc.Extends, doc.Extends...)
	for _, p := range presets {
		if Qualified(p) {
			sdkDoc.Extends = append(sdkDoc.Extends, p)
		}
	}
	for name, rc := range doc.Rules {
		if Qualified(name) {
			sdkDoc.Rules[name] = rc
		}
	}
	if len(packs) == 0 {
		for _, p := range sdkDoc.Extends {
			return nil, fmt.Errorf("preset %s names no selected rule pack", p)
		}
		for name := range sdkDoc.Rules {
			return nil, fmt.Errorf("lint rule %s names no selected rule pack", name)
		}
		return nil, nil
	}
	manifests := make([]sdk.Manifest, 0, len(packs))
	for _, p := range packs {
		manifests = append(manifests, p.Manifest)
	}
	registry, err := sdk.NewRegistry(manifests...)
	if err != nil {
		return nil, err
	}
	conf, problems := registry.Configure(sdkDoc)
	if len(problems) > 0 {
		messages := make([]string, 0, len(problems))
		for _, p := range problems {
			messages = append(messages, p.Message)
		}
		return nil, fmt.Errorf("%s", strings.Join(messages, "; "))
	}
	selected := slices.Clone(packs)
	slices.SortFunc(selected, func(a, b sdk.SelectedPack) int { return strings.Compare(a.Manifest.Namespace, b.Manifest.Namespace) })
	return &PackSet{selected: selected, config: conf, run: sdk.Run}, nil
}

// UseRunner replaces the pack execution function, e.g. with in-process sdk.Evaluate in tests.
func (p *PackSet) UseRunner(run PackRunner) {
	if p != nil && run != nil {
		p.run = run
	}
}

// Selects reports whether namespace corresponds to a loaded rule pack.
func (p *PackSet) Selects(namespace string) bool {
	if p == nil {
		return false
	}
	for _, s := range p.selected {
		if s.Manifest.Namespace == namespace {
			return true
		}
	}
	return false
}

// Inspect returns sdk.RuleInfo rows for all selected pack rules.
func (p *PackSet) Inspect() []sdk.RuleInfo {
	if p == nil {
		return nil
	}
	return p.config.Inspect()
}

// Run executes all selected rule packs over in and projects findings and rule statuses.
func (p *PackSet) Run(ctx context.Context, in Input) (findings []Finding, statuses []RuleStatus, complete bool) {
	complete = true
	if p == nil {
		return nil, nil, true
	}
	settings := map[string]sdk.RuleSetting{}
	for _, s := range p.config.Settings() {
		settings[s.Rule] = s
	}
	if !in.Checked {
		for _, s := range p.config.Settings() {
			st := RuleStatus{Rule: s.Rule, Code: s.Rule, Severity: string(s.Severity), Status: StatusOff}
			if s.Severity != sdk.SeverityOff {
				st.Status, st.Reason = StatusNotEvaluated, ReasonUnchecked
			}
			statuses = append(statuses, st)
		}
		return nil, statuses, true
	}
	var families []sdk.Family
	for _, pack := range p.selected {
		for _, rule := range pack.Manifest.Rules {
			if settings[pack.Manifest.Namespace+"/"+rule.Name].Severity == sdk.SeverityOff {
				continue
			}
			for _, f := range rule.Requires {
				if !slices.Contains(families, f) {
					families = append(families, f)
				}
			}
		}
	}
	snapshot := Facts(in, families)
	host := sdk.CaptureHost()
	reports := make([]sdk.Report, len(p.selected))
	errs := make([]error, len(p.selected))
	var wg sync.WaitGroup
	for i, pack := range p.selected {
		ns := pack.Manifest.Namespace
		options := sdk.RunOptions{Dir: pack.Dir, Env: host.Select(p.config.Environment(ns))}
		wg.Add(1)
		go func() {
			defer wg.Done()
			reports[i], errs[i] = p.run(ctx, p.config, ns, snapshot, options)
		}()
	}
	wg.Wait()
	runner := func(message string) {
		complete = false
		findings = append(findings, Finding{Code: CodeRunner, Severity: "error", Message: "lint-runner: " + message})
	}
	for i, pack := range p.selected {
		ns, identity := pack.Manifest.Namespace, pack.Manifest.Identity()
		report := reports[i]
		if errs[i] != nil {
			runner(fmt.Sprintf("rule pack %s (manifest %s) did not run: %v", ns, identity, errs[i]))
			for _, rule := range pack.Manifest.Rules {
				id := ns + "/" + rule.Name
				st := RuleStatus{Rule: id, Code: id, Severity: string(settings[id].Severity), Status: StatusFailed, Reason: ReasonPackFailed}
				if settings[id].Severity == sdk.SeverityOff {
					st.Status, st.Reason = StatusOff, ""
				}
				statuses = append(statuses, st)
			}
			continue
		}
		if f := report.Failure; f != nil {
			message := fmt.Sprintf("rule pack %s (manifest %s) failed: %s: %s", ns, identity, f.Code, f.Message)
			if len(f.Exit) > 0 {
				message += " (" + f.Exit + ")"
			}
			runner(message)
		}
		for _, st := range report.Rules {
			out := RuleStatus{Rule: st.Rule, Code: st.Rule, Severity: string(settings[st.Rule].Severity), Reason: st.Reason}
			switch st.Status {
			case sdk.StatusCompleted:
				out.Status, out.Reason = StatusCompleted, ""
			case sdk.StatusOff:
				out.Status = StatusOff
			case sdk.StatusFailed:
				out.Status = StatusFailed
				if report.Failure == nil {
					runner(fmt.Sprintf("rule %s of pack %s (manifest %s) failed: %s", st.Rule, ns, identity, st.Reason))
				}
			case sdk.StatusSkipped:
				out.Status = StatusNotEvaluated
				if !st.Inapplicable {
					runner(fmt.Sprintf("rule %s of pack %s (manifest %s) did not run: %s", st.Rule, ns, identity, st.Reason))
				}
			}
			statuses = append(statuses, out)
		}
		for _, f := range report.Findings {
			findings = append(findings, Finding{
				Code: f.Rule, Rule: f.Rule, Severity: string(f.Severity), Message: f.Message,
				File: f.Span.File, Offset: f.Span.Offset, Length: f.Span.Length, Line: f.Span.Line, Column: f.Span.Column,
				Related: f.Related, Suggestions: f.Suggestions,
			})
		}
		complete = complete && report.Complete
	}
	return findings, statuses, complete
}

func notEvaluatedReason(st RuleStatus) string {
	if st.Status == StatusFailed {
		return ReasonPackFailed
	}
	reason, _, _ := strings.Cut(st.Reason, ":")
	return reason
}
