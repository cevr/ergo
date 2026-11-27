package lintpacks

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"ergo.local/prototype/internal/linked/compiler"
	"ergo.local/prototype/internal/report"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketchfront"
	"ergo.local/prototype/internal/source"
	sdk "ergo.local/prototype/lint"
)

// DiffOptions supplies git diff inputs for self-hosted diff-scoped lint and ChangeSet building.
type DiffOptions struct {
	Base          string
	DiffUnified   string
	Numstat       string
	SubjectLog    string
	CoLog         string
	Branch        string
	Purpose       string
	SingleBase    string
	Untracked     []FileChange
	IncludeSet    bool
}

// RunOptions configures one combined built-in (linked Ergo) and optional external-pack lint run.
type RunOptions struct {
	ConfigJSON     []byte
	ConfigDir      string
	Presets        []string
	ExtraManifests []string
	Runner         PackRunner
	Diff           *DiffOptions
	BuiltinsOnly   bool
}

type linkedJSONResult struct {
	Checked  bool `json:"checked"`
	Complete bool `json:"complete"`
	Findings []struct {
		Code         string `json:"code"`
		Rule         string `json:"rule"`
		Severity     string `json:"severity"`
		Message      string `json:"message"`
		Instead      string `json:"instead"`
		File         string `json:"file"`
		Offset       int    `json:"offset"`
		Length       int    `json:"length"`
		Line         int    `json:"line"`
		Column       int    `json:"column"`
		HasPrecision bool   `json:"hasPrecision"`
		Precision    int    `json:"precision"`
		HasFix       bool   `json:"hasFix"`
		Fix          struct {
			Rule     string   `json:"rule"`
			InsertAt int      `json:"insertAt"`
			Replace  int      `json:"replace"`
			Text     string   `json:"text"`
			Imports  []string `json:"imports"`
			Unused   []string `json:"unused"`
		} `json:"fix"`
		Related []sdk.Related `json:"related"`
	} `json:"findings"`
	Rules        []RuleStatus `json:"rules"`
	Suppressions []struct {
		Rule    string `json:"rule"`
		Status  string `json:"status"`
		Reason  string `json:"reason"`
		File    string `json:"file"`
		Offset  int    `json:"offset"`
		Length  int    `json:"length"`
		Line    int    `json:"line"`
		Column  int    `json:"column"`
		Covered int    `json:"covered"`
	} `json:"suppressions"`
}

func loadGlossaryPairs(ctx context.Context, configJSON, configDir string, presets []string) ([]string, error) {
	raw, err := compiler.LintConfigRequiredGlossariesJSON(ctx, configJSON, configDir, presets)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(raw, "ok\n") {
		return nil, fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(raw, "bad ")))
	}
	var paths []string
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "ok\n")), &paths); err != nil {
		return nil, err
	}
	var pairs []string
	for _, p := range paths {
		data, rerr := source.ReadRegularFile(p, MaxConfigBytes)
		if rerr != nil {
			continue
		}
		pairs = append(pairs, p, string(data))
	}
	return pairs, nil
}

func preparePacks(ctx context.Context, opts RunOptions) (ConfigDoc, *PackSet, []string, error) {
	doc, err := ParseConfigMeta(opts.ConfigJSON, opts.ConfigDir)
	if err != nil {
		return ConfigDoc{}, nil, nil, err
	}
	var packSet *PackSet
	if !opts.BuiltinsOnly {
		packs, err := LoadPacks(&doc, opts.ExtraManifests)
		if err != nil {
			return ConfigDoc{}, nil, nil, err
		}
		packSet, err = ConfigurePacks(doc, opts.Presets, packs)
		if err != nil {
			return ConfigDoc{}, nil, nil, err
		}
		if packSet != nil && opts.Runner != nil {
			packSet.UseRunner(opts.Runner)
		}
	}
	gPairs, err := loadGlossaryPairs(ctx, string(opts.ConfigJSON), opts.ConfigDir, opts.Presets)
	if err != nil {
		return ConfigDoc{}, nil, nil, err
	}
	return doc, packSet, gPairs, nil
}

