package main

// Validate the selected Effect behavior mapping. Each case records where its
// behavior is specified upstream (file, line and test label at the pinned
// commit) as provenance text; Ergo keeps no copy of the upstream corpus, so
// the record is checked for shape, and its evidence must be a test Git
// tracks in the repository: a Go test in a *_test.go file, which proves its
// case in a subtest named after the case id (the test's body holds
// t.Run("<id>", ...), and check --run requires that subtest to run and
// pass), or an Ergo test or law in a .ergo file of an Ergo module, which
// check --run runs with ergo test and requires to print its ok line.

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const mappingRelative = "conformance/effect-cases.json"

// ergoEvidenceTimeout bounds one Ergo evidence run; a run that hits it is
// reported as hung.
const ergoEvidenceTimeout = "300s"

var (
	mappingStatuses = []string{"covered", "difference", "pending", "unsupported"}
	mappingCaseID   = regexp.MustCompile(`^effect\.[a-z0-9.-]+$`)
	mappingTestName = regexp.MustCompile(`^Test[A-Za-z0-9_]+$`)
	// ergoEvidenceName is an Ergo test or law name, optionally qualified by
	// the type or machine that declares it: law [<Type>.]<Name>.
	ergoEvidenceName = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)
	// ergoDeclaration matches a test or law declaration line; a member law
	// writes its own name, and the evidence may qualify it with its type.
	ergoDeclaration = regexp.MustCompile(`^\s*(?:test|law)\s+([A-Za-z0-9_]+)`)
)

// upstreamTestComponents are the path components that mark an upstream file
// as a test, as the pinned selection rule chose them.
var upstreamTestComponents = []string{"test", "tests", "typetest", "test-dts"}

func readMapping(path string) (map[string]any, error) {
	text, err := readText(path)
	var value any
	if err == nil {
		value, err = decodeJSON(text)
	}
	if err != nil {
		return nil, errors.New("mapping is not valid UTF-8 JSON")
	}
	mapping, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("mapping root must be an object")
	}
	return mapping, nil
}

// hasExactKeys is Python's set(value) == {keys...} for a json.loads object.
func hasExactKeys(value any, keys ...string) bool {
	object, ok := value.(map[string]any)
	if !ok || len(object) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := object[key]; !ok {
			return false
		}
	}
	return true
}

// positiveLine returns a json.loads int (never a bool or float) when it is at
// least 1, saturating lines too large for any file.
func positiveLine(value any) (int, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	line, ok := jsonInt(number)
	if !ok || line.Sign() < 1 {
		return 0, false
	}
	if !line.IsInt64() || line.Int64() > int64(^uint(0)>>1) {
		return int(^uint(0) >> 1), true
	}
	return int(line.Int64()), true
}

// evidenceKind is how an evidence test runs: as a Go test, or as an Ergo
// test or law.
type evidenceKind int

const (
	goEvidence evidenceKind = iota
	ergoEvidence
)

// evidenceTest is one evidence test: its Go package, as a ./-relative
// directory of the repository, and its name, or its Ergo package pattern and
// test or law name in a module.
type evidenceTest struct {
	kind      evidenceKind
	pkg, name string
	module    string // Ergo only: the module root, repository-relative
}

// key is the test's identity in its runner: the Go package, or the Ergo
// module's package.
func (t evidenceTest) key() string {
	if t.kind == ergoEvidence {
		return filepath.ToSlash(filepath.Join(t.module, t.pkg))
	}
	return t.pkg
}

// evidenceClaim is one case an evidence test claims to prove: a Go test must
// run the subtest named caseID and pass, and an Ergo test or law must print
// its ok line.
type evidenceClaim struct {
	test   evidenceTest
	caseID string
}

// subtest is the name go test gives the claim's subtest; an Ergo test or law
// prints its own name for every case it claims.
func (c evidenceClaim) subtest() string {
	if c.test.kind == ergoEvidence {
		return c.test.name
	}
	return c.test.name + "/" + c.caseID
}

// runsSubtest reports whether the top-level function test of the Go file
// contents calls <x>.Run with the string literal id as its first argument
// anywhere in its body. Comments, other strings and other functions do not
// count.
func runsSubtest(contents, test, id string) bool {
	file, err := parser.ParseFile(token.NewFileSet(), "", contents, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv != nil || function.Name.Name != test || function.Body == nil {
			continue
		}
		found := false
		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || found || len(call.Args) == 0 {
				return !found
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			literal, isLiteral := call.Args[0].(*ast.BasicLit)
			if ok && selector.Sel.Name == "Run" && isLiteral && literal.Kind == token.STRING {
				value, err := strconv.Unquote(literal.Value)
				found = err == nil && value == id
			}
			return !found
		})
		return found
	}
	return false
}

