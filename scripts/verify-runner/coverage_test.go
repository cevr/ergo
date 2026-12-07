package verifyrunner_test

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type stepEntry struct {
	name    string
	timeout int
	memory  string
	cmd     string
	targets []string
	omit    []string
	isGate  bool
}

type exclusionEntry struct {
	pkg    string
	reason string
	line   int
}

type coverageInput struct {
	packages    []string
	fastGate    map[string]bool
	fullGate    map[string]bool
	omittedGate map[string]bool
	steps       []stepEntry
	exclusions  []exclusionEntry
	hasGateFull bool
}

var (
	ergoDeclPattern = regexp.MustCompile("(?m)^[ \t]*(?:test|law)[ \t]+[A-Za-z_]")
	makeRulePattern = regexp.MustCompile("(?m)^(test[A-Za-z0-9_-]*):(.*)$")
	memPattern      = regexp.MustCompile("^[0-9]+[KMG]$")
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Clean(filepath.Join(wd, "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("locate repo root from %s: %v", wd, err)
	}
	return root
}

func TestPackageCoverage(t *testing.T) {
	root := repoRoot(t)
	input, err := collectCoverageInput(root)
	if err != nil {
		t.Fatal(err)
	}
	problems := auditCoverage(input)
	for _, p := range problems {
		t.Error(p)
	}
}

func TestExclusionsFormatAndConflicts(t *testing.T) {
	if _, err := parseExclusions("pkg/a\t\n"); err == nil {
		t.Error("empty exclusion reason was accepted")
	}
	if _, err := parseExclusions("pkg/a\n"); err == nil {
		t.Error("exclusion without tab separator was accepted")
	}
	if _, err := parseExclusions("\treason\n"); err == nil {
		t.Error("exclusion with empty package was accepted")
	}

	dup := coverageInput{
		packages: []string{"pkg/a"},
		exclusions: []exclusionEntry{
			{pkg: "pkg/a", reason: "needs macOS", line: 1},
			{pkg: "pkg/a", reason: "needs macOS", line: 2},
		},
	}
	if problems := auditCoverage(dup); len(problems) == 0 {
		t.Error("package excluded twice was accepted")
	}

	both := coverageInput{
		packages: []string{"pkg/a"},
		steps:    []stepEntry{{name: "step-a", targets: []string{"pkg/a"}}},
		exclusions: []exclusionEntry{
			{pkg: "pkg/a", reason: "red at main: test", line: 1},
		},
	}
	if problems := auditCoverage(both); len(problems) == 0 {
		t.Error("package in both steps.txt and exclusions.txt was accepted")
	}

	none := coverageInput{
		packages: []string{"pkg/a"},
	}
	if problems := auditCoverage(none); len(problems) == 0 {
		t.Error("package in zero places was accepted")
	}
}

func TestStepsParsing(t *testing.T) {
	valid := strings.Join([]string{
		"# comment",
		"",
		"build-ergo 1800 8G go build -o bin/ergo ./cmd/ergo",
		"@tests ./internal/selfhostcheck 5400 48G",
		"@when cmd/ergo cli-fresh-stores-race 1800 8G make -C cmd/ergo race-fresh-stores",
	}, "\n") + "\n"
	steps, err := parseSteps(valid, nil, nil, nil)
	if err != nil {
		t.Fatalf("valid steps rejected: %v", err)
	}
	if len(steps) != 3 {
		t.Fatalf("got %d steps, want 3", len(steps))
	}
	if _, err := parseSteps("badline\n", nil, nil, nil); err == nil {
		t.Error("malformed step line was accepted")
	}
	if _, err := parseSteps("dup 10 8G true\ndup 10 8G true\n", nil, nil, nil); err == nil {
		t.Error("duplicate step name was accepted")
	}

	partialSteps := strings.Join([]string{
		"s1 10 8G go test -count=1 -short ./pkg/a",
		"s2 10 8G go test -count=1 -run '^TestOne$' ./pkg/a",
		"s3 10 8G make -C cmd/ergo race-fresh-stores",
		"s4 10 8G go test -count=1 ./pkg/a",
	}, "\n") + "\n"
	parsed, err := parseSteps(partialSteps, []string{"pkg/a", "cmd/ergo"}, nil, nil)
	if err != nil {
		t.Fatalf("parseSteps failed: %v", err)
	}
	if len(parsed[0].targets) != 0 {
		t.Errorf("-short go test claimed whole-package coverage: %v", parsed[0].targets)
	}
	if len(parsed[1].targets) != 0 {
		t.Errorf("-run go test claimed whole-package coverage: %v", parsed[1].targets)
	}
	if len(parsed[2].targets) != 0 {
		t.Errorf("make -C cmd/ergo race-fresh-stores claimed whole-package coverage: %v", parsed[2].targets)
	}
	if !slices.Equal(parsed[3].targets, []string{"pkg/a"}) {
		t.Errorf("whole-package go test got %v, want [pkg/a]", parsed[3].targets)
	}
}

// TestNativertMakefileTestTargetsCovered keeps every compiler/nativert test-*
// make target wired into the runner: each rule but the `test` aggregate is a
// target of a "make -C compiler/nativert" step in steps.txt, or an
// exclusions.txt row for a fact of the host (test-free-arm64 needs an aarch64
// emulator this host lacks). A "red at main" or "frozen" row is refused: a red
// nativert target is a step's red, with a void.txt row naming its fix, never a
// skip. A red row is how the scope and heap targets sat unused after the fix
// that made them build (known-reds.md 2026-12-04).
// Mutant it kills: runner-drops-nativert-scope-step (testdata/mutants.json).
func TestNativertMakefileTestTargetsCovered(t *testing.T) {
	root := repoRoot(t)
	rules, _, err := discoverNativertTargets(root)
	if err != nil {
		t.Fatal(err)
	}
	stepsBytes, err := os.ReadFile(filepath.Join(root, "scripts", "verify-runner", "steps.txt"))
	if err != nil {
		t.Fatal(err)
	}
	steps, err := parseSteps(string(stepsBytes), nil, rules, nil)
	if err != nil {
		t.Fatal(err)
	}
	invoked := map[string]bool{}
	for _, s := range steps {
		for _, target := range nativertMakeTargets(s.cmd) {
			invoked[target] = true
			for _, pkg := range expandMakeTargets("compiler/nativert", target, rules) {
				invoked[strings.TrimPrefix(pkg, "compiler/nativert:")] = true
			}
		}
	}
	exBytes, err := os.ReadFile(filepath.Join(root, "scripts", "verify-runner", "exclusions.txt"))
	if err != nil {
		t.Fatal(err)
	}
	exclusions, err := parseExclusions(string(exBytes))
	if err != nil {
		t.Fatal(err)
	}
	skippable := map[string]bool{}
	var redRows []string
	for _, e := range exclusions {
		name, ok := strings.CutPrefix(e.pkg, "compiler/nativert:")
		if !ok {
			continue
		}
		if isRedOrFrozenReason(e.reason) {
			redRows = append(redRows, fmt.Sprintf("exclusions.txt:%d: %s carries %q", e.line, e.pkg, e.reason))
			continue
		}
		skippable[name] = true
	}
	var missing []string
	for name := range rules {
		if name == "test" || invoked[name] || skippable[name] {
			continue
		}
		missing = append(missing, name)
	}
	slices.Sort(missing)
	for _, name := range missing {
		t.Errorf("compiler/nativert's %s is not a make target of any step in steps.txt and has no exclusions.txt row; wire it into a step or give a verifiable reason it cannot run", name)
	}
	for _, row := range redRows {
		t.Errorf("%s: a red or frozen compiler/nativert target is a step's red (void.txt names the fix), not a runner skip", row)
	}
}

// nativertMakeTargets returns the target words of a "make -C compiler/nativert"
// step command: the words stepTargets expands.
func nativertMakeTargets(cmd string) []string {
	fields := strings.Fields(cmd)
	if len(fields) < 4 || fields[0] != "make" || fields[1] != "-C" || cleanRel(fields[2]) != "compiler/nativert" {
		return nil
	}
	var out []string
	for _, tok := range fields[3:] {
		if strings.Contains(tok, "=") || strings.HasPrefix(tok, "-") {
			continue
		}
		out = append(out, tok)
	}
	return out
}

func collectCoverageInput(root string) (coverageInput, error) {
	goPkgs, rootModuleGo, err := discoverGoTestPackages(root)
	if err != nil {
		return coverageInput{}, err
	}
	ergoPkgs, err := discoverErgoPackages(root)
	if err != nil {
		return coverageInput{}, err
	}
	makeRules, nativertTargets, err := discoverNativertTargets(root)
	if err != nil {
		return coverageInput{}, err
	}

	allSet := map[string]bool{}
	var allPkgs []string
	addPkg := func(p string) {
		if !allSet[p] {
			allSet[p] = true
			allPkgs = append(allPkgs, p)
		}
	}
	for _, p := range goPkgs {
		addPkg(p)
	}
	for _, p := range ergoPkgs {
		addPkg(p)
	}
	for _, p := range nativertTargets {
		addPkg(p)
	}
	nb2Laws := "compiler/nb2/nb2laws.sh"
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(nb2Laws))); err == nil {
		addPkg(nb2Laws)
	}
	slices.Sort(allPkgs)

	stepsBytes, err := os.ReadFile(filepath.Join(root, "scripts", "verify-runner", "steps.txt"))
	if err != nil {
		return coverageInput{}, err
	}
	defaultExamples, moduleDefaultPkgs, moduleFullTierPkgs, moduleGoPkgs, err := discoverExamplesAndModules(root)
	if err != nil {
		return coverageInput{}, err
	}
	steps, err := parseSteps(string(stepsBytes), goPkgs, makeRules, func() []string {
		var out []string
		out = append(out, defaultExamples...)
		out = append(out, moduleDefaultPkgs...)
		out = append(out, moduleGoPkgs...)
		return out
	}())
	if err != nil {
		return coverageInput{}, err
	}

	exBytes, err := os.ReadFile(filepath.Join(root, "scripts", "verify-runner", "exclusions.txt"))
	if err != nil {
		return coverageInput{}, err
	}
	exclusions, err := parseExclusions(string(exBytes))
	if err != nil {
		return coverageInput{}, err
	}

	fastGate, err := computeFastGate(root, rootModuleGo, moduleDefaultPkgs, ergoPkgs)
	if err != nil {
		return coverageInput{}, err
	}

	var gateOmit []string
	hasGateFull := false
	for _, s := range steps {
		if s.isGate {
			hasGateFull = true
			gateOmit = append(gateOmit, s.omit...)
		}
	}
	fullGate := map[string]bool{}
	if hasGateFull {
		fullGate, err = computeFullGate(root, rootModuleGo, gateOmit, defaultExamples, moduleDefaultPkgs, moduleFullTierPkgs, moduleGoPkgs, ergoPkgs)
		if err != nil {
			return coverageInput{}, err
		}
	}

	omittedSet := map[string]bool{}
	for _, d := range gateOmit {
		for _, pkg := range allPkgs {
			if pkg == d || strings.HasPrefix(pkg, d+"/") {
				omittedSet[pkg] = true
			}
		}
	}
	return coverageInput{
		packages:    allPkgs,
		fastGate:    fastGate,
		fullGate:    fullGate,
		omittedGate: omittedSet,
		steps:       steps,
		exclusions:  exclusions,
		hasGateFull: hasGateFull,
	}, nil
}