// InspectRules validates config and returns built-in plus selected external pack rule metadata.
func InspectRules(ctx context.Context, opts RunOptions) ([]sdk.RuleInfo, error) {
	_, packSet, gPairs, err := preparePacks(ctx, opts)
	if err != nil {
		return nil, err
	}
	raw, err := compiler.LintConfigInspectJSON(ctx, string(opts.ConfigJSON), opts.ConfigDir, opts.Presets, gPairs, true)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(raw, "ok\n") {
		return nil, fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(raw, "bad ")))
	}
	var rules []sdk.RuleInfo
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "ok\n")), &rules); err != nil {
		return nil, err
	}
	if packSet != nil {
		rules = append(rules, packSet.Inspect()...)
	}
	return rules, nil
}

// ValidateConfig checks configJSON, presets, glossaries, and external pack configurations.
func ValidateConfig(ctx context.Context, opts RunOptions) (bool, error) {
	_, packSet, gPairs, err := preparePacks(ctx, opts)
	if err != nil {
		return false, err
	}
	raw, err := compiler.LintConfigValidateWithDir(ctx, string(opts.ConfigJSON), opts.ConfigDir, opts.Presets, gPairs, true)
	if err != nil {
		return false, err
	}
	if !strings.HasPrefix(raw, "ok\n") {
		return false, fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(raw, "bad ")))
	}
	return packSet != nil && len(packSet.selected) > 0, nil
}