// validateMapping validates the mapping and its evidence tests under root and
// returns the evidence tests, sorted by package and name, each once, and the
// case claims, sorted by test and case.
func validateMapping(mapping map[string]any, root string) ([]evidenceTest, []evidenceClaim, error) {
	if !hasExactKeys(mapping, "schemaVersion", "sourceCommit", "cases") || pyType(mapping["schemaVersion"]) != "int" || !isPyInt(mapping["schemaVersion"], 1) || mapping["sourceCommit"] != pinnedCommit {
		return nil, nil, errors.New("mapping schema or upstream pin is invalid")
	}
	cases, ok := mapping["cases"].([]any)
	if !ok || len(cases) == 0 {
		return nil, nil, errors.New("mapping cases must be a nonempty list")
	}
	ids := map[string]bool{}
	type upstreamCase struct {
		path string
		line int
	}
	upstreamCases := map[upstreamCase]bool{}
	tests := map[evidenceTest]bool{}
	claims := map[evidenceClaim]bool{}
	for _, value := range cases {
		if !hasExactKeys(value, "id", "status", "upstream", "behavior", "limits", "evidence") {
			return nil, nil, errors.New("mapping case fields are invalid")
		}
		item := value.(map[string]any)
		identity, ok := item["id"].(string)
		if !ok || !mappingCaseID.MatchString(identity) || ids[identity] {
			return nil, nil, errors.New("mapping case id is invalid or duplicated")
		}
		ids[identity] = true
		status, ok := item["status"].(string)
		if !ok || !slices.Contains(mappingStatuses, status) {
			return nil, nil, fmt.Errorf("invalid status for %s", identity)
		}
		for _, key := range []string{"behavior", "limits"} {
			if text, ok := item[key].(string); !ok || pyStrip(text) == "" {
				return nil, nil, fmt.Errorf("behavior and limits are required for %s", identity)
			}
		}
		if !hasExactKeys(item["upstream"], "file", "line", "label") {
			return nil, nil, fmt.Errorf("invalid upstream case for %s", identity)
		}
		upstream := item["upstream"].(map[string]any)
		path, err := safeRelativePath(upstream["file"])
		if err != nil {
			return nil, nil, err
		}
		line, lineOK := positiveLine(upstream["line"])
		label, labelOK := upstream["label"].(string)
		if !isUpstreamTest(path) || !lineOK || !labelOK || pyStrip(label) == "" {
			return nil, nil, fmt.Errorf("upstream target is invalid for %s", identity)
		}
		key := upstreamCase{path, line}
		if upstreamCases[key] {
			return nil, nil, fmt.Errorf("duplicate upstream case for %s", identity)
		}
		upstreamCases[key] = true
		evidence, ok := item["evidence"].([]any)
		if !ok || (len(evidence) > 0) != (status == "covered" || status == "difference") {
			return nil, nil, fmt.Errorf("status/evidence misrepresentation for %s", identity)
		}
		for _, value := range evidence {
			if !hasExactKeys(value, "file", "test", "targets") {
				return nil, nil, fmt.Errorf("invalid evidence for %s", identity)
			}
			pointer := value.(map[string]any)
			file, err := safeRelativePath(pointer["file"])
			if err != nil {
				return nil, nil, err
			}
			test, testOK := pointer["test"].(string)
			if strings.HasSuffix(file, "_test.go") {
				if !testOK || !mappingTestName.MatchString(test) || !isGoTargets(pointer["targets"]) {
					return nil, nil, fmt.Errorf("evidence must name an existing Go test for %s", identity)
				}
				if err := requireTracked(root, file); err != nil {
					return nil, nil, fmt.Errorf("evidence file is not tracked for %s: %v", identity, err)
				}
				contents, err := readText(filepath.Join(root, file))
				if err != nil {
					return nil, nil, fmt.Errorf("evidence file is unavailable for %s", identity)
				}
				declaration := regexp.MustCompile(`(?m)^func ` + regexp.QuoteMeta(test) + `\(t \*testing\.T\) \{`)
				if !declaration.MatchString(contents) {
					return nil, nil, fmt.Errorf("evidence test is unavailable for %s", identity)
				}
				if !runsSubtest(contents, test, identity) {
					return nil, nil, fmt.Errorf("evidence test %s runs no subtest %q for %s", test, identity, identity)
				}
				named := evidenceTest{kind: goEvidence, pkg: packageOf(file), name: test}
				tests[named] = true
				claims[evidenceClaim{test: named, caseID: identity}] = true
				continue
			}
			if !strings.HasSuffix(file, ".ergo") || !testOK || !ergoEvidenceName.MatchString(test) || !isErgoTargets(pointer["targets"]) {
				return nil, nil, fmt.Errorf("evidence must name an existing Go test or Ergo test or law for %s", identity)
			}
			if err := requireTracked(root, file); err != nil {
				return nil, nil, fmt.Errorf("evidence file is not tracked for %s: %v", identity, err)
			}
			module, pattern, err := ergoModuleOf(root, file)
			if err != nil {
				return nil, nil, fmt.Errorf("evidence file is not in an Ergo module for %s: %v", identity, err)
			}
			declared, err := ergoDeclarations(filepath.Join(root, file))
			if err != nil {
				return nil, nil, fmt.Errorf("evidence file is unavailable for %s", identity)
			}
			name := test
			if dot := strings.LastIndex(name, "."); dot >= 0 {
				name = name[dot+1:]
			}
			if !declared[name] {
				return nil, nil, fmt.Errorf("evidence file %s declares no test or law %q for %s", file, name, identity)
			}
			named := evidenceTest{kind: ergoEvidence, pkg: pattern, name: test, module: module}
			tests[named] = true
			claims[evidenceClaim{test: named, caseID: identity}] = true
		}
	}
	selected := make([]evidenceTest, 0, len(tests))
	for test := range tests {
		selected = append(selected, test)
	}
	sort.Slice(selected, func(i, j int) bool { return evidenceTestLess(selected[i], selected[j]) })
	claimed := make([]evidenceClaim, 0, len(claims))
	for claim := range claims {
		claimed = append(claimed, claim)
	}
	sort.Slice(claimed, func(i, j int) bool {
		a, b := claimed[i], claimed[j]
		if a.test != b.test {
			return evidenceTestLess(a.test, b.test)
		}
		return a.caseID < b.caseID
	})
	return selected, claimed, nil
}