func auditCoverage(in coverageInput) []string {
	var problems []string
	known := map[string]bool{}
	for _, p := range in.packages {
		known[p] = true
	}

	exclByPkg := map[string][]exclusionEntry{}
	for _, e := range in.exclusions {
		if !known[e.pkg] {
			problems = append(problems, fmt.Sprintf("exclusions.txt:%d: unknown or stale package %q", e.line, e.pkg))
		}
		exclByPkg[e.pkg] = append(exclByPkg[e.pkg], e)
	}

	stepsByPkg := map[string][]string{}
	for _, s := range in.steps {
		if s.isGate {
			continue
		}
		seenInStep := map[string]bool{}
		for _, target := range s.targets {
			if seenInStep[target] {
				continue
			}
			seenInStep[target] = true
			stepsByPkg[target] = append(stepsByPkg[target], s.name)
		}
	}

	for _, pkg := range in.packages {
		var places []string
		excls := exclByPkg[pkg]
		for _, e := range excls {
			places = append(places, fmt.Sprintf("exclusions.txt:%d", e.line))
		}
		stepNames := stepsByPkg[pkg]
		for _, sn := range stepNames {
			places = append(places, "steps.txt:"+sn)
		}

		// A package in steps.txt is already explicitly covered by the runner;
		// gate-full's blanket sweeps (examples, go test) do not double-count it.
		// A package in exclusions.txt with a red/frozen reason may overlap the
		// full/fast gate's blanket ./..., since those gates do not run it green;
		// any other exclusion overlapping a gate is an error.
		if len(stepNames) == 0 {
			allowRedOverlay := len(excls) == 1 && isRedOrFrozenReason(excls[0].reason)
			if !allowRedOverlay {
				if in.fullGate[pkg] {
					places = append(places, "full-gate")
				} else if in.fastGate[pkg] && !in.omittedGate[pkg] {
					places = append(places, "fast-gate")
				}
			}
		}

		if len(places) == 0 {
			problems = append(problems, fmt.Sprintf("%s: accounted for in none of {fast gate, full gate, steps.txt, exclusions.txt}", pkg))
		} else if len(places) > 1 {
			problems = append(problems, fmt.Sprintf("%s: accounted for in %d places (%s)", pkg, len(places), strings.Join(places, ", ")))
		}
	}

	slices.Sort(problems)
	return problems
}