// FileNameCaseConfig resolves file-name-case options and active flag using built-in rules only.
func FileNameCaseConfig(ctx context.Context, opts RunOptions) (caseStyle string, dirs bool, active bool, err error) {
	opts.BuiltinsOnly = true
	_, _, gPairs, err := preparePacks(ctx, opts)
	if err != nil {
		return "", false, false, err
	}
	raw, err := compiler.LintFileNameCaseConfigJSON(ctx, string(opts.ConfigJSON), opts.ConfigDir, opts.Presets, gPairs)
	if err != nil {
		return "", false, false, err
	}
	if !strings.HasPrefix(raw, "ok\n") {
		return "", false, false, fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(raw, "bad ")))
	}
	var out struct {
		Active bool   `json:"active"`
		Case   string `json:"case"`
		Dirs   bool   `json:"dirs"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "ok\n")), &out); err != nil {
		return "", false, false, err
	}
	return out.Case, out.Dirs, out.Active, nil
}

// BuildChangeSet computes git change metadata using the self-hosted compiler lint change builder.
func BuildChangeSet(ctx context.Context, d DiffOptions) (*ChangeSet, error) {
	uPaths := make([]string, len(d.Untracked))
	uAdded := make([]int, len(d.Untracked))
	for i, f := range d.Untracked {
		uPaths[i] = f.Path
		uAdded[i] = f.Added
	}
	raw, err := compiler.LintBuildChangeSetJSON(ctx, d.Base, d.Numstat, d.SubjectLog, d.CoLog, d.Branch, d.Purpose, d.SingleBase, uPaths, uAdded)
	if err != nil {
		return nil, err
	}
	var cs ChangeSet
	if err := json.Unmarshal([]byte(raw), &cs); err != nil {
		return nil, err
	}
	return &cs, nil
}

type cachedStdUnit struct {
	pkgPath     string
	dir         string
	pkgName     string
	extText     string
	foreignText string
	fileRels    []string
	fileSrcs    []string
	imports     []string
}

var (
	stdUnitsMu sync.Mutex
	stdUnits   = map[string]*cachedStdUnit{}
)

func nonGoImportsOfFile(f *syntax.File, add func(string)) {
	if f == nil {
		return
	}
	for _, decl := range f.Decls {
		id, ok := decl.(*syntax.ImportDecl)
		if !ok {
			continue
		}
		for _, imp := range id.Specs {
			if imp.Kind == syntax.ImportGo || imp.Path == nil {
				continue
			}
			if imp.Path.Kind == syntax.PATH {
				add(imp.Path.Value)
			} else if p, err := strconv.Unquote(imp.Path.Value); err == nil {
				add(p)
			}
		}
	}
}

func loadCachedStdUnit(importPath string) (*cachedStdUnit, bool) {
	stdUnitsMu.Lock()
	if cu, ok := stdUnits[importPath]; ok {
		stdUnitsMu.Unlock()
		return cu, cu != nil
	}
	stdUnitsMu.Unlock()

	a, _, err := sketchfront.CheckStd(importPath)
	var cu *cachedStdUnit
	if err == nil {
		u := a.Root()
		if u.Package != nil {
			dir := ""
			if len(u.Files) > 0 {
				dir = filepath.ToSlash(filepath.Dir(u.Files[0].Rel))
			}
			extText, foreignText := PackageTables(u.Package)
			var rels, srcs, imports []string
			seenImp := map[string]bool{}
			for _, f := range u.Files {
				rels = append(rels, f.Rel)
				src := ""
				if f.Syntax != nil {
					src = f.Syntax.Src
				}
				srcs = append(srcs, src)
				nonGoImportsOfFile(f.Syntax, func(imp string) {
					if !seenImp[imp] {
						seenImp[imp] = true
						imports = append(imports, imp)
					}
				})
			}
			cu = &cachedStdUnit{
				pkgPath:     u.Path,
				dir:         dir,
				pkgName:     u.Package.Name,
				extText:     extText,
				foreignText: foreignText,
				fileRels:    rels,
				fileSrcs:    srcs,
				imports:     imports,
			}
		}
	}
	stdUnitsMu.Lock()
	stdUnits[importPath] = cu
	stdUnitsMu.Unlock()
	return cu, cu != nil
}

// AppendStdDepUnits appends transitive standard library dependency units for the
// given lint units using cached sketchfront.CheckStd metadata and PackageTables.
func AppendStdDepUnits(
	units []Unit,
	pkgMeta *[]string,
	pkgExt *[]string,
	pkgForeign *[]string,
	filePkgIdx *[]int,
	fileRels *[]string,
	fileSrcs *[]string,
) {
	seen := map[string]bool{}
	seenSrc := map[string]bool{}
	var imports []string
	for _, u := range units {
		seen[u.Path] = true
		if len(u.Files) > 0 && u.Files[0].Syntax != nil {
			seenSrc[u.Files[0].Syntax.Src] = true
		}
		for _, f := range u.Files {
			nonGoImportsOfFile(f.Syntax, func(p string) {
				imports = append(imports, p)
			})
		}
	}
	delete(seen, "")
	for i := 0; i < len(imports); i++ {
		p := imports[i]
		if seen[p] {
			continue
		}
		seen[p] = true
		cu, ok := loadCachedStdUnit(p)
		if !ok {
			continue
		}
		if len(cu.fileSrcs) > 0 && seenSrc[cu.fileSrcs[0]] {
			continue
		}
		for _, imp := range cu.imports {
			if !seen[imp] {
				imports = append(imports, imp)
			}
		}
		pi := len(*pkgMeta) / 5
		*pkgMeta = append(*pkgMeta, "", cu.pkgPath, cu.dir, cu.pkgName, "outside")
		*pkgExt = append(*pkgExt, cu.extText)
		*pkgForeign = append(*pkgForeign, cu.foreignText)
		for j := range cu.fileRels {
			*filePkgIdx = append(*filePkgIdx, pi)
			*fileRels = append(*fileRels, cu.fileRels[j])
			*fileSrcs = append(*fileSrcs, cu.fileSrcs[j])
		}
	}
}

// Run executes self-hosted built-in lint and any configured external packs over in.
func Run(ctx context.Context, in Input, opts RunOptions) (Result, *ChangeSet, error) {
	_, packSet, gPairs, err := preparePacks(ctx, opts)
	if err != nil {
		return Result{}, nil, err
	}
	var pkgMeta, pkgExt, pkgForeign []string
	var filePkgIdx []int
	var fileRels, fileSrcs []string
	for pi, u := range in.Units {
		flag := ""
		if u.Dependency {
			flag = "dep"
		} else if u.HasEntry || (u.Package != nil && u.Package.Entry() != nil) {
			flag = "entry"
		}
		dir := ""
		if len(u.Files) > 0 {
			dir = filepath.ToSlash(filepath.Dir(u.Files[0].Rel))
		}
		name := ""
		if u.Package != nil {
			name = u.Package.Name
		}
		pkgMeta = append(pkgMeta, u.Module, u.Path, dir, name, flag)
		var extText, foreignText string
		if u.Package != nil {
			extText, foreignText = PackageTables(u.Package)
		}
		pkgExt = append(pkgExt, extText)
		pkgForeign = append(pkgForeign, foreignText)
		for _, f := range u.Files {
			filePkgIdx = append(filePkgIdx, pi)
			fileRels = append(fileRels, f.Rel)
			src := f.Src
			if len(src) == 0 && f.Syntax != nil {
				src = f.Syntax.Src
			}
			fileSrcs = append(fileSrcs, src)
		}
	}
	if in.Checked {
		AppendStdDepUnits(in.Units, &pkgMeta, &pkgExt, &pkgForeign, &filePkgIdx, &fileRels, &fileSrcs)
	}
	diffActive := false
	var diffUnified, singleBase string
	var uPaths []string
	var uLines []int
	var cs *ChangeSet
	if opts.Diff != nil {
		diffActive = true
		diffUnified = opts.Diff.DiffUnified
		singleBase = opts.Diff.SingleBase
		for _, uf := range opts.Diff.Untracked {
			uPaths = append(uPaths, uf.Path)
			uLines = append(uLines, uf.Added+1)
		}
		if opts.Diff.IncludeSet {
			cs, err = BuildChangeSet(ctx, *opts.Diff)
			if err != nil {
				return Result{}, nil, err
			}
		}
	}
	raw, err := compiler.LintProgramJSON(
		ctx,
		string(opts.ConfigJSON),
		opts.ConfigDir,
		opts.Presets,
		in.Closed,
		in.Checked,
		true,
		pkgMeta,
		pkgExt,
		pkgForeign,
		filePkgIdx,
		fileRels,
		fileSrcs,
		gPairs,
		diffActive,
		diffUnified,
		uPaths,
		uLines,
		singleBase,
	)
	if err != nil {
		return Result{}, nil, err
	}
	if !strings.HasPrefix(raw, "ok\n") {
		return Result{}, nil, fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(raw, "bad ")))
	}
	var parsed linkedJSONResult
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "ok\n")), &parsed); err != nil {
		return Result{}, nil, fmt.Errorf("decode self-hosted lint result: %w", err)
	}
	res := Result{
		Checked:  parsed.Checked,
		Complete: parsed.Complete,
		Rules:    parsed.Rules,
	}
	for _, f := range parsed.Findings {
		var fix *report.Fix
		if f.HasFix {
			fix = &report.Fix{
				Rule:     f.Fix.Rule,
				InsertAt: f.Fix.InsertAt,
				Replace:  f.Fix.Replace,
				Text:     f.Fix.Text,
				Imports:  f.Fix.Imports,
				Unused:   f.Fix.Unused,
			}
		}
		res.Findings = append(res.Findings, Finding{
			Code:         f.Code,
			Rule:         f.Rule,
			Severity:     f.Severity,
			Message:      f.Message,
			Instead:      f.Instead,
			File:         f.File,
			Offset:       f.Offset,
			Length:       f.Length,
			Line:         f.Line,
			Column:       f.Column,
			Precision:    f.Precision,
			HasPrecision: f.HasPrecision,
			Fix:          fix,
			Related:      f.Related,
		})
	}
	for _, s := range parsed.Suppressions {
		res.Suppressions = append(res.Suppressions, Suppression{
			Rule:    s.Rule,
			Status:  s.Status,
			Reason:  s.Reason,
			File:    s.File,
			Offset:  s.Offset,
			Length:  s.Length,
			Line:    s.Line,
			Column:  s.Column,
			Covered: s.Covered,
		})
	}

	if packSet != nil {
		packFindings, packStatuses, packsComplete := packSet.Run(ctx, in)
		res.Complete = res.Complete && packsComplete
		res.Rules = append(res.Rules, packStatuses...)
		packByRule := map[string]RuleStatus{}
		for _, st := range packStatuses {
			packByRule[st.Rule] = st
		}
		l001 := reconcileQualified(&res, in.Checked, packSet, packByRule, &packFindings)
		packFindings = append(packFindings, l001...)
		if diffActive {
			added, err := parseDiffAdded(ctx, diffUnified, uPaths, uLines, singleBase)
			if err != nil {
				return Result{}, nil, err
			}
			packFindings = filterFindingsInDiff(in, packFindings, added)
		}
		res.Findings = append(res.Findings, packFindings...)
	}

	SortFindings(res.Findings)
	return res, cs, nil
}

func reconcileQualified(res *Result, checked bool, packSet *PackSet, packByRule map[string]RuleStatus, packFindings *[]Finding) []Finding {
	suppressed := make([]bool, len(*packFindings))
	byKey := map[string][]int{}
	for i, f := range *packFindings {
		if f.Code == CodeRunner {
			continue
		}
		k := fmt.Sprintf("%s\x00%d\x00%s", f.File, f.Line, f.Rule)
		byKey[k] = append(byKey[k], i)
	}
	var keptSups []Suppression
	var l001 []Finding
	for _, s := range res.Suppressions {
		ns, _, isQual := strings.Cut(s.Rule, "/")
		if !isQual || !packSet.Selects(ns) {
			keptSups = append(keptSups, s)
			continue
		}
		st, ok := packByRule[s.Rule]
		if !ok {
			l001 = append(l001, Finding{
				Code:     CodeSuppression,
				Severity: "error",
				Message:  fmt.Sprintf("unknown lint rule %s in a suppression", s.Rule),
				File:     s.File,
				Offset:   s.Offset,
				Length:   s.Length,
				Line:     s.Line,
				Column:   s.Column,
			})
			continue
		}
		switch {
		case !checked:
			s.Status, s.Reason = NotEvaluated, ReasonUnchecked
		case st.Status == StatusOff:
			s.Status, s.Reason = NotEvaluated, ReasonRuleOff
		case st.Status != StatusCompleted:
			s.Status, s.Reason = NotEvaluated, notEvaluatedReason(st)
		default:
			k := fmt.Sprintf("%s\x00%d\x00%s", s.File, s.Covered, s.Rule)
			hits := byKey[k]
			if len(hits) > 0 {
				for _, idx := range hits {
					suppressed[idx] = true
				}
				s.Status, s.Reason = Applied, ""
			} else {
				s.Status, s.Reason = Unused, ""
				l001 = append(l001, Finding{
					Code:     CodeSuppression,
					Severity: "error",
					Message:  fmt.Sprintf("unused suppression: %s reports nothing on line %d", s.Rule, s.Covered),
					File:     s.File,
					Offset:   s.Offset,
					Length:   s.Length,
					Line:     s.Line,
					Column:   s.Column,
				})
			}
		}
		keptSups = append(keptSups, s)
	}
	res.Suppressions = keptSups
	filtered := make([]Finding, 0, len(*packFindings))
	for i, f := range *packFindings {
		if !suppressed[i] {
			filtered = append(filtered, f)
		}
	}
	*packFindings = filtered
	return l001
}

func parseDiffAdded(ctx context.Context, unified string, uPaths []string, uLines []int, singleBase string) (map[string][]LineRange, error) {
	raw, err := compiler.LintParseDiffJSON(ctx, unified)
	if err != nil {
		return nil, err
	}
	var added map[string][]LineRange
	if err := json.Unmarshal([]byte(raw), &added); err != nil {
		return nil, err
	}
	if added == nil {
		added = map[string][]LineRange{}
	}
	if singleBase != "" {
		added = map[string][]LineRange{"": added[singleBase]}
	}
	for i, p := range uPaths {
		cnt := 1
		if i < len(uLines) && uLines[i] > 1 {
			cnt = uLines[i]
		}
		key := p
		if singleBase != "" && p == singleBase {
			key = ""
		}
		if cnt > 0 {
			added[key] = []LineRange{{From: 1, To: cnt}}
		}
	}
	return added, nil
}

func filterFindingsInDiff(in Input, fs []Finding, added map[string][]LineRange) []Finding {
	files := map[string]*File{}
	for _, u := range in.Units {
		for i := range u.Files {
			f := &u.Files[i]
			if f.Syntax != nil && files[f.Rel] == nil {
				files[f.Rel] = f
			}
		}
	}
	var out []Finding
	for _, f := range fs {
		if f.Line == 0 {
			out = append(out, f)
			continue
		}
		last := f.Line
		if file := files[f.File]; file != nil && f.Length > 0 {
			last = file.Syntax.Line(syntax.Pos(f.Offset + f.Length - 1))
		}
		for _, r := range added[f.File] {
			if r.From <= last && f.Line <= r.To {
				out = append(out, f)
				break
			}
		}
	}
	return out
}