// evidenceTestLess orders evidence tests by their runner's package and name.
func evidenceTestLess(a, b evidenceTest) bool {
	if a.key() != b.key() {
		return a.key() < b.key()
	}
	return a.name < b.name
}

// isErgoTargets reports whether value is ["ergo"] or ["go", "ergo"].
func isErgoTargets(value any) bool {
	targets, ok := value.([]any)
	if !ok || len(targets) == 0 || len(targets) > 2 {
		return false
	}
	seen := map[string]bool{}
	for _, target := range targets {
		name, ok := target.(string)
		if !ok || (name != "go" && name != "ergo") || seen[name] {
			return false
		}
		seen[name] = true
	}
	return seen["ergo"]
}

// ergoModuleOf is the module root holding file, repository-relative, and the
// package pattern the Ergo runner names: the directory's path from the module
// root.
func ergoModuleOf(root, file string) (module, pattern string, err error) {
	dir := filepath.Dir(filepath.FromSlash(file))
	for candidate := dir; ; candidate = filepath.Dir(candidate) {
		if _, statErr := os.Stat(filepath.Join(root, candidate, "ergo.mod")); statErr == nil {
			relative, relErr := filepath.Rel(candidate, dir)
			if relErr != nil {
				return "", "", relErr
			}
			pattern = "./" + filepath.ToSlash(relative)
			if pattern == "./." {
				pattern = "."
			}
			return filepath.ToSlash(candidate), pattern, nil
		}
		if candidate == "." || candidate == ".." || strings.HasPrefix(candidate, ".."+string(filepath.Separator)) {
			break
		}
	}
	return "", "", fmt.Errorf("no ergo.mod above %s", file)
}

// ergoDeclarations is the tests and laws the file declares, by name. The
// declaration's own name is enough: a member law writes it unqualified, and
// an evidence name may qualify it with its type.
func ergoDeclarations(path string) (map[string]bool, error) {
	text, err := readText(path)
	if err != nil {
		return nil, err
	}
	declared := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		if match := ergoDeclaration.FindStringSubmatch(line); match != nil {
			declared[match[1]] = true
		}
	}
	return declared, nil
}

// requireTracked refuses a repository-relative file that Git does not track
// in root, so an untracked local test cannot stand as evidence.
func requireTracked(root, file string) error {
	command := exec.Command("git", "--no-optional-locks", "-C", root, "ls-files", "--error-unmatch", "--", file)
	if output, err := command.CombinedOutput(); err != nil {
		if message := strings.TrimSpace(string(output)); message != "" {
			return errors.New(message)
		}
		return err
	}
	return nil
}

// packageOf is the go test package pattern of a repository-relative file.
func packageOf(file string) string {
	directory := filepath.ToSlash(filepath.Dir(file))
	if directory == "." {
		return "."
	}
	return "./" + directory
}

// testEvent is the part of a go test -json event the run check reads.
type testEvent struct {
	Action, Test, Output string
}