func isRedOrFrozenReason(reason string) bool {
	lower := strings.ToLower(strings.TrimSpace(reason))
	return strings.HasPrefix(lower, "red at main:") || strings.HasPrefix(lower, "frozen:")
}

func parseExclusions(text string) ([]exclusionEntry, error) {
	var out []exclusionEntry
	scanner := bufio.NewScanner(strings.NewReader(text))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		pkg, reason, ok := strings.Cut(raw, "\t")
		if !ok {
			return nil, fmt.Errorf("exclusions.txt:%d: want <package>\t<reason>, got %q", lineNo, raw)
		}
		pkg = strings.TrimSpace(pkg)
		reason = strings.TrimSpace(reason)
		if pkg == "" {
			return nil, fmt.Errorf("exclusions.txt:%d: empty package name", lineNo)
		}
		if reason == "" {
			return nil, fmt.Errorf("exclusions.txt:%d: %s has empty reason", lineNo, pkg)
		}
		out = append(out, exclusionEntry{pkg: pkg, reason: reason, line: lineNo})
	}
	return out, scanner.Err()
}

func parseSteps(text string, goPkgs []string, makeRules map[string][]string, examplesPkgs []string) ([]stepEntry, error) {
	var steps []stepEntry
	names := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(text))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		var entry stepEntry
		switch fields[0] {
		case "@tests":
			if len(fields) != 4 {
				return nil, fmt.Errorf("steps.txt:%d: @tests expects 4 fields, got %d", lineNo, len(fields))
			}
			pkg := cleanRel(fields[1])
			tmo, err := strconv.Atoi(fields[2])
			if err != nil || tmo <= 0 || !memPattern.MatchString(fields[3]) {
				return nil, fmt.Errorf("steps.txt:%d: invalid @tests timeout or memory in %q", lineNo, line)
			}
			entry = stepEntry{name: "@tests:" + pkg, timeout: tmo, memory: fields[3], cmd: pkg, targets: []string{pkg}}
		case "@when":
			if len(fields) < 6 {
				return nil, fmt.Errorf("steps.txt:%d: @when expects >=6 fields, got %d", lineNo, len(fields))
			}
			tmo, err := strconv.Atoi(fields[3])
			if err != nil || tmo <= 0 || !memPattern.MatchString(fields[4]) {
				return nil, fmt.Errorf("steps.txt:%d: invalid @when timeout or memory in %q", lineNo, line)
			}
			cmd := strings.Join(fields[5:], " ")
			entry = stepEntry{name: fields[2], timeout: tmo, memory: fields[4], cmd: cmd}
		default:
			if len(fields) < 4 {
				return nil, fmt.Errorf("steps.txt:%d: expected NAME TIMEOUT MEMORY COMMAND, got %q", lineNo, line)
			}
			tmo, err := strconv.Atoi(fields[1])
			if err != nil || tmo <= 0 || !memPattern.MatchString(fields[2]) {
				return nil, fmt.Errorf("steps.txt:%d: invalid timeout or memory in %q", lineNo, line)
			}
			cmd := strings.Join(fields[3:], " ")
			entry = stepEntry{name: fields[0], timeout: tmo, memory: fields[2], cmd: cmd}
		}
		if names[entry.name] {
			return nil, fmt.Errorf("steps.txt:%d: duplicate step name %q", lineNo, entry.name)
		}
		names[entry.name] = true
		if len(entry.targets) == 0 {
			entry.targets, entry.omit, entry.isGate = stepTargets(entry.cmd, goPkgs, makeRules, examplesPkgs)
		}
		steps = append(steps, entry)
	}
	return steps, scanner.Err()
}

