package selfhostcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	linked "ergo.local/prototype/internal/linked/compiler"
	"ergo.local/prototype/internal/lintpacks"
	"ergo.local/prototype/internal/sketchfront"
	"ergo.local/prototype/internal/testwait"
)

type ergoLintFinding struct {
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

type ergoLintRuleStatus struct {
	Rule     string `json:"rule"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
}

type ergoLintSuppression struct {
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

type ergoLintResult struct {
	Checked      bool                  `json:"checked"`
	Complete     bool                  `json:"complete"`
	Findings     []ergoLintFinding     `json:"findings"`
	Rules        []ergoLintRuleStatus  `json:"rules"`
	Suppressions []ergoLintSuppression `json:"suppressions"`
}

var implementedLintRules = []string{
	"banned-words",
	"capability-outside-owner",
	"cognitive-complexity",
	"commented-code",
	"concept-file-names",
	"console-outside-entry",
	"cyclomatic-complexity",
	"declaration-tangle",
	"deprecated",
	"domain-imports-implementation",
	"duplicate-shape",
	"duplicate-test",
	"file-cycle",
	"file-name-case",
	"foreign-error-public",
	"foreign-outside-adapter",
	"foreign-record-field-write",
	"foreign-where-std",
	"halstead-difficulty",
	"hidden-dependency",
	"identical-arms",
	"layer",
	"long-file",
	"long-parameter-list",
	"narration-comment",
	"no-comments",
	"production-uses-test-support",
	"seam-entrypoints",
	"self-assignment",
	"sibling-folder-cycle",
	"silent-catch",
	"test-reads-unexported",
	"unbuilt-variant",
	"unused-declaration",
	"unused-type-parameter",
	"vacuous-test",
	"wide-directory",
	"wide-observed-interface",
	"wire-key-quote",
	"with-at-entry",
}

func lintDumpBin(t *testing.T, ctx context.Context) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "lintdump")
	if out, err := runCompiler(t, ctx, ergoCLI(t, ctx), "build", "-o", bin, "./cmd/lintdump"); err != nil {
		t.Fatalf("ergo build ./cmd/lintdump: %v\n%s", err, out)
	}
	return bin
}

func buildParityConfigJSON(extraRules map[string]any) string {
	rules := map[string]any{}
	for _, r := range implementedLintRules {
		rules[r] = "warning"
	}
	for k, v := range extraRules {
		rules[k] = v
	}
	doc := map[string]any{
		"version": 1,
		"rules":   rules,
	}
	b, _ := json.Marshal(doc)
	return string(b)
}

func runLinkedSourcesLint(
	t *testing.T,
	ctx context.Context,
	configJSON string,
	presets []string,
	closed bool,
	as []sketchfront.Analysis,
	glossaries map[string]string,
) ergoLintResult {
	t.Helper()
	var pkgMeta, pkgExt, pkgForeign []string
	var filePkgIdx []int
	var fileRels, fileSrcs []string
	var units []lintpacks.Unit
	checked := true
	seenUnit := map[string]bool{}
	pi := 0
	for _, a := range as {
		in := lintpacks.InputOf(a)
		if !in.Checked {
			checked = false
		}
		for _, u := range in.Units {
			key := u.Module + "\x00" + u.Path
			if seenUnit[key] {
				continue
			}
			seenUnit[key] = true
			if len(u.Files) == 0 {
				continue
			}
			units = append(units, u)
			flag := ""
			if u.Dependency {
				flag = "dep"
			} else if u.Package != nil && u.Package.Entry() != nil {
				flag = "entry"
			}
			dir := filepath.ToSlash(filepath.Dir(u.Files[0].Rel))
			name := ""
			if u.Package != nil {
				name = u.Package.Name
			}
			pkgMeta = append(pkgMeta, u.Module, u.Path, dir, name, flag)
			var extText, foreignText string
			if u.Package != nil {
				extText, foreignText = lintpacks.PackageTables(u.Package)
			}
			pkgExt = append(pkgExt, extText)
			pkgForeign = append(pkgForeign, foreignText)
			for _, f := range u.Files {
				filePkgIdx = append(filePkgIdx, pi)
				fileRels = append(fileRels, f.Rel)
				src := f.Src
				if src == "" && f.Syntax != nil {
					src = f.Syntax.Src
				}
				fileSrcs = append(fileSrcs, src)
			}
			pi++
		}
	}
	if checked {
		lintpacks.AppendStdDepUnits(units, &pkgMeta, &pkgExt, &pkgForeign, &filePkgIdx, &fileRels, &fileSrcs)
	}
	var gPairs []string
	for k, v := range glossaries {
		gPairs = append(gPairs, k, v)
	}
	raw := must(t)(linked.LintSourcesJSON(
		ctx,
		configJSON,
		presets,
		closed,
		checked,
		pkgMeta,
		pkgExt,
		pkgForeign,
		filePkgIdx,
		fileRels,
		fileSrcs,
		gPairs,
		1,
	))
	if !strings.HasPrefix(raw, "ok\n") {
		t.Fatalf("LintSourcesJSON failed: %s", raw)
	}
	var res ergoLintResult
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, "ok\n")), &res); err != nil {
		t.Fatalf("decode LintSourcesJSON output: %v\n%s", err, raw)
	}
	return res
}

func runLintDumpOnAnalyses(
	t *testing.T,
	ctx context.Context,
	bin string,
	configJSON string,
	presets []string,
	closed bool,
	as []sketchfront.Analysis,
	diskDirByUnit map[string]string,
) ergoLintResult {
	t.Helper()
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "ergo.lint.json")
	if err := os.WriteFile(cfgPath, []byte(configJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	var manifestLines []string
	checked := true
	seenUnit := map[string]bool{}
	tableIdx := 0

	for _, a := range as {
		in := lintpacks.InputOf(a)
		if !in.Checked {
			checked = false
		}
		for _, u := range in.Units {
			key := u.Module + "\x00" + u.Path
			if seenUnit[key] {
				continue
			}
			seenUnit[key] = true
			flag := "-"
			if u.Dependency {
				flag = "dep"
			} else if u.Package != nil && u.Package.Entry() != nil {
				flag = "entry"
			}
			extPath, foreignPath := "-", "-"
			if u.Package != nil {
				_, extLines := goKinds(u.Package)
				_, foreignLines := goTypes(u.Package)
				extPath = filepath.Join(tmp, fmt.Sprintf("ext%d", tableIdx))
				foreignPath = filepath.Join(tmp, fmt.Sprintf("foreign%d", tableIdx))
				writeLines(t, extPath, extLines)
				writeLines(t, foreignPath, foreignLines)
				tableIdx++
			}
			pkgName := ""
			if u.Package != nil {
				pkgName = u.Package.Name
			}
			dir := "."
			if len(u.Files) > 0 {
				dir = filepath.ToSlash(filepath.Dir(u.Files[0].Rel))
			}
			var fileArgs []string
			for _, f := range u.Files {
				abs := ""
				if rootDir, ok := diskDirByUnit[u.Module]; ok && rootDir != "" {
					cand := filepath.Join(rootDir, filepath.FromSlash(f.Rel))
					if _, err := os.Stat(cand); err == nil {
						abs = cand
					}
				}
				if abs == "" {
					abs = filepath.Join(tmp, "src", fmt.Sprintf("f_%d_%s", tableIdx, filepath.Base(f.Rel)))
					if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
						t.Fatal(err)
					}
					src := f.Src
					if src == "" && f.Syntax != nil {
						src = f.Syntax.Src
					}
					if err := os.WriteFile(abs, []byte(src), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				fileArgs = append(fileArgs, f.Rel+"="+abs)
			}
			if len(fileArgs) == 0 {
				continue
			}
			mod := u.Module
			if mod == "" {
				mod = "main"
			}
			pkgPath := u.Path
			if pkgPath == "" {
				pkgPath = "main"
			}
			if pkgName == "" {
				pkgName = filepath.Base(pkgPath)
			}
			line := fmt.Sprintf("%s %s %s %s %s %s %s %s",
				mod, pkgPath, dir, pkgName, flag, extPath, foreignPath, strings.Join(fileArgs, " "))
			manifestLines = append(manifestLines, line)
		}
	}

	manifestPath := filepath.Join(tmp, "corpus.manifest")
	writeLines(t, manifestPath, manifestLines)

	args := []string{"-std", stdDir(), "-config", cfgPath, "-corpus", manifestPath}
	for _, p := range presets {
		args = append(args, "-preset", p)
	}
	if closed {
		args = append(args, "-closed")
	}
	if !checked {
		args = append(args, "-unchecked")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil && !strings.HasPrefix(strings.TrimSpace(string(out)), "{") {
		t.Fatalf("lintdump %v failed: %v\n%s", args, err, string(out))
	}
	var res ergoLintResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("decode lintdump JSON: %v\n%s", err, string(out))
	}
	return res
}

type findingKey struct {
	Code     string
	Rule     string
	Severity string
	File     string
	Offset   int
	Length   int
	Line     int
	Column   int
}

func compareErgoFindings(t *testing.T, label string, want, got []ergoLintFinding) {
	t.Helper()
	wantSet := map[findingKey]ergoLintFinding{}
	for _, f := range want {
		k := findingKey{
			Code: f.Code, Rule: f.Rule, Severity: f.Severity,
			File: f.File, Offset: f.Offset, Length: f.Length, Line: f.Line, Column: f.Column,
		}
		wantSet[k] = f
	}
	gotSet := map[findingKey]ergoLintFinding{}
	for _, f := range got {
		k := findingKey{
			Code: f.Code, Rule: f.Rule, Severity: f.Severity,
			File: f.File, Offset: f.Offset, Length: f.Length, Line: f.Line, Column: f.Column,
		}
		gotSet[k] = f
	}
	var missing []string
	for k, wf := range wantSet {
		if _, ok := gotSet[k]; ok {
			continue
		}
		missing = append(missing, fmt.Sprintf("%s (%s) %s:%d:%d [%d..%d]: %s", wf.Code, wf.Rule, wf.File, wf.Line, wf.Column, wf.Offset, wf.Offset+wf.Length, wf.Message))
	}
	var extra []string
	for k, gf := range gotSet {
		if _, ok := wantSet[k]; ok {
			continue
		}
		extra = append(extra, fmt.Sprintf("%s (%s) %s:%d:%d [%d..%d]: %s", gf.Code, gf.Rule, gf.File, gf.Line, gf.Column, gf.Offset, gf.Offset+gf.Length, gf.Message))
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Errorf("%s parity mismatch: missing %d, extra %d (want %d, got %d)\n  missing (first 15):\n    %s\n  extra (first 15):\n    %s",
			label, len(missing), len(extra), len(want), len(got),
			strings.Join(firstN(missing, 15), "\n    "),
			strings.Join(firstN(extra, 15), "\n    "))
	}
}

func firstN(xs []string, n int) []string {
	if len(xs) <= n {
		return xs
	}
	return xs[:n]
}

// TestCompilerLintSelfHost exercises self-hosted compiler/lint across config
// validation, file-name-case path normalization, planted fixtures/suppressions,
// and parity between in-process linked compiler/lint and the compiled lintdump binary.
func TestCompilerLintSelfHost(t *testing.T) {
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()

	t.Run("ConfigAndFileCase", func(t *testing.T) {
		cfgCases := []struct {
			name    string
			json    string
			presets []string
			wantErr bool
		}{
			{"empty-default", `{"version":1}`, nil, false},
			{"strict-layout", `{"version":1,"extends":["strict","layout"]}`, nil, false},
			{"bad-version", `{"version":2}`, nil, true},
			{"missing-version", `{"rules":{}}`, nil, true},
			{"dup-key-root", `{"version":1,"version":1}`, nil, true},
			{"dup-key-rules", `{"version":1,"rules":{"long-file":"hint","long-file":"warning"}}`, nil, true},
			{"trailing-garbage", `{"version":1} true`, nil, true},
			{"unknown-preset", `{"version":1,"extends":["no-such-preset"]}`, nil, true},
			{"dup-preset", `{"version":1,"extends":["strict"]}`, []string{"strict"}, true},
			{"unknown-rule", `{"version":1,"rules":{"unknown-rule":"error"}}`, nil, true},
			{"reserved-rule-runner", `{"version":1,"rules":{"lint-runner":"off"}}`, nil, true},
			{"reserved-rule-sup", `{"version":1,"rules":{"invalid-suppression":"off"}}`, nil, true},
			{"negative-maxFileLines", `{"version":1,"rules":{"long-file":{"options":{"maxFileLines":-1}}}}`, nil, true},
			{"file-name-case-snake-dirs", `{"version":1,"rules":{"file-name-case":{"severity":"warning","options":{"case":"snake_case","dirs":true}}}}`, nil, false},
			{"file-name-case-bad-style", `{"version":1,"rules":{"file-name-case":{"options":{"case":"screaming"}}}}`, nil, true},
			{"seam-empty-entries", `{"version":1,"rules":{"seam-entrypoints":{"options":{"seams":[{"root":"a","entries":[]}]}}}}`, nil, true},
			{"seam-entry-outside", `{"version":1,"rules":{"seam-entrypoints":{"options":{"seams":[{"root":"a","entries":["b/main"]}]}}}}`, nil, true},
			{"long-file-zero", `{"version":1,"rules":{"long-file":{"severity":"hint","options":{"maxFileLines":0}}}}`, nil, false},
		}
		for _, tc := range cfgCases {
			got := must(t)(linked.LintConfigValidate(ctx, tc.json, tc.presets, nil))
			gotErr := strings.HasPrefix(got, "bad ")
			if gotErr != tc.wantErr {
				t.Errorf("%s: ergo=%q gotErr=%v wantErr=%v", tc.name, got, gotErr, tc.wantErr)
			}
		}

		pathCases := []struct {
			rel   string
			style string
			dirs  bool
			want  string
		}{
			{"pkg/FileName.ergo", "snake_case", false, "1 pkg/file_name.ergo\n"},
			{"pkg/fileName_test.ergo", "snake_case", false, "1 pkg/file_name_test.ergo\n"},
			{"pkg/File_Name_law.ergo", "kebab-case", true, "1 pkg/file-name_law.ergo\n"},
			{"cmd/MyBin/MainFile.ergo", "camelCase", true, "1 cmd/myBin/mainFile.ergo\n"},
			{"sub/MyDir/FooBar.ergo", "PascalCase", true, "1 Sub/MyDir/FooBar.ergo\n"},
			{"sub/already_snake.ergo", "snake_case", false, "1 sub/already_snake.ergo\n"},
		}
		for _, tc := range pathCases {
			gotStr := must(t)(linked.LintFileCasePath(ctx, tc.rel, tc.style, tc.dirs))
			if gotStr != tc.want {
				t.Errorf("fileCase(%q,%q,%v): got %q, want %q", tc.rel, tc.style, tc.dirs, gotStr, tc.want)
			}
		}
	})

	t.Run("PlantedFixtures", func(t *testing.T) {
		tmp := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmp, "ergo.mod"), []byte("module example.com/app\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{
			"dom/dom.ergo": "// Writer writes lines.\ntype Writer {\n\tWrite(s string),\n}\n\ntype Status = Active{} | Retired{}\n\nfunc Keep(x int) int { x }\n",
			"impl/impl.ergo": "import example.com/app/dom\n\ntype StdWriter {} implements dom.Writer\n\nfunc Write(_ StdWriter, _ string) {}\n\nfunc Helper(a int, b int, c int, d int, e int, f int) int {\n\tlet mut x = a\n\tx = x\n\tx\n}\n",
			"app/BadFile_helpers.ergo": "import example.com/app/dom\nimport example.com/app/impl\nimport go strings\n\n// shape comment triggers no-comments\nfunc BadShape[T](n int) int {\n\t// impl helper\n\tlet z = impl.Helper(1, 2, 3, 4, 5, 6)\n\tlet mut y = n\n\t// ergo-lint-disable-next-line self-assignment -- keep\n\ty = y\n\tlet _ = strings.TrimSpace(\"a\")\n\t// let skipped = 1\n\tlet w = z + y\n\t// ergo-lint-disable-next-line unknown-rule-xyz -- bad\n\tmatch n {\n\tcase 1:\n\t\treturn w + 10\n\tcase 2:\n\t\treturn w + 10\n\tcase _:\n\t\treturn y\n\t}\n}\n\nfunc run(s dom.Status) int {\n\tmatch s {\n\tcase dom.Active:\n\t\t1\n\tcase dom.Retired:\n\t\t0\n\t}\n}\n\ntest EmptyTest {\n\tlet v = 1\n\tlet _ = v\n}\n",
		}
		for rel, content := range files {
			full := filepath.Join(tmp, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		as, _, err := sketchfront.CheckTree(tmp)
		if err != nil {
			t.Fatalf("CheckTree planted fixtures: %v", err)
		}
		cfgJSON := buildParityConfigJSON(map[string]any{
			"file-name-case": map[string]any{
				"severity": "warning",
				"options":  map[string]any{"case": "snake_case", "dirs": true},
			},
			"long-file": map[string]any{
				"severity": "hint",
				"options":  map[string]any{"maxFileLines": 25},
			},
		})
		seenRules := map[string]int{}
		seenSups := map[string]string{}
		for _, a := range as {
			res := runLinkedSourcesLint(t, ctx, cfgJSON, nil, false, []sketchfront.Analysis{a}, nil)
			if !res.Checked {
				t.Fatalf("%s unchecked (diags=%v)", a.Root().Path, a.Diagnostics)
			}
			for _, f := range res.Findings {
				seenRules[f.Rule]++
				if f.Rule == "" {
					seenRules[f.Code]++
				}
			}
			for _, s := range res.Suppressions {
				seenSups[s.Rule] = s.Status
			}
		}
		for _, wantRule := range []string{
			"self-assignment",
			"long-parameter-list",
			"no-comments",
			"narration-comment",
			"commented-code",
			"unused-type-parameter",
			"identical-arms",
			"vacuous-test",
			"file-name-case",
			"L001",
		} {
			if seenRules[wantRule] == 0 {
				t.Errorf("planted fixtures missing expected rule %q; seen=%v", wantRule, seenRules)
			}
		}
		if got := seenSups["self-assignment"]; got != "applied" {
			t.Errorf("expected self-assignment suppression applied in app, got %q (%v)", got, seenSups)
		}
	})

	needsBuild(t)
	bin := lintDumpBin(t, ctx)

	corpusDirs := []struct {
		name string
		dir  string
	}{
		{"compiler", filepath.Join(repoRoot(), "compiler")},
		{"std", stdDir()},
	}
	modsDir := filepath.Join(repoRoot(), "modules")
	entries, err := os.ReadDir(modsDir)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			mDir := filepath.Join(modsDir, e.Name())
			if _, statErr := os.Stat(filepath.Join(mDir, "ergo.mod")); statErr == nil {
				corpusDirs = append(corpusDirs, struct {
					name string
					dir  string
				}{"modules/" + e.Name(), mDir})
			}
		}
	}

	parityConfig := buildParityConfigJSON(map[string]any{
		"long-file":               map[string]any{"severity": "hint", "options": map[string]any{"maxFileLines": 800}},
		"wide-directory":          map[string]any{"severity": "hint", "options": map[string]any{"maxDirectoryMembers": 12}},
		"wide-observed-interface": map[string]any{"severity": "hint", "options": map[string]any{"maxSurfaceList": 12}},
	})

	for _, c := range corpusDirs {
		t.Run("Corpus_"+c.name, func(t *testing.T) {
			as, _, err := sketchfront.CheckTree(c.dir)
			if err != nil {
				t.Fatalf("CheckTree(%s): %v", c.dir, err)
			}
			diskRoots := map[string]string{}
			for _, a := range as {
				for _, p := range a.Packages() {
					m := a.ModuleOf(p)
					if p.Module == "" {
						diskRoots[m] = c.dir
					}
				}
			}
			var checked []sketchfront.Analysis
			for _, a := range as {
				if lintpacks.InputOf(a).Checked {
					checked = append(checked, a)
				}
			}
			if len(checked) == 0 {
				t.Fatalf("%s: no checked packages in corpus", c.name)
			}
			linkedRes := runLinkedSourcesLint(t, ctx, parityConfig, nil, false, checked, nil)
			dumpRes := runLintDumpOnAnalyses(t, ctx, bin, parityConfig, nil, false, checked, diskRoots)
			compareErgoFindings(t, c.name, linkedRes.Findings, dumpRes.Findings)
			t.Logf("%s: compared %d linked findings vs %d lintdump findings cleanly (%d/%d checked pkgs)", c.name, len(linkedRes.Findings), len(dumpRes.Findings), len(checked), len(as))
		})
	}
}

func BenchmarkLintSelfHost(b *testing.B) {
	ctx := context.Background()
	compilerDir := filepath.Join(repoRoot(), "compiler", "lint")
	entries, err := os.ReadDir(compilerDir)
	if err != nil {
		b.Fatal(err)
	}
	var srcs []string
	var rels []string
	var totalBytes int64
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".ergo") {
			continue
		}
		p := filepath.Join(compilerDir, e.Name())
		data, err := os.ReadFile(p)
		if err != nil {
			b.Fatal(err)
		}
		src := string(data)
		totalBytes += int64(len(src))
		rels = append(rels, "lint/"+e.Name())
		srcs = append(srcs, src)
	}
	cfgJSON := buildParityConfigJSON(map[string]any{
		"file-name-case": map[string]any{"severity": "warning", "options": map[string]any{"case": "snake_case"}},
		"long-file":      map[string]any{"severity": "hint", "options": map[string]any{"maxFileLines": 800}},
	})
	fileIdx := make([]int, len(rels))
	pkgMeta := []string{"ergo.local/prototype/compiler", "compiler/lint", "lint", "lint", ""}

	b.Run("SelfHost", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(totalBytes)
		for i := 0; i < b.N; i++ {
			res, err := linked.LintSourcesJSON(ctx, cfgJSON, nil, false, false, pkgMeta, []string{""}, []string{""}, fileIdx, rels, srcs, nil, 1)
			if err != nil || !strings.HasPrefix(res, "ok\n") {
				b.Fatal(err, res)
			}
		}
	})
}