// checkClaimsRan reads the go test -json events of one package's evidence
// run, writes their output text to out, and fails unless every claim of
// that package (pkg) ran its subtest and the subtest passed. A subtest that
// was skipped, failed or never started fails its claim.
func checkClaimsRan(events io.Reader, pkg string, claims []evidenceClaim, out io.Writer) error {
	passed := map[string]bool{}
	decoder := json.NewDecoder(events)
	for {
		var event testEvent
		if err := decoder.Decode(&event); err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("go test -json output of %s is not JSON: %v", pkg, err)
		}
		if event.Action == "output" {
			io.WriteString(out, event.Output)
		}
		if event.Test != "" && event.Action == "pass" {
			passed[event.Test] = true
		}
	}
	var missing []string
	for _, claim := range claims {
		if claim.test.kind == goEvidence && claim.test.pkg == pkg && !passed[claim.subtest()] {
			missing = append(missing, claim.subtest())
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("evidence subtests of %s did not run and pass: %s", pkg, strings.Join(missing, ", "))
	}
	return nil
}

// evidenceCommands is one go test -json command line per package of the Go
// evidence tests, in package order, each selecting only that package's
// tests.
func evidenceCommands(tests []evidenceTest) [][]string {
	var goTests []evidenceTest
	for _, test := range tests {
		if test.kind == goEvidence {
			goTests = append(goTests, test)
		}
	}
	var commands [][]string
	for start := 0; start < len(goTests); {
		end := start
		var names []string
		for end < len(goTests) && goTests[end].pkg == goTests[start].pkg {
			names = append(names, goTests[end].name)
			end++
		}
		commands = append(commands, []string{"go", "test", "-json", goTests[start].pkg, "-run", "^(" + strings.Join(names, "|") + ")$", "-count=1"})
		start = end
	}
	return commands
}

// ergoCommand is one Ergo evidence run: the module root to run it in, the
// package it names and its command line.
type ergoCommand struct {
	dir, pkg, name string
	argv           []string
}

// ergoCommands is one ergo test command per Ergo evidence test, in test
// order, run in the module root beside bin/ergo. The filter matches the
// test's own name or a law's name under its type (Timeline.AdvanceMovesRead
// under atEpoch); timeout's 124 is a hung run.
func ergoCommands(root string, tests []evidenceTest) []ergoCommand {
	bin := filepath.Join(root, "bin", "ergo")
	var commands []ergoCommand
	for _, test := range tests {
		if test.kind != ergoEvidence {
			continue
		}
		filter := `(^|[. ])` + regexp.QuoteMeta(test.name) + `( |$)`
		commands = append(commands, ergoCommand{
			dir:  filepath.Join(root, filepath.FromSlash(test.module)),
			pkg:  test.pkg,
			name: test.name,
			argv: []string{"timeout", ergoEvidenceTimeout, bin, "test", "--fresh", "-k", filter, test.pkg},
		})
	}
	return commands
}

// checkErgoClaimsRan writes one Ergo evidence run's output to out and fails
// unless every claim of its package (pkg) printed an ok line naming the test
// or law. A failed, skipped or absent line fails its claim.
func checkErgoClaimsRan(output io.Reader, out io.Writer, pkg, name string, claims []evidenceClaim) error {
	text, err := io.ReadAll(output)
	if err != nil {
		return err
	}
	if _, err := out.Write(text); err != nil {
		return err
	}
	seen := string(text)
	var missing []string
	for _, claim := range claims {
		if claim.test.kind != ergoEvidence || claim.test.pkg != pkg || claim.test.name != name {
			continue
		}
		if !ergoOkLine(claim.test.name).MatchString(seen) && !slices.Contains(missing, claim.test.name) {
			missing = append(missing, claim.test.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("evidence tests of %s did not print ok: %s", pkg, strings.Join(missing, ", "))
	}
	return nil
}

// ergoOkLine matches "ok NAME", "ok test NAME" or "ok law NAME" (the law may
// be qualified by its type) as ergo test prints it for a passing obligation.
func ergoOkLine(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^ok (law |test )?([A-Za-z0-9_]+\.)*` + regexp.QuoteMeta(name) + `([[:space:]]|$)`)
}

// isUpstreamTest reports whether an upstream path names a test file: a path
// with a test component below it.
func isUpstreamTest(path string) bool {
	parts := pathParts(path)
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts[:len(parts)-1] {
		if slices.Contains(upstreamTestComponents, part) {
			return true
		}
	}
	return false
}

// isGoTargets reports whether value is exactly ["go"].
func isGoTargets(value any) bool {
	targets, ok := value.([]any)
	return ok && len(targets) == 1 && targets[0] == "go"
}