func stepTargets(cmd string, goPkgs []string, makeRules map[string][]string, examplesPkgs []string) (targets []string, omit []string, isGate bool) {
	fields := strings.Fields(cmd)
	for _, f := range fields {
		if strings.HasPrefix(f, "ERGO_GATE_OMIT=") {
			raw := strings.TrimPrefix(f, "ERGO_GATE_OMIT=")
			for _, d := range strings.Split(raw, ",") {
				if d = cleanRel(d); d != "" {
					omit = append(omit, d)
				}
			}
		}
		if strings.Contains(f, "scripts/gate.sh") && slices.Contains(fields, "--full") {
			isGate = true
		}
	}
	if isGate {
		return nil, omit, true
	}

	if slices.Contains(fields, "./scripts/examples") {
		targets = append(targets, examplesPkgs...)
	}

	// make -C <dir> <target>...
	if len(fields) >= 4 && fields[0] == "make" && fields[1] == "-C" {
		dir := cleanRel(fields[2])
		if dir == "compiler/nativert" {
			for _, tok := range fields[3:] {
				if strings.Contains(tok, "=") || strings.HasPrefix(tok, "-") {
					continue
				}
				targets = append(targets, expandMakeTargets(dir, tok, makeRules)...)
			}
		}
	}

	// go test ... <pkg-or-pattern> (whole-package runs only; -short/-run/-skip are partial)
	if len(fields) >= 3 && fields[0] == "go" && fields[1] == "test" && !isPartialGoTest(fields[2:]) {
		for _, tok := range fields[2:] {
			if strings.HasPrefix(tok, "-") {
				continue
			}
			if prefix, ok := strings.CutSuffix(tok, "/..."); ok {
				prefix = cleanRel(prefix)
				for _, gp := range goPkgs {
					if gp == prefix || strings.HasPrefix(gp, prefix+"/") {
						targets = append(targets, gp)
					}
				}
			} else if strings.HasPrefix(tok, "./") {
				rel := cleanRel(tok)
				if slices.Contains(goPkgs, rel) {
					targets = append(targets, rel)
				}
			}
		}
	}

	// bin/ergo test ./pkg
	for i := 0; i+2 < len(fields); i++ {
		if (fields[i] == "bin/ergo" || fields[i] == "./bin/ergo") && fields[i+1] == "test" {
			for _, tok := range fields[i+2:] {
				if strings.HasPrefix(tok, "-") {
					continue
				}
				targets = append(targets, cleanRel(tok))
			}
		}
	}

	// sh compiler/nb2/nb2laws.sh
	if len(fields) >= 2 && fields[0] == "sh" && strings.HasSuffix(fields[1], ".sh") {
		targets = append(targets, cleanRel(fields[1]))
	}
	return targets, omit, false
}

