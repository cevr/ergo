package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	linked "github.com/cevr/ergo/internal/linked/compiler"
	"github.com/cevr/ergo/internal/producer"
	"github.com/cevr/ergo/internal/report"
	sourcefile "github.com/cevr/ergo/internal/source"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/lint"
	"github.com/cevr/ergo/internal/stage0front"
	sdk "github.com/cevr/ergo/lint"
)

const orphanPackageRuleName = "orphan-package"

const orphanPackageRatchetFile = "orphan-package.ratchet"

type ergoLintFindingJSON struct {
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
}

type ergoLintRuleStatusJSON struct {
	Rule     string `json:"rule"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
}

type ergoLintSuppressionJSON struct {
	Rule    string `json:"rule"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	File    string `json:"file"`
	Offset  int    `json:"offset"`
	Length  int    `json:"length"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Covered int    `json:"covered"`
}

type ergoLintResultJSON struct {
	Checked      bool                      `json:"checked"`
	Complete     bool                      `json:"complete"`
	Findings     []ergoLintFindingJSON     `json:"findings"`
	Rules        []ergoLintRuleStatusJSON  `json:"rules"`
	Suppressions []ergoLintSuppressionJSON `json:"suppressions"`
}

type ergoRuleMetaInfo struct {
	defaultSeverity sdk.Severity
	instead         string
	description     string
}

var ergoOnlyRuleMeta = map[string]ergoRuleMetaInfo{
	"case-commas":         {defaultSeverity: "warning", instead: "separate the alternatives with |: case A | B", description: "A match or catch case whose top-level alternatives a comma separates."},
	"compact-catch":       {defaultSeverity: "warning", instead: "write the catch on one line: f() catch { case Bad: 0 }", description: "A one-arm catch of one statement spread over lines that fits one line."},
	"duplicate-func":      {defaultSeverity: "warning", instead: "move it once into the package the finding names, and call it from there", description: "Functions across packages with identical or near-identical structure."},
	"duplicate-kill-set":  {defaultSeverity: "warning", instead: "keep one test of the set, or make the test kill a mutant the others do not", description: "Tests or laws killing the exact same mutant set."},
	"one-field-key":       {defaultSeverity: "warning", instead: "write the value alone: T{v}, case T{v}", description: "A keyed literal or pattern of a one-field record."},
	"orphan-package":      {defaultSeverity: "warning", instead: "delete the package, or name it as a root", description: "A package with no non-test importer path from any binary (cmd/<name> with main) or named root."},
	"redundant-type-args": {defaultSeverity: "warning", instead: "write the literal without its type arguments: T{v}", description: "Type arguments of a generic record literal that its values already give."},
	"subsumed-law":        {defaultSeverity: "warning", instead: "delete the narrower law, or strengthen it past the wider one", description: "A law whose property is subsumed by a wider law of the same type."},
	"table-rows":          {defaultSeverity: "warning", instead: "write one test or law over a table of the rows", description: "Tests that differ only in literals or local names."},
	"worthless-test":      {defaultSeverity: "error", instead: "delete it: nothing in it can change, or a stronger check already decides it (docs/spec/check-hierarchy.md)", description: "A test or law whose assertions fold statically or observe nothing."},
}

func ergoRuleNameSet() map[string]bool {
	out := map[string]bool{}
	text, err := linked.LintRuleNames(context.Background())
	if err != nil {
		return out
	}
	for _, name := range strings.Fields(text) {
		out[name] = true
	}
	return out
}

func stage0RuleNameSet() map[string]bool {
	out := map[string]bool{}
	for _, r := range lint.Builtin().Rules() {
		out[r.Name] = true
	}
	return out
}

func filterNonPackPresets(presets []string) []string {
	var out []string
	for _, p := range presets {
		if !strings.Contains(p, "/") {
			out = append(out, p)
		}
	}
	return out
}

func encodeConfigJSON(version int, extends []string, rules map[string]lint.Setting) (string, error) {
	if version == 0 {
		version = lint.ConfigVersion
	}
	type jsonSetting struct {
		Severity string          `json:"severity,omitempty"`
		Options  json.RawMessage `json:"options,omitempty"`
	}
	type jsonDoc struct {
		Version int                    `json:"version"`
		Extends []string               `json:"extends,omitempty"`
		Rules   map[string]jsonSetting `json:"rules,omitempty"`
	}
	doc := jsonDoc{
		Version: version,
		Extends: filterNonPackPresets(extends),
	}
	if len(rules) > 0 {
		doc.Rules = map[string]jsonSetting{}
		for name, s := range rules {
			js := jsonSetting{}
			if s.HasSeverity {
				js.Severity = s.Severity.String()
			}
			if len(s.Options) > 0 {
				js.Options = s.Options
			}
			doc.Rules[name] = js
		}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func splitStage0Config(doc lint.Config) (stage0 lint.Config, ergoOnly map[string]lint.Setting) {
	stage0 = doc
	if len(doc.Rules) == 0 {
		return stage0, nil
	}
	s0Names := stage0RuleNameSet()
	ergoNames := ergoRuleNameSet()
	filtered := map[string]lint.Setting{}
	for name, s := range doc.Rules {
		if !s0Names[name] && ergoNames[name] {
			if ergoOnly == nil {
				ergoOnly = map[string]lint.Setting{}
			}
			ergoOnly[name] = s
			continue
		}
		filtered[name] = s
	}
	stage0.Rules = filtered
	return stage0, ergoOnly
}

func validateErgoOnlyConfig(doc lint.Config, ergoOnly map[string]lint.Setting, presets []string) error {
	if len(ergoOnly) == 0 {
		return nil
	}
	cfgJSON, err := encodeConfigJSON(doc.Version, doc.Extends, ergoOnly)
	if err != nil {
		return err
	}
	res, err := linked.LintConfigValidate(context.Background(), cfgJSON, filterNonPackPresets(presets), nil)
	if err != nil {
		return err
	}
	if strings.HasPrefix(res, "bad ") {
		msg := strings.TrimSpace(strings.TrimPrefix(res, "bad "))
		return fmt.Errorf("%s: %s", lint.ConfigFile, msg)
	}
	return nil
}

func workspaceConfigFallback(path string) (lint.Config, error) {
	dir := path
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		dir = filepath.Dir(path)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, stage0front.WorkFile)); err == nil {
			data, rerr := sourcefile.ReadRegularFile(filepath.Join(dir, lint.ConfigFile), lint.MaxConfigBytes)
			if errors.Is(rerr, fs.ErrNotExist) {
				return lint.DefaultConfig(), nil
			}
			if rerr != nil {
				return lint.Config{}, rerr
			}
			doc, perr := lint.ParseConfig(data)
			doc.Dir = dir
			return doc, perr
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return lint.DefaultConfig(), nil
		}
		dir = parent
	}
}

func loadRawLintConfig(path string, sel packSelection) (lint.Config, error) {
	if sel.configSet {
		return readLintConfig(sel.config)
	}
	doc, err := lintConfig(path)
	if err == nil && len(doc.Packs) > 0 {
		return lint.Config{}, fmt.Errorf("%s selects rule packs, which run only from an explicit selection; name it with --lint-config", filepath.Join(doc.Dir, lint.ConfigFile))
	}
	return doc, err
}

func runLinkedEmptyConfig(cfgJSON string, presets []string) (ergoLintResultJSON, error) {
	raw, err := linked.LintSourcesJSON(context.Background(), cfgJSON, filterNonPackPresets(presets), false, true, nil, nil, nil, nil, nil, nil, nil, 1)
	if err != nil {
		return ergoLintResultJSON{}, err
	}
	if !strings.HasPrefix(raw, "ok\n") {
		return ergoLintResultJSON{}, fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(raw, "bad ")))
	}
	var res ergoLintResultJSON
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "ok\n")), &res); err != nil {
		return ergoLintResultJSON{}, err
	}
	return res, nil
}

func appendErgoRulesInfo(dir string, presets []string, sel packSelection, existing []sdk.RuleInfo) ([]sdk.RuleInfo, error) {
	doc, err := loadRawLintConfig(dir, sel)
	if err != nil {
		return nil, err
	}
	ergoNames := ergoRuleNameSet()
	ergoRules := map[string]lint.Setting{}
	for name, s := range doc.Rules {
		if ergoNames[name] {
			ergoRules[name] = s
		}
	}
	cfgJSON, err := encodeConfigJSON(doc.Version, doc.Extends, ergoRules)
	if err != nil {
		return nil, err
	}
	res, err := runLinkedEmptyConfig(cfgJSON, presets)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, r := range existing {
		seen[r.Rule] = true
	}
	out := slices.Clone(existing)
	for _, r := range res.Rules {
		if seen[r.Rule] {
			continue
		}
		meta := ergoOnlyRuleMeta[r.Rule]
		defSev := meta.defaultSeverity
		if defSev == "" {
			defSev = "warning"
		}
		out = append(out, sdk.RuleInfo{
			Rule:            r.Rule,
			Builtin:         true,
			Code:            r.Code,
			Description:     meta.description,
			Instead:         meta.instead,
			DefaultSeverity: defSev,
			Severity:        sdk.Severity(r.Severity),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rule < out[j].Rule })
	return out, nil
}

func orphanRatchetDir(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	if eval, err := filepath.EvalSymlinks(abs); err == nil {
		abs = eval
	}
	for probe := abs; ; probe = filepath.Dir(probe) {
		if _, err := os.Stat(filepath.Join(probe, stage0front.ModFile)); err == nil {
			return probe
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
	}
	for probe := abs; ; probe = filepath.Dir(probe) {
		if _, err := os.Stat(filepath.Join(probe, stage0front.WorkFile)); err == nil {
			return probe
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
	}
	return abs
}

func readOrphanRatchet(ratchetDir string) (present bool, ceiling int, path string, err error) {
	path = filepath.Join(ratchetDir, orphanPackageRatchetFile)
	data, rerr := sourcefile.ReadRegularFile(path, lint.MaxConfigBytes)
	if errors.Is(rerr, fs.ErrNotExist) {
		return false, 0, path, nil
	}
	if rerr != nil {
		return true, 0, path, rerr
	}
	line := strings.TrimSpace(string(data))
	if !strings.HasPrefix(line, "ceiling ") {
		return true, 0, path, fmt.Errorf("%s: the %s ratchet is one line, \"ceiling N\"", path, orphanPackageRuleName)
	}
	n, perr := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "ceiling ")))
	if perr != nil || n < 0 {
		return true, 0, path, fmt.Errorf("%s: invalid ceiling %q", path, line)
	}
	return true, n, path, nil
}

func goPackageTables(pkg *check.Package) (extText, foreignText string) {
	if pkg == nil {
		return "", "@pkg main main 1\n"
	}
	var extLines []string
	for _, tn := range pkg.Types {
		if n, ok := tn.Type.(*check.Named); ok && len(n.TParams) > 0 {
			ws := make([]string, len(n.TParams))
			for i, tp := range n.TParams {
				switch tp.Kind {
				case check.KindErrors:
					ws[i] = "errors"
				case check.KindUses:
					ws[i] = "uses"
				default:
					ws[i] = "type"
				}
			}
			extLines = append(extLines, tn.Name+" "+strings.Join(ws, ","))
		}
	}
	var foreignLines []string
	seenGo := map[string]bool{}
	if pkg.Info != nil {
		for id, o := range pkg.Info.Uses {
			pn, ok := o.(*check.PkgName)
			if !ok || pn.Pkg == nil || pn.Pkg.Info != nil || seenGo[id.Name] {
				continue
			}
			seenGo[id.Name] = true
			for _, tn := range pn.Pkg.Types {
				arity, path := 0, "-"
				if n, ok := tn.Type.(*check.Named); ok {
					arity = len(n.TParams)
				}
				if tn.Pkg != nil {
					path = tn.Pkg.Path
				}
				tStr := strings.ReplaceAll(tn.Type.String(), " ", "^")
				foreignLines = append(foreignLines, fmt.Sprintf("%s %s %d %s %s %s", id.Name, tn.Name, arity, path, tStr, tStr))
			}
		}
	}
	sort.Strings(extLines)
	sort.Strings(foreignLines)
	qual := "1"
	if pkg.Path == "prelude" {
		qual = "0"
	}
	foreignLines = append([]string{"@pkg " + pkg.Name + " " + pkg.Path + " " + qual}, foreignLines...)
	return strings.Join(extLines, "\n"), strings.Join(foreignLines, "\n")
}

func lintOrphanCommand(opts fileOptions, scope lintScope, presets []string, sel packSelection) (failed bool, err error) {
	dir := filepath.Dir(filepath.Clean(opts.file))
	doc, err := loadRawLintConfig(dir, sel)
	if err != nil {
		return false, invalidInvocation(err)
	}
	ratchetDir := orphanRatchetDir(dir)
	hasRatchet, ceiling, ratchetPath, rerr := readOrphanRatchet(ratchetDir)
	if rerr != nil {
		return false, rerr
	}

	orphanRules := map[string]lint.Setting{}
	for name := range ergoRuleNameSet() {
		if name != orphanPackageRuleName {
			orphanRules[name] = lint.Setting{Severity: lint.Off, HasSeverity: true}
		}
	}
	if s, ok := doc.Rules[orphanPackageRuleName]; ok {
		orphanRules[orphanPackageRuleName] = s
	}
	cfgJSON, err := encodeConfigJSON(doc.Version, doc.Extends, orphanRules)
	if err != nil {
		return false, err
	}
	probe, err := runLinkedEmptyConfig(cfgJSON, presets)
	if err != nil {
		return false, invalidInvocation(err)
	}
	orphanSev := "off"
	for _, r := range probe.Rules {
		if r.Rule == orphanPackageRuleName {
			orphanSev = r.Severity
			break
		}
	}
	if orphanSev == "off" {
		if !hasRatchet {
			return false, nil
		}
		if s, ok := orphanRules[orphanPackageRuleName]; ok {
			s.Severity = lint.Warning
			s.HasSeverity = true
			orphanRules[orphanPackageRuleName] = s
		} else {
			orphanRules[orphanPackageRuleName] = lint.Setting{Severity: lint.Warning, HasSeverity: true}
		}
		cfgJSON, err = encodeConfigJSON(doc.Version, doc.Extends, orphanRules)
		if err != nil {
			return false, err
		}
	}

	packages, err := stage0front.DiscoverPackages(dir)
	if err != nil {
		return false, invalidInvocation(err)
	}
	if len(packages) == 0 {
		return false, nil
	}

	analyses := make([]stage0front.Analysis, len(packages))
	for start := 0; start < len(packages); {
		end := start + 1
		for end < len(packages) && packages[end].Root == packages[start].Root {
			end++
		}
		dirs := make([]string, end-start)
		for i := start; i < end; i++ {
			dirs[i-start] = packages[i].Dir
		}
		as, cerr := stage0front.CheckPackages(dirs, opts.platform)
		if cerr == nil && len(as) == len(dirs) {
			copy(analyses[start:end], as)
		} else {
			for i := start; i < end; i++ {
				a, derr := stage0front.CheckDirForPlatform(packages[i].Dir, opts.platform)
				if derr != nil {
					return false, derr
				}
				analyses[i] = a
			}
		}
		start = end
	}

	discoveredByPath := map[string]int{}
	for i, pkg := range packages {
		discoveredByPath[pkg.Path] = i
	}

	type unitEntry struct {
		module string
		path   string
		dir    string
		name   string
		flag   string
		pkg    *check.Package
		files  []stage0front.CheckedFile
	}
	var units []unitEntry
	seenUnit := map[string]bool{}
	allChecked := true

	for _, a := range analyses {
		if len(a.Diagnostics) > 0 || a.Checked() == nil {
			allChecked = false
		}
		pkgs := a.Packages()
		if pkgs == nil {
			pkgs = []stage0front.CheckedPackage{a.Root()}
		}
		for _, p := range pkgs {
			if _, isSubject := discoveredByPath[p.Path]; isSubject || p.Path == "main" {
				continue
			}
			mod := a.ModuleOf(p)
			key := mod + "\x00" + p.Path
			if seenUnit[key] {
				continue
			}
			seenUnit[key] = true
			name := ""
			if p.Package != nil {
				name = p.Package.Name
			}
			dirRel := "."
			if len(p.Files) > 0 {
				dirRel = filepath.ToSlash(filepath.Dir(p.Files[0].Rel))
			}
			units = append(units, unitEntry{
				module: mod,
				path:   p.Path,
				dir:    dirRel,
				name:   name,
				flag:   "dep",
				pkg:    p.Package,
				files:  p.Files,
			})
		}
	}

	for i, pkg := range packages {
		a := analyses[i]
		rootPkg := a.Root()
		mod := a.ModuleOf(rootPkg)
		key := mod + "\x00" + pkg.Path
		if seenUnit[key] {
			continue
		}
		seenUnit[key] = true
		relDir, rerr := filepath.Rel(pkg.Root, pkg.Dir)
		if rerr != nil {
			relDir = "."
		}
		relDir = filepath.ToSlash(relDir)
		flag := ""
		if rootPkg.Package != nil && rootPkg.Package.Entry() != nil {
			flag = "entry"
		}
		name := ""
		if rootPkg.Package != nil {
			name = rootPkg.Package.Name
		}
		units = append(units, unitEntry{
			module: mod,
			path:   pkg.Path,
			dir:    relDir,
			name:   name,
			flag:   flag,
			pkg:    rootPkg.Package,
			files:  rootPkg.Files,
		})
	}

	var pkgMeta, pkgExt, pkgForeign []string
	var filePkgIdx []int
	var fileRels, fileSrcs []string
	for pi, u := range units {
		pkgMeta = append(pkgMeta, u.module, u.path, u.dir, u.name, u.flag)
		extText, foreignText := goPackageTables(u.pkg)
		pkgExt = append(pkgExt, extText)
		pkgForeign = append(pkgForeign, foreignText)
		for _, f := range u.files {
			filePkgIdx = append(filePkgIdx, pi)
			fileRels = append(fileRels, f.Rel)
			src := ""
			if f.Syntax != nil {
				src = f.Syntax.Src
			}
			fileSrcs = append(fileSrcs, src)
		}
	}

	raw, err := linked.LintSourcesJSON(
		context.Background(),
		cfgJSON,
		filterNonPackPresets(presets),
		false,
		allChecked,
		pkgMeta,
		pkgExt,
		pkgForeign,
		filePkgIdx,
		fileRels,
		fileSrcs,
		nil,
		1,
	)
	if err != nil {
		return false, err
	}
	if !strings.HasPrefix(raw, "ok\n") {
		return false, invalidInvocation(fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(raw, "bad "))))
	}
	var res ergoLintResultJSON
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "ok\n")), &res); err != nil {
		return false, err
	}

	var findings []ergoLintFindingJSON
	for _, f := range res.Findings {
		if f.Rule == orphanPackageRuleName {
			findings = append(findings, f)
		}
	}
	if scope.diffSet {
		added, derr := addedLines(dir, scope.diff)
		if derr == nil {
			var filtered []ergoLintFindingJSON
			for _, f := range findings {
				if inAdded(added[f.File], f.Line) {
					filtered = append(filtered, f)
				}
			}
			findings = filtered
		}
	}

	ratchetOk := true
	if hasRatchet && res.Checked && res.Complete {
		n := len(findings)
		if n > ceiling {
			fmt.Fprintf(os.Stderr, "ergo lint: %s sites rose above %s: %d > ceiling %d\n", orphanPackageRuleName, ratchetPath, n, ceiling)
			ratchetOk = false
		} else {
			if !opts.json {
				fmt.Fprintf(os.Stdout, "%s: %d sites under the ratchet (ceiling %d, %s)\n", orphanPackageRuleName, n, ceiling, ratchetPath)
			}
			findings = nil
		}
	}

	var orphanStatus ergoLintRuleStatusJSON
	for _, rs := range res.Rules {
		if rs.Rule == orphanPackageRuleName {
			orphanStatus = rs
			break
		}
	}
	policyPassed := res.Checked && res.Complete && ratchetOk
	var counts report.DiagnosticCounts
	var diags []report.DiagnosticFinding
	for _, f := range findings {
		if f.Severity == "error" || (opts.strict && f.Severity == "warning") {
			policyPassed = false
		}
		switch f.Severity {
		case "error":
			counts.Errors++
		case "warning":
			counts.Warnings++
		case "information":
			counts.Information++
		case "hint":
			counts.Hints++
		}
		diags = append(diags, report.DiagnosticFinding{
			Code:              f.Code,
			File:              f.File,
			Origin:            "lint",
			Rule:              f.Rule,
			Severity:          f.Severity,
			Message:           f.Message,
			Instead:           f.Instead,
			LocationAvailable: f.File != "",
			Span:              report.Span{Offset: f.Offset, Length: f.Length, Line: f.Line, Column: f.Column},
		})
	}
	if diags == nil {
		diags = []report.DiagnosticFinding{}
	}

	if opts.json {
		absDir, _ := filepath.Abs(dir)
		uri, _ := report.FileURI(absDir)
		prod := producer.Current()
		rep := lintReport{
			DiagnosticReport: report.DiagnosticReport{
				ProducerMetadata: report.ProducerMetadata{
					Producer: prod,
					Snapshot: report.SnapshotQualification{
						SchemaVersion: report.DiagnosticReportSchemaVersion,
						Target:        opts.target,
						Producer:      prod.Qualifier,
						ReuseScope:    prod.ReuseScope,
					},
				},
				SchemaVersion: report.DiagnosticReportSchemaVersion,
				Source:        report.SourceIdentity{URI: uri, Origin: "disk"},
				Target:        opts.target,
				Checked:       res.Checked,
				Strict:        opts.strict,
				PolicyPassed:  policyPassed,
				TotalCounts:   counts,
				Diagnostics:   diags,
				ReturnedCount: len(diags),
				LintComplete:  res.Complete,
				Suppressions:  []report.SuppressionStatus{},
			},
			Rules: []lint.RuleStatus{{
				Rule:     orphanStatus.Rule,
				Code:     orphanStatus.Code,
				Severity: orphanStatus.Severity,
				Status:   orphanStatus.Status,
				Reason:   orphanStatus.Reason,
			}},
		}
		if err := printJSON(rep); err != nil {
			return false, err
		}
	} else {
		for _, f := range findings {
			loc := ""
			if f.File != "" {
				loc = fmt.Sprintf("%s:%d:%d: ", f.File, f.Line, f.Column)
			}
			fmt.Fprintf(os.Stdout, "%s%s %s [%s]: %s\n", loc, f.Severity, f.Code, f.Rule, f.Message)
			if f.Instead != "" {
				fmt.Fprintf(os.Stdout, "  instead: %s\n", f.Instead)
			}
		}
	}
	return !policyPassed, nil
}

func inAdded(ranges []lint.LineRange, line int) bool {
	for _, r := range ranges {
		if line >= r.From && line <= r.To {
			return true
		}
	}
	return false
}