func expandMakeTargets(dir, target string, makeRules map[string][]string) []string {
	var out []string
	var visit func(t string)
	seen := map[string]bool{}
	visit = func(t string) {
		if seen[t] {
			return
		}
		seen[t] = true
		deps := makeRules[t]
		sub := false
		for _, d := range deps {
			if strings.HasPrefix(d, "test-") {
				sub = true
				visit(d)
			}
		}
		if !sub {
			out = append(out, dir+":"+t)
		}
	}
	visit(target)
	return out
}

func discoverGoTestPackages(root string) (all []string, rootMod map[string]bool, err error) {
	rootMod = map[string]bool{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "testdata" || name == "vendor" || name == "node_modules" || name == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		dir := filepath.Dir(p)
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !slices.Contains(all, rel) {
			all = append(all, rel)
			if nearestGoMod(root, dir) == root && !hasIgnoredGoPathComponent(rel) {
				rootMod[rel] = true
			}
		}
		return nil
	})
	slices.Sort(all)
	return all, rootMod, err
}

func isPartialGoTest(args []string) bool {
	for _, tok := range args {
		if tok == "-short" || tok == "-run" || strings.HasPrefix(tok, "-run=") || tok == "-skip" || strings.HasPrefix(tok, "-skip=") {
			return true
		}
	}
	return false
}

func hasIgnoredGoPathComponent(rel string) bool {
	if rel == "." {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if strings.HasPrefix(seg, "_") || strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

func nearestGoMod(root, dir string) string {
	cur := dir
	for {
		if _, err := os.Stat(filepath.Join(cur, "go.mod")); err == nil {
			return cur
		}
		if cur == root {
			return ""
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func discoverErgoPackages(root string) ([]string, error) {
	trees := []string{"compiler", "std", "examples", "modules", "models", "site"}
	var pkgs []string
	seen := map[string]bool{}
	for _, tree := range trees {
		baseDir := filepath.Join(root, tree)
		if _, err := os.Stat(baseDir); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(baseDir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "testdata" || name == "origin" || name == "ergo.bind" || name == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".ergo") {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if !ergoDeclPattern.Match(data) {
				return nil
			}
			rel, err := filepath.Rel(root, filepath.Dir(p))
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if !seen[rel] {
				seen[rel] = true
				pkgs = append(pkgs, rel)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(pkgs)
	return pkgs, nil
}

func discoverNativertTargets(root string) (map[string][]string, []string, error) {
	data, err := os.ReadFile(filepath.Join(root, "compiler", "nativert", "Makefile"))
	if err != nil {
		return nil, nil, err
	}
	rules := map[string][]string{}
	for _, m := range makeRulePattern.FindAllStringSubmatch(string(data), -1) {
		rules[m[1]] = strings.Fields(m[2])
	}
	var leaf []string
	for target, deps := range rules {
		if target == "test" {
			continue
		}
		hasSub := false
		for _, d := range deps {
			if strings.HasPrefix(d, "test-") {
				hasSub = true
				break
			}
		}
		if !hasSub {
			leaf = append(leaf, "compiler/nativert:"+target)
		}
	}
	slices.Sort(leaf)
	return rules, leaf, nil
}

func discoverExamplesAndModules(root string) (defaultExamples, moduleDefault, moduleFullTier, moduleGo []string, err error) {
	nonPrograms := map[string]bool{
		"editions":    true,
		"lintpack":    true,
		"model-paths": true,
	}
	exDir := filepath.Join(root, "examples")
	entries, err := os.ReadDir(exDir)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, e := range entries {
		if !e.IsDir() || nonPrograms[e.Name()] {
			continue
		}
		tagsBytes, err := os.ReadFile(filepath.Join(exDir, e.Name(), "tags"))
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(tagsBytes)) != "default" {
			continue
		}
		pkgs, err := ergoSubPackages(root, filepath.Join(exDir, e.Name()))
		if err != nil {
			return nil, nil, nil, nil, err
		}
		defaultExamples = append(defaultExamples, pkgs...)
	}

	modDir := filepath.Join(root, "modules")
	modEntries, err := os.ReadDir(modDir)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, e := range modEntries {
		if !e.IsDir() {
			continue
		}
		mRoot := filepath.Join(modDir, e.Name())
		fullOnly := map[string]bool{}
		if ftBytes, err := os.ReadFile(filepath.Join(mRoot, "full-tier")); err == nil {
			for _, line := range strings.Split(string(ftBytes), "\n") {
				line, _, _ = strings.Cut(line, "#")
				line = cleanRel(line)
				if line != "" {
					fullOnly["modules/"+e.Name()+"/"+line] = true
				}
			}
		}
		pkgs, err := ergoSubPackages(root, mRoot)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		for _, p := range pkgs {
			if fullOnly[p] {
				moduleFullTier = append(moduleFullTier, p)
			} else {
				moduleDefault = append(moduleDefault, p)
			}
		}
		if _, err := os.Stat(filepath.Join(mRoot, "go.mod")); err == nil {
			goDirs, _, err := discoverGoTestPackages(mRoot)
			if err != nil {
				return nil, nil, nil, nil, err
			}
			for _, gd := range goDirs {
				if gd == "." {
					moduleGo = append(moduleGo, "modules/"+e.Name())
				} else {
					moduleGo = append(moduleGo, "modules/"+e.Name()+"/"+gd)
				}
			}
		}
	}
	return defaultExamples, moduleDefault, moduleFullTier, moduleGo, nil
}

func ergoSubPackages(root, dir string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "testdata" || name == "origin" || name == "ergo.bind" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".ergo") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil || !ergoDeclPattern.Match(data) {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !seen[rel] {
			seen[rel] = true
			out = append(out, rel)
		}
		return nil
	})
	return out, err
}

func computeFastGate(root string, rootModGo map[string]bool, moduleDefault, ergoPkgs []string) (map[string]bool, error) {
	fast := map[string]bool{}
	hostPkgs := map[string]bool{"scripts/gate": true}
	for pkg := range rootModGo {
		if hostPkgs[pkg] {
			continue
		}
		onlyFull, err := isFullTierOnly(filepath.Join(root, filepath.FromSlash(pkg)))
		if err != nil {
			return nil, err
		}
		if !onlyFull {
			fast[pkg] = true
		}
	}
	ftBytes, err := os.ReadFile(filepath.Join(root, "scripts", "examples", "fast-tier.txt"))
	if err != nil {
		return nil, err
	}
	fastNames := map[string]bool{}
	for _, line := range strings.Split(string(ftBytes), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			fastNames[line] = true
		}
	}
	for _, ep := range ergoPkgs {
		if strings.HasPrefix(ep, "examples/") {
			parts := strings.Split(ep, "/")
			if len(parts) >= 2 && fastNames[parts[1]] {
				fast[ep] = true
			}
		}
	}
	for _, mp := range moduleDefault {
		fast[mp] = true
	}
	return fast, nil
}

func computeFullGate(root string, rootModGo map[string]bool, omit []string, defaultExamples, moduleDefault, moduleFullTier, moduleGo, ergoPkgs []string) (map[string]bool, error) {
	full := map[string]bool{}
	omitted := func(pkg string) bool {
		for _, dir := range omit {
			if pkg == dir || strings.HasPrefix(pkg, dir+"/") {
				return true
			}
		}
		return false
	}
	for pkg := range rootModGo {
		if !omitted(pkg) {
			full[pkg] = true
		}
	}
	if _, err := os.Stat(filepath.Join(root, "tools", "provenance", "go.mod")); err == nil {
		full["tools/provenance"] = true
	}
	for _, p := range defaultExamples {
		full[p] = true
	}
	for _, p := range moduleDefault {
		full[p] = true
	}
	for _, p := range moduleFullTier {
		full[p] = true
	}
	for _, p := range moduleGo {
		full[p] = true
	}
	for _, ep := range ergoPkgs {
		if strings.HasPrefix(ep, "compiler/") || strings.HasPrefix(ep, "std/") || ep == "std" || strings.HasPrefix(ep, "models/") {
			full[ep] = true
		}
	}
	return full, nil
}

func isFullTierOnly(dir string) (bool, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return false, err
	}
	fset := token.NewFileSet()
	tests := 0
	for _, file := range files {
		f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			return false, err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name == "TestMain" {
				continue
			}
			name := fn.Name.Name
			switch {
			case strings.HasPrefix(name, "Fuzz"), strings.HasPrefix(name, "Example"):
				return false, nil
			case !strings.HasPrefix(name, "Test"):
				continue
			}
			tests++
			if fn.Body == nil || len(fn.Body.List) == 0 || !callsNeedsBuild(fn.Body.List[0]) {
				return false, nil
			}
		}
	}
	return tests > 0, nil
}

func callsNeedsBuild(s ast.Stmt) bool {
	var expr ast.Expr
	switch s := s.(type) {
	case *ast.ExprStmt:
		expr = s.X
	case *ast.AssignStmt:
		if len(s.Rhs) != 1 {
			return false
		}
		expr = s.Rhs[0]
	default:
		return false
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	id, ok := call.Fun.(*ast.Ident)
	return ok && id.Name == "needsBuild"
}

func cleanRel(p string) string {
	p = filepath.ToSlash(filepath.Clean(strings.TrimSpace(p)))
	return strings.TrimPrefix(p, "./")
}
