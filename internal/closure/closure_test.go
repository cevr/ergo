package closure

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cevr/ergo/internal/testinputs"
	"github.com/cevr/ergo/internal/testinputs/testenv"
)

// allowance is one declared input of a test package outside the directories
// of its dependencies and its own testdata, with the reason it is an input.
// The path is clean, relative to the module root, with forward slashes. The
// grant says which accesses at that path it covers; each grant is as narrow
// as the measured reads allow, so a listing never grants the files below
// it and a flat pattern never grants a subdirectory.
type allowance struct {
	path   string
	grant  grant
	reason string
}

// grant is the kind of access an allowance covers.
type grant int

const (
	// file covers any access to exactly this path.
	file grant = iota + 1
	// listing covers a lookup (stat) or a listing (open) of this
	// directory, and nothing in it.
	listing
	// files covers any access to a path the pattern matches (path.Match:
	// "*" and "?" never match "/"), so docs/x/*.ergo covers docs/x/a.ergo
	// and neither docs/x/a.txt, docs/x/sub/a.ergo nor the directory docs/x.
	files
	// subtree covers this directory and every path below it, at any depth,
	// with any access; "." is the whole tree. Only a measured recursive
	// walk earns it.
	subtree
	// members covers this path and each path directly in it, with any
	// access, and nothing deeper. It is one entry, so it is used when any
	// of them is read, and no member must be: a path that is a file in one
	// working-tree layout and a directory read one level deep in another (.git
	// in a worktree and in a clone) gets one verdict in both.
	members
	// program names the directory of a package of the module whose
	// executable the tests build: it covers what the go command reads to
	// build it, the directories of `go list -deps` for it.
	program
)

func (g grant) String() string {
	switch g {
	case file:
		return "file"
	case listing:
		return "listing"
	case files:
		return "files"
	case subtree:
		return "subtree"
	case members:
		return "members"
	case program:
		return "program"
	}
	return fmt.Sprintf("grant(%d)", int(g))
}

// declared are the inputs each test package may record outside its own
// closure, by package directory. Keep it short: an entry is a package that
// reruns when its path changes, so each one needs a reason the test cannot
// avoid. The sweep fails on an entry no recorded input uses.
//
// Each entry has the narrowest grant the measured reads allow (sweep logs):
// a glob is declared as glob declares it, a read by name as a file, and a
// subtree only where the test walks the tree and the reads go deeper than
// one level.
var declared = map[string][]allowance{
	"scripts/bootstrap": {
		{"toolchain/seed.lock", file, "TestCapstoneRowsOfLandedStages: S0's row is that the seed lock parses"},
		{"compiler/ergo.mod", file, "TestCapstoneRowsOfLandedStages: S1's row looks the compiler module up"},
		{"compiler/cmd/ergo/main.ergo", file, "TestCapstoneRowsOfLandedStages: S5's row looks the Ergo main package up"},
		{"cmd/ergo", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package (filepath.WalkDir) to count its Go product files"},
		{"internal/bindc", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package to count its Go product files"},
		{"internal/gobind", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package to count its Go product files"},
		{"internal/report", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package to count its Go product files"},
		{"internal/stage0front", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package to count its Go product files"},
		{"internal/stage0/syntax", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package to count its Go product files"},
		{"internal/stage0/check", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package to count its Go product files"},
		{"internal/stage0/lower", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package to count its Go product files"},
		{"internal/stage0/machinegraph", subtree, "TestCapstoneRowsOfLandedStages walks each Go compiler package to count its Go product files"},
	},
	"internal/residue": {
		{".", subtree, "the law of the residue rules (TestMemoKeepsWhatARuleReads) runs them over every tracked file by design: git ls-files and Go's reads of each file"},
	},
	"internal/closure": {
		{".", subtree, "TestDeclaredAllowancesExistOnDisk looks up every declared path of every package and globs every declared pattern"},
	},
	"scripts/gs25-move-std-api": {
		{".", subtree, "TestCheckoutKeepsStdALeaf walks every Go file of the checkout for importers of std (GS25)"},
	},
	"internal/testinputs/guard": {
		{".", subtree, "the guard lists every directory and reads every test file, so a test package added anywhere reruns it"},
	},
	"internal/stage0/check": declare(
		glob("conformance/check/accept/check/fixtures/*/*.ergo", "the corpus globs (check_test.go corpus, info_test.go, round19_test.go) check every checker fixture family"),
		glob("conformance/check/accept/check/classf/*.ergo", "the corpus globs check every classf witness"),
		glob("conformance/check/accept/check/contextorder/*.ergo", "TestContextBudgetOrder reads the saved context-order pair by name"),
		glob("conformance/check/accept/check/v1/*.ergo", "the corpus globs check every v1 acceptance fixture"),
		glob("conformance/check/accept/check/totality/*.ergo", "the corpus globs check every totality fixture"),
		glob("conformance/check/accept/stage0/*.ergo", "the corpus globs check every source of the shared corpus"),
		glob("conformance/check/probes/*.ergo", "the corpus globs check every probe source"),
		glob("conformance/check/reject/*.ergo", "the corpus globs check every reject fixture"),
		glob("conformance/check/reject/negative/*.ergo", "the corpus globs check every negative fixture"),
		glob("conformance/check/syntax/corpus/*/*.ergo", "the corpus globs check every sketch-eval source"),
		glob("conformance/check/syntax/corpus/*/*/*.ergo", "the corpus globs check every sketch-eval source one directory down"),
		glob("examples/*/*/*.ergo", "round19 checks every example program"),
		glob("examples/*/*/*/*.ergo", "TestCheckOnePass checks every example source of a package folder one directory further down"),
		glob("conformance/check/accept/fixtures/migrated/*.ergo", "round19 checks the migrated examples"),
		[]allowance{{"docs/spec/diagnostics.md", file, "TestRegistry: the spec's code rows and the code table agree"}},
	),
	"examples/lintpack/policy": exactly("the in-process fixture tests run the example pack over its fixtures under its configurations, as `ergo lint test` does; loading the manifest admits (stats) the program it names",
		"examples/lintpack/policy.json", "examples/lintpack/provider.lint.json", "examples/lintpack/failure.lint.json", "examples/lintpack/bin/policy-lint",
		"examples/lintpack/testdata/provider_boundary.ergo", "examples/lintpack/testdata/provider_boundary.lint.json",
		"examples/lintpack/testdata/forbidden_failure.ergo", "examples/lintpack/testdata/forbidden_failure.lint.json"),
	"internal/stage0/lint/features": {
		{"examples", subtree, "TestRecordSurvivesWhitespace draws corpus files by seed from every example (filepath.WalkDir)"},
		{"modules/tn1/testdata/vectors", subtree, "TestVectorRecordsRegenerate reads the conformance vectors' sources and records, which the Ergo module tn1 checks its engine against"},
	},
	"internal/stage0/lint": {
		{"examples", subtree, "TestLayoutPresetOnExamples lints every example module under the layout preset (DiscoverPackages walks each, the loader reads its sources)"},
		{"modules", subtree, "TestLayoutPresetOnExamples: examples import the bundled modules (ergo.dev/domain, xml), which their ergo.mod replaces with modules/, and the loader reads each module's sources"},
		{"conformance/check/accept/lint/narration", subtree, "TestNarrationCommentOnReadCorpora walks the narration suites and holdout fixtures"},
	},
	"internal/stage0/lower": declare(
		[]allowance{
			{"cmd/ergo", program, "the tests drive the public CLI, built once per process"},
			{"conformance/check/accept/check", subtree, "the accepted and refusal inventories walk the checker's fixtures (filepath.WalkDir), lowering each"},
			{"conformance/check/accept/stage0", subtree, "the accepted and refusal inventories walk the shared corpus root (filepath.WalkDir), lowering each"},
			{"conformance/check/probes", subtree, "the accepted and refusal inventories and TestCorpusProbesRun walk the probes (filepath.WalkDir), lowering each"},
			{"conformance/check/reject", subtree, "the accepted and refusal inventories walk the reject fixtures (filepath.WalkDir), lowering each"},
			{"conformance/check/accept/lower", subtree, "the accepted and refusal inventories walk the lowering fixtures (filepath.WalkDir), lowering each"},
			{"examples", subtree, "the accepted and refusal inventories walk the example programs (filepath.WalkDir), lowering each"},
			{"docs/spec/support.md", file, "TestSupportTableIsCurrent compares the support table with the one the family inventory generates"},
			{"internal/lawledger/testdata/runners.txt", file, "the std law runners pass their laws to lawledger.Run, which reads the runner file to hold each runner to its lines"},
		},
	),
	// The std tests import internal/stage0/lower (TestStdCopyAgrees lowers
	// each std package and its copy), so lower's files, its test files
	// among them, are in the package's closure: TestStdLawLedger's read of
	// them (runnerPackages) needs no grant.
	"internal/stage0/stdlib": declare(
		[]allowance{
			{"internal/lawledger/testdata/runners.txt", file, "TestStdLawLedger reads the runner file of the std laws"},
		},
		[]allowance{{"internal/stage0/stdlib/pkgs/*_test.go", files, "TestStdLawLedger reads the test files of the runner packages (runnerPackages): pkgs runs the laws of single std packages"}},
		[]allowance{{"runtime/v1/digest/*_test.go", files, "TestStdLawLedger reads the test files of the runner packages (runnerPackages): the leaf digest runs the SHA-256 streaming laws"}},
		[]allowance{{"runtime/v1/exec/*_test.go", files, "TestStdLawLedger reads the test files of the runner packages (runnerPackages): the leaf exec runs the exec laws"}},
		[]allowance{{"runtime/v1/rand/*_test.go", files, "TestStdLawLedger reads the test files of the runner packages (runnerPackages): the leaf rand runs the rand laws"}},
	),
	// The tests of single std packages, apart from the whole guard above
	// (gate wholeTestLimit).
	"internal/stage0/stdlib/pkgs": declare(
		[]allowance{
			{"internal/lawledger/testdata/runners.txt", file, "the host law runner reads the runner file of the std laws"},
			{"docs/spec/stdlib.md", file, "TestStdStrengthsTable reads the strengths table (std-better SB0)"},
			// The CLI's compiled closure holds the directories of
			// internal/stage0/lower and internal/rpcgen, so it covers
			// TestStdStrengthsTable's read of internal/rpcgen's test files
			// for the rpc row's benchmark (benchmarkIndex).
			{"cmd/ergo", program, "TestDenseAgreesWithModel builds the ergo CLI once per process and builds its model program with it (DN1)"},
			{"std/markdown/testdata/spec.json", file, "the CommonMark 0.31.2 spec corpus fixture of std markdown, whose laws NulIsReplaced and TagFilterEscapesDisallowed sit beside their declarations"},
			{"std/markdown/testdata/gfm.json", file, "the GFM extensions fixture of std markdown, whose laws NulIsReplaced and TagFilterEscapesDisallowed sit beside their declarations"},
		},
		[]allowance{{"docs/receipts/std-count.md", file, "TestStdStrengthsTable holds the counted: cells of the strengths table to the std count receipt's packages (std-better SB0)"}},
		[]allowance{{"runtime/v1/csv/*_test.go", files, "TestStdStrengthsTable reads the test files of the leaf csv for the benchmark its table names"}},
		[]allowance{{"runtime/v1/http/*_test.go", files, "TestStdStrengthsTable reads the test files of the leaf http for the benchmark its table names"}},
		[]allowance{{"runtime/v1/net/*_test.go", files, "TestStdStrengthsTable reads the test files of the leaf net for the benchmark its table names"}},
	),
	"internal/stage0/eval": {
		{"conformance/check/accept/eval/methodvalue.ergo", file, "TestMethodValueEvaluates reads the method-value fixture by name"},
		{"cmd/ergo", program, "TestEvalAgreesWithLowering builds the ergo CLI and builds each generated program with it"},
		{"runtime/v1/testdata/toml-test/corpus.json", file, "the toml native's tests hold the evaluator to the public toml-test corpus that runtime/v1's tests use (nativestoml_test.go)"},
		{"examples", subtree, "TestEvalAgreesOnExamples walks every example program and its cases (filepath.WalkDir) and runs each case in the evaluator"},
		{"modules", subtree, "TestEvalAgreesOnExamples: examples import the bundled modules (ergo.dev/domain, xml), which their ergo.mod replaces with modules/, and the loader reads each module's sources"},
	},
	"runtime/v1": {
		{"internal/lawledger/testdata/runners.txt", file, "the std law runners of the Go bodies pass their laws to lawledger.Run, which reads the runner file"},
	},
	"runtime/v1/digest": {
		{"internal/lawledger/testdata/runners.txt", file, "TestStdDigestLaws passes its laws to lawledger.Run, which reads the runner file"},
	},
	"runtime/v1/exec": {
		{"internal/lawledger/testdata/runners.txt", file, "the exec law runners pass their laws to lawledger.Run, which reads the runner file"},
	},
	"runtime/v1/rand": {
		{"internal/lawledger/testdata/runners.txt", file, "TestRandLaws passes its laws to lawledger.Run, which reads the runner file"},
	},
	"internal/stage0/syntax": declare(
		glob("conformance/check/accept/stage0/*.ergo", "decidedInputs parses every source of the shared corpus root"),
		glob("conformance/check/probes/*.ergo", "decidedInputs parses every source of the shared corpus probes"),
		glob("conformance/check/reject/*.ergo", "decidedInputs parses every source of the shared corpus reject fixtures"),
		glob("conformance/check/syntax/decided/*.ergo", "TestDecidedFixtures parses every decided-syntax fixture"),
		glob("conformance/check/syntax/edge/*.ergo", "TestDecidedFixtures parses every edge fixture"),
		glob("conformance/check/syntax/refuse/*.ergo", "TestRefusedFixtures parses every refused-syntax fixture"),
		[]allowance{{"conformance/check/syntax/corpus", subtree, "fixtures.Corpus walks every sketch-eval source (filepath.WalkDir)"}},
		glob("docs/spec/*.md", "every go fence of the language spec parses (sketchtest.SpecFences); grammar.md is read by name too"),
		glob("conformance/check/accept/fixtures/migrated/*.ergo", "the migrated examples parse (sketchtest.Repository)"),
		[]allowance{
			{"examples/editions/sketch/main.ergo", file, "the 2026 example program parses (sketchtest.Repository)"},
		},
	),
	"internal/hostsyntax": declare(
		[]allowance{{"conformance/check/syntax/corpus", subtree, "the formatter round-trips the parser's corpus: sketchtest.Corpus walks it (filepath.WalkDir)"}},
		glob("conformance/check/syntax/decided/*.ergo", "the formatter round-trips the decided-syntax fixtures"),
		glob("conformance/check/syntax/edge/*.ergo", "the formatter round-trips the edge fixtures"),
		glob("docs/spec/*.md", "the formatter round-trips every go fence of the language spec (sketchtest.SpecFences)"),
		glob("conformance/check/accept/fixtures/migrated/*.ergo", "the formatter round-trips the migrated examples (sketchtest.Repository)"),
		[]allowance{{"examples/editions/sketch/main.ergo", file, "the formatter round-trips the 2026 example program (sketchtest.Repository)"}},
	),
	"internal/selfhostcheck": declare(
		[]allowance{
			{"examples", subtree, "TestSelfhostFormatLaws formats every examples/**/*.ergo on both sides (sourceInputs walks it with filepath.WalkDir)"},
			{"conformance/check/agree", subtree, "the agreement corpus WalkDir and CheckDir load the agree fixtures"},
			{"conformance/check/accept/selfhostcheck", subtree, "the bind, flow, mapped-asset, own and rows agreement tests walk their fixtures"},
			{"conformance/check/accept/check", subtree, "stage0_neg_harvest_test walks the checker fixtures"},
			{"conformance/check/reject", subtree, "stage0_neg_harvest_test walks the reject fixtures"},
			{"conformance/check/syntax/corpus", subtree, "the format property's inputs include sketchtest.Positive, whose Corpus walks the parser's corpus (filepath.WalkDir)"},
			{"internal/hostsyntax/testdata/fuzz/FuzzFormat", subtree, "TestSelfhostFormatLaws's inputs include the formatter's checked-in fuzz seeds (fuzzSeeds reads the folder)"},
		},
		glob("docs/spec/*.md", "the format property's inputs include every go fence of the language spec (sketchtest.SpecFences)"),
		glob("conformance/check/accept/fixtures/migrated/*.ergo", "the format property's inputs include the migrated examples (sketchtest.Repository)"),
		[]allowance{{"compiler", subtree, "the format property's inputs include every compiler/**/*.ergo (sourceInputs walks it)"}},
	),
	"cmd/ergo": {
		{"README.md", file, "the README smoke test runs the README's go blocks and commands"},
		{"examples/lookup", subtree, "the README smoke test compares the README's first two go blocks with the lookup example's files and copies the program, a module of packages, into a workspace (smokeWorkspace walks it)"},
		{"examples/editions/sketch", listing, "the process and README smoke tests copy the 2026 example into a workspace (smokeWorkspace)"},
		{"examples/editions/sketch/*", files, "smokeWorkspace copies each file of the 2026 example; it has no subdirectory, so the copy reads one level"},
		{"scripts/examples", program, "the package-folder test runs `go run ./scripts/examples` with the CLI under test (packages_test.go, tidewalk-replay)"},
		{"examples", subtree, "the package-folder test runs scripts/examples, which loads every program folder of examples/ whatever the selection (loadExamples) and walks the selected one, so a changed example reruns it"},
		{"compiler", subtree, "TestLinkedGoIsFresh regenerates the linked package compiler from the module compiler/ (linked.Generate reads the module's folders) and compares the checked-in files, so an edit of the module reruns it"},
		{"internal/linked/compiler", listing, "TestLinkedGoIsFresh lists the generated folder to find a file the generator does not write"},
		{"internal/linked/code/ergo", subtree, "TestLinkedGoIsFresh regenerates the linked package code from its Ergo module (linked.Generate reads the module's folders) and compares the checked-in files, so an edit of the module reruns it"},
		{"modules", subtree, "the package-folder test's scripts/examples run loads examples that import the bundled modules (ergo.dev/domain, infra, xml), which their ergo.mod replaces with modules/, and the loader reads each module's sources"},
		{"conformance/upstream", subtree, "the package-folder test's scripts/examples run walks each vendored upstream folder that an example's origin/source names (checkOrigin, FKsrc)"},
		{"conformance/check/accept/check/fixtures", subtree, "TestCheckerFixtures runs ergo check --want over every family folder and enumerates its rows"},
		{"conformance/check/reject", subtree, "TestCheckerFixtures runs check --want over reject/negative and TestCheckWantReadsTheMarkers reads one negative"},
		{"conformance/check/accept/lower/work/listen.ergo", file, "TestInspectMachineJSON reads the listen fixture by name"},
	},
	"internal/experimental/irspike": {
		{"examples", subtree, "TestIRCoverage and TestIRAgreesOnExamples walk every example program (ExampleTargets, filepath.WalkDir) and lower, build and run each, with its cases"},
		{"conformance/check/accept/lower", subtree, "TestIRCoverage walks the lowering corpus (CorpusDirs)"},
		{"conformance/check/accept/check/v1", subtree, "TestIRCoverage walks the lowering corpus (CorpusDirs)"},
		{"conformance/check/accept/check/fixtures/positive", subtree, "TestIRCoverage walks the lowering corpus (CorpusDirs)"},
		{"conformance/check/accept/check/fixtures/spec", subtree, "TestIRCoverage walks the lowering corpus (CorpusDirs)"},
		{"conformance/check/probes", subtree, "TestIRCoverage walks the lowering corpus (CorpusDirs)"},
		{"benchmarks", subtree, "TestIRCoverage walks the lowering corpus (CorpusDirs)"},
		{"ergo.mod", file, "loading a program folder looks up the module file in each folder above it, up to the repository root"},
		{"modules", subtree, "TestIRCoverage and TestIRAgreesOnExamples: examples import the bundled modules (ergo.dev/domain, xml), which their ergo.mod replaces with modules/, and the loader reads each module's sources"},
	},
	"internal/stage0front": {
		{"conformance/check/accept/stage0front", subtree, "TestClaimLaws, TestClaimFeed and TestUnfedModule load the front-end fixture modules (CheckDir)"},
		{"examples/editions/sketch/main.ergo", file, "TestSketchBuildRunsProgram and the lease test build the 2026 example program"},
		{"examples/editions/sketch/expected.out", file, "TestSketchBuildRunsProgram compares the run with the expected output"},
		{"examples", subtree, "TestExamplesOutputIsAFunctionOfInput walks every example package folder (filepath.WalkDir) and checks and lowers each, in this process and in two children; TestDirectMatchesGoBuild walks the example programs and builds each by the direct path and by go build"},
		{"ergo.mod", file, "CheckDir of a one-folder example looks for its module upward and stats the checkout root's ergo.mod (absent); adding one makes the example a package of it"},
		{"modules", subtree, "TestPathsRoundTrip checks every example program, and since B7e every one exports, so the examples that import the bundled modules (ergo.dev/domain, xml; their ergo.mod replaces them with modules/) are checked through, and the loader reads each module's sources"},
		{"internal/stage0/check/testdata/corpus", subtree, "TestStdSnapshotAgrees checks the checker's corpus with std from source and from each snapshot (stdCorpus globs its archives)"},
	},
	"internal/testinputs": declare(
		[]allowance{
			{"internal/testinputs/guard/guard.go", file, "the end-to-end test copies the guard into a scratch module"},
			{"internal/testinputs/guard/guard_test.go", file, "the end-to-end test copies the guard into a scratch module"},
		},
		exactly("the observer's own tests run unobserved (unobservable), so what the end-to-end test's scratch modules read through their link to the package has no identity",
			"internal/testinputs", "internal/testinputs/guard", "internal/testinputs/testenv",
			"internal/testinputs/identity.go", "internal/testinputs/identity_linux.go",
			"internal/testinputs/observe_linux.go", "internal/testinputs/observe_other.go", "internal/testinputs/oom.go",
			"internal/testinputs/recorder.go", "internal/testinputs/sys_linux_amd64.go",
			"internal/testinputs/sys_linux_arm64.go", "internal/testinputs/testinputs.go",
			"internal/testinputs/testenv/testenv.go"),
	),
	"scripts/conformance": {
		{"conformance/effect-cases.json", file, "the mapping reads the Effect case list"},
		{"conformance/upstream/foldkit-d21db423", subtree, "the mapping walks the pinned foldkit evidence at every depth (follow-up: outside this unit's Owns)"},
		// git reads the repository's metadata. In a worktree .git is a file
		// that names a git directory outside the working tree; in a clone (the
		// merge tier's export, scripts/gate exportCommit) .git is that
		// directory, and git reads HEAD, config, commondir and the index in
		// it and stats objects and refs: one level below .git, measured in
		// the merge tier's detached export and in a clone on a branch (no
		// deeper read was measured in any layout; b9-fix-gate round-3
		// findings). So .git is declared with its members: one entry that
		// the worktree's read of the file uses as the clone's reads do
		// (TestGitMetadataVerdictIsTheLayoutsOwn).
		{".git", members, "the mapping asks git whether evidence is tracked (git ls-files reads .git, a file in a worktree and the repository's metadata directory in a clone, one level deep)"},
		{"internal/stage0/lower/*_test.go", files, "the mapping parses each evidence test file to find the subtest of its case (fu-conf-pending); every evidence file is a test of the lowering today"},
	},
	"internal/stage0/facts": {
		{"examples", subtree, "TestTablesAgreeWithScanOnExamples checks every example program (examples/*/cmd/*), and the loader reads each package it imports, so a changed example reruns it"},
		{"modules", subtree, "TestTablesAgreeWithScanOnExamples: examples import the bundled modules (ergo.dev/domain, xml), which their ergo.mod replaces with modules/, and the loader reads each module's sources"},
	},
	"scripts/examples": declare(
		[]allowance{
			{"conformance/upstream", subtree, "checkOrigin walks each vendored upstream folder that an example's origin/source names, for its test titles (FKsrc)"},
			{"examples", subtree, "TestRepoLayoutIsClean loads every program folder of the repository's examples/ and every module of modules/ (loadLayout lists them and walks each program, packages and cmd/ included), so an added or changed example reruns it"},
			{"docs/domain.md", file, "TestDomainDocQuotesResolve holds each code block of the domain modeling page to the examples/ declarations it quotes (DK1)"},
			{"modules", subtree, "TestRepoLayoutIsClean: examples import the bundled modules (ergo.dev/domain, xml), which their ergo.mod replaces with modules/, and the loader reads each module's sources"},
		},
		exactly("an example's workload names its input generator and its hand-Go control by path, and reading the workload (internal/opcount) looks each up",
			"cmd/ergo/testdata/station-stats/control", "cmd/ergo/testdata/station-stats/gen", "cmd/ergo/testdata/vt/control"),
	),
	"scripts/gate": {
		{".", subtree, "gate-speed2 owns scripts/gate (do not touch); its tests build in the module with VCS stamping and walk the tree (follow-up)"},
	},
}

// glob declares what filepath.Glob(pattern) reads, as Go's Glob reads it:
// a lookup and a listing of the directory above the first element with a
// pattern; a lookup of each match of that element and of each further one
// but the last, and a listing of each that is a directory; and the files
// the whole pattern matches, which the test then reads. Each pattern
// matches at one depth, so nothing below the last element is granted.
func glob(pattern, reason string) []allowance {
	elems := strings.Split(pattern, "/")
	first := slices.IndexFunc(elems, func(e string) bool { return strings.ContainsAny(e, `*?[\`) })
	if first < 1 {
		panic("glob " + pattern + ": want a pattern below a directory")
	}
	out := []allowance{{strings.Join(elems[:first], "/"), listing, reason}}
	for j := first; j < len(elems)-1; j++ {
		out = append(out, allowance{strings.Join(elems[:j+1], "/"), listing, reason})
	}
	return append(out, allowance{pattern, files, reason})
}

// declare joins entries and drops a repeat of an entry (the same grant and
// path), keeping the first reason.
// exactly declares one file grant per path, with one reason: the exact
// entries that cover an input with no identity.
func exactly(reason string, paths ...string) []allowance {
	out := make([]allowance, len(paths))
	for i, p := range paths {
		out[i] = allowance{p, file, reason}
	}
	return out
}

// unobservable are the test packages the observer cannot observe, with the
// reason: the sweep gives them no identity file, so each recorded input of
// theirs in the working tree fails closed (unidentified) unless an exact
// declared entry covers it.
var unobservable = map[string]string{
	// Measured: under testinputs.Main, its tests' own observers fail with
	// "seccomp(SECCOMP_SET_MODE_FILTER): device or resource busy" (Linux
	// allows one user-notification listener in a filter chain).
	"internal/testinputs": "the observer's own tests install seccomp listeners, and a second listener in one filter chain is refused (EBUSY)",
}

func declare(parts ...[]allowance) []allowance {
	var out []allowance
	seen := map[string]bool{}
	for _, part := range parts {
		for _, a := range part {
			if !seen[a.key()] {
				seen[a.key()] = true
				out = append(out, a)
			}
		}
	}
	return out
}

// everyPackage are the inputs any test package may record: the go command
// reads them for every build in the module, and a test binary depends on
// them already.
var everyPackage = []allowance{
	{"go.mod", file, "the go command reads the module file for every build in the module"},
	{"go.sum", file, "the go command checks module sums for every build in the module"},
	// GNU ld resolves command-line inputs against its working directory
	// while Go builds cgo dependencies (net's resolver and runtime/cgo).
	// These are real inputs, even when absent: a local link or library can
	// change the link. Admit only these measured names, with ordinary
	// observation, hashing and identity checks still in force. Do not drop
	// linker accesses or disable cgo just to make a sweep pass.
	{"-lc", file, "GNU ld's cwd lookup while the Go toolchain links a cgo dependency"},
	{"-lgcc", file, "GNU ld's cwd lookup while the Go toolchain links a cgo dependency"},
	{"-lgcc_s", file, "GNU ld's cwd lookup while the Go toolchain links a cgo dependency"},
	{"-lpthread", file, "GNU ld's cwd lookup while the Go toolchain links a cgo dependency"},
	{"-lresolv", file, "GNU ld's cwd lookup while the Go toolchain links a cgo dependency"},
	{"libgcc_s.so.1", file, "GNU ld's cwd library lookup while the Go toolchain links a cgo dependency"},
}

// moduleLookups are the names the go command (and a test that finds the
// module root) looks up in a directory to find a module's root and layout.
// A lookup of one, anywhere, records only whether it exists.
var moduleLookups = map[string]bool{"go.mod": true, "go.work": true, "go.work.sum": true, "vendor": true}

// closure is what one test package may record.
type closure struct {
	dir       string          // the package directory, relative to the module root
	deps      map[string]bool // the directories of its dependencies, its own included
	ancestors map[string]bool // every directory above a dependency, "." included
	embeds    map[string]bool // embedded files of its dependencies and their directories
	declared  []allowance
	programs  map[string]closure // the closure of each declared program, by its path
}

// entry is one recorded input: an operation and a path relative to the
// module root.
type entry struct{ op, path string }

// newClosure builds the closure of the package in dir from the directories
// of its dependencies and the files they embed, all relative to the root.
func newClosure(dir string, deps []string, embeds []string) closure {
	c := closure{dir: dir, deps: map[string]bool{dir: true}, ancestors: map[string]bool{}, embeds: map[string]bool{}, declared: declared[dir]}
	for _, d := range deps {
		c.deps[d] = true
	}
	for d := range c.deps {
		for a := path.Dir(d); ; a = path.Dir(a) {
			c.ancestors[a] = true
			if a == "." {
				break
			}
		}
	}
	for _, e := range embeds {
		c.embeds[e] = true
		for a := path.Dir(e); !c.deps[a] && a != "."; a = path.Dir(a) {
			c.embeds[a] = true
		}
	}
	return c
}

// check returns the recorded inputs outside the closure, and marks in used
// the declared entries an input falls under.
func (c closure) check(entries []entry, used map[string]bool) []entry {
	var outside []entry
	for _, e := range entries {
		if e.op == "getenv" || e.op == "chdir" {
			continue
		}
		if c.inside(e, used) {
			continue
		}
		outside = append(outside, e)
	}
	return outside
}

func (c closure) inside(e entry, used map[string]bool) bool {
	if strings.HasPrefix(e.op, opRaced) {
		return false // the access may have reached another object than the one named
	}
	if failsClosed(e.op) {
		// The walk could not tell what the path reached, or what it
		// reached changed: only a declared file entry that names it
		// exactly covers it.
		for _, a := range c.declared {
			if a.grant == file && a.path == e.path {
				used[a.key()] = true
				return true
			}
		}
		return false
	}
	p := e.path
	switch {
	case c.compiled(e):
		return true
	case p == c.dir+"/testdata" || strings.HasPrefix(p, c.dir+"/testdata/"):
		return true
	case e.op == opStat && moduleLookups[path.Base(p)]:
		// The go command looks for these where it finds a module's root
		// and layout; each is absent, and adding one changes the layout.
		return true
	}
	for _, a := range everyPackage {
		if covers(a, e) {
			return true
		}
	}
	for _, a := range c.declared {
		if prog, ok := c.programs[a.path]; a.grant == program && ok && prog.compiled(e) || covers(a, e) {
			used[a.key()] = true
			return true
		}
	}
	return false
}

// compiled reports whether the input is a file the go command reads to
// build the package's test binary: a file of a dependency's directory, the
// directory itself, a file a dependency embeds, or a lookup of a directory
// on the way to a dependency. Listing such a directory would be an input
// of every entry in it, so only a lookup passes.
func (c closure) compiled(e entry) bool {
	p := e.path
	return c.deps[p] || c.deps[path.Dir(p)] && p != "." || c.embeds[p] || c.ancestors[p] && e.op == opStat
}

// covers reports whether the declared entry a covers the resolved input e.
// A program entry covers nothing here: closure.inside asks its closure.
func covers(a allowance, e entry) bool {
	p := e.path
	match := func() bool {
		ok, err := path.Match(a.path, p)
		return ok && err == nil
	}
	switch a.grant {
	case file:
		return p == a.path
	case listing:
		return (e.op == opList || e.op == opStat) && match()
	case files:
		return (e.op == opOpen || e.op == opStat || e.op == opLink) && match()
	case subtree:
		return a.path == "." || p == a.path || strings.HasPrefix(p, a.path+"/")
	case members:
		return p == a.path || path.Dir(p) == a.path
	}
	return false
}

// key names the entry in the set of entries a sweep used.
func (a allowance) key() string { return a.grant.String() + " " + a.path }

// TestClosureClassifiesInputs pins the closure rule on a fixed package.
func TestClosureClassifiesInputs(t *testing.T) {
	c := newClosure("internal/a", []string{"internal/b", "cmd/c"}, []string{"internal/b/files/x.txt"})
	c.declared = []allowance{{"examples", subtree, "walks the examples"}, {"docs/one.md", file, "reads one page"}}
	in := []entry{
		{"open", "internal/a/a_test.go"},
		{"list", "internal/a"},
		{"open", "internal/b/b.go"},
		{"stat", "cmd/c"},
		{"open", "internal/b/files/x.txt"},
		{"list", "internal/b/files"},
		{"open", "internal/a/testdata/v1/x.txt"},
		{"stat", "internal/a/testdata"},
		{"stat", "internal"},
		{"stat", "."},
		{"stat", "cmd"},
		{"open", "go.mod"},
		{"open", "examples/game/main.ergo"},
		{"stat", "examples"},
		{"open", "docs/one.md"},
		{"unresolved open", "docs/one.md"},
		{"link", "internal/a/testdata/link"},
		{"stat", "internal/go.work"},
		{"stat", "runtime/rt/x.go/go.mod"},
		{"stat", "vendor"},
		{"getenv", "HOME"},
		// GNU ld's cwd lookup while the go command links a cgo
		// dependency: the cmd/ergo sweep failed on it (c7486603b).
		{"open", "-lc"},
	}
	out := []entry{
		{"list", "."},                       // listing the root
		{"list", "internal"},                // listing an ancestor
		{"open", "internal/b/testdata/y"},   // another package's testdata
		{"open", "internal/b/files/z.txt"},  // not embedded
		{"open", "internal/ab/x.go"},        // a sibling whose name shares a prefix
		{"stat", "internal/a/testdatax/y"},  // not the testdata directory
		{"open", "internal/a/sub/y"},        // a subdirectory that is no dependency
		{"open", "docs/one.md.bak"},         // not the declared file
		{"open", "examplesx/a"},             // not the declared subtree
		{"stat", ".git"},                    // version-control state
		{"open", "conformance/upstream/x"},  // a tree walk
		{"stat", "scripts/gate/budget.go"},  // a git grep
		{"open", "internal/stage0/check/x"}, // an unrelated package
		{"open", "internal/go.work"},        // a module file read, not looked up
		{"list", "vendor"},                  // a vendor directory listed
		{"link", "internal/link"},           // a link in an ancestor
		// A lost walk, even where the package may read: only an exact
		// declared file covers it.
		{"unresolved open", "internal/a/testdata/x"},
		{"unresolved stat", "internal/a/testdata/gone/../x"},
		{"unresolved stat", "examples/game/main.ergo"},
	}
	used := map[string]bool{}
	if got := c.check(in, used); len(got) != 0 {
		t.Errorf("inputs inside the closure reported outside: %v", got)
	}
	if !used["subtree examples"] || !used["file docs/one.md"] {
		t.Errorf("declared entries not marked used: %v", used)
	}
	for _, e := range out {
		if got := c.check([]entry{e}, map[string]bool{}); len(got) != 1 {
			t.Errorf("%v: reported inside the closure", e)
		}
	}

	// A declared program covers what building it reads, and nothing else.
	c.declared = []allowance{{"cmd/p", program, "the tests build it"}}
	c.programs = map[string]closure{"cmd/p": newClosure("cmd/p", []string{"internal/q"}, nil)}
	used = map[string]bool{}
	if got := c.check([]entry{{"open", "cmd/p/main.go"}, {"open", "internal/q/q.go"}, {"stat", "cmd"}}, used); len(got) != 0 || !used["program cmd/p"] {
		t.Errorf("a program's sources reported outside the closure: %v (used %v)", got, used)
	}
	for _, e := range []entry{{"open", "cmd/p/testdata/x"}, {"open", "cmd/p/sub/x.go"}, {"list", "cmd"}, {"open", "internal/r/r.go"}} {
		if got := c.check([]entry{e}, map[string]bool{}); len(got) != 1 {
			t.Errorf("%v: a declared program covers it", e)
		}
	}
	c.programs = nil
	if got := c.check([]entry{{"open", "cmd/p/main.go"}}, map[string]bool{}); len(got) != 1 {
		t.Error("a program entry with no computed closure covers its path")
	}
}

// TestParseLogResolvesAndRefuses pins the log reading: relative paths
// resolve against the start directory and each chdir, paths outside the
// root drop, and a log testinputs left uncacheable is refused. The symbolic
// link cases are properties (resolve_property_test.go).
func TestParseLogResolvesAndRefuses(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "r")
	for _, f := range []string{"a/x.go", "b/b.go", "c/y", "x.go", "outside/f"} {
		name := filepath.Join(root, filepath.FromSlash(f))
		if f == "outside/f" {
			name = filepath.Join(base, "outside", "f")
		}
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	log := "# test log\ngetenv HOME\nopen x.go\nstat ../b\nchdir " + filepath.Join(root, "c") + "\nopen y\nopen " + filepath.Join(base, "outside", "f") + "\nopen " + filepath.Join(root, "x.go") + "\nstat absent\n"
	got, err := parseLog([]byte(log), filepath.Join(root, "a"), []string{root})
	if err != nil {
		t.Fatal(err)
	}
	want := []entry{{"open", "a/x.go"}, {"stat", "b"}, {"open", "c/y"}, {"open", "x.go"}, {"stat", "c/absent"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, err := parseLog([]byte("# test log\nopen x\ntestinputs: unobserved: tracing is unavailable"), root, []string{root}); err == nil || !strings.Contains(err.Error(), "unobserved") {
		t.Errorf("an uncacheable log was read: %v", err)
	}
	if got, err := parseLog([]byte("# test log\n"), root, []string{root}); err != nil || len(got) != 0 {
		t.Errorf("a log with no input: %v, %v", got, err)
	}
	if _, err := parseLog([]byte("# test log\nopen x\n\n"), root, []string{root}); err == nil {
		t.Error("an empty line was read")
	}
	if _, err := parseLog(nil, root, []string{root}); err == nil {
		t.Error("an empty log was read")
	}
	if _, err := parseLog([]byte("# test log\nrename x\n"), root, []string{root}); err == nil {
		t.Error("an unknown operation was read")
	}
}

// TestDeclaredAllowanceIsWellFormed: every declared entry is a clean
// relative path with a known grant and a reason. Only a listing or a files
// entry has a pattern, and a pattern is path.Match's, so it matches at one
// depth only; a files entry has one in its last element. Only a subtree is
// the whole tree, and no entry is declared twice. The sweep checks that
// each one is used.
func TestDeclaredAllowanceIsWellFormed(t *testing.T) {
	check := func(owner string, a allowance) {
		p := a.path
		if p == "" || path.Clean(p) != p || path.IsAbs(p) || strings.HasPrefix(p, "../") || p == ".." || p == "." && a.grant != subtree {
			t.Errorf("%s: %q is not a clean path relative to the module root", owner, a.path)
		}
		const meta = `*?[\`
		switch {
		case a.grant < file || a.grant > program:
			t.Errorf("%s: %q has an unknown grant %v", owner, p, a.grant)
		case a.grant == files && !strings.ContainsAny(path.Base(p), meta):
			t.Errorf("%s: the files entry %q has no pattern in its last element; declare a file", owner, p)
		case a.grant != files && a.grant != listing && strings.ContainsAny(p, meta):
			t.Errorf("%s: the %v entry %q has a pattern", owner, a.grant, p)
		}
		if _, err := path.Match(p, ""); err != nil {
			t.Errorf("%s: %q: %v", owner, p, err)
		}
		if strings.TrimSpace(a.reason) == "" {
			t.Errorf("%s: %q has no reason", owner, a.path)
		}
	}
	for dir, list := range declared {
		if path.Clean(dir) != dir || path.IsAbs(dir) || strings.HasPrefix(dir, "..") {
			t.Errorf("declared package %q is not a clean relative directory", dir)
		}
		if len(list) == 0 {
			t.Errorf("declared package %s has no entry", dir)
		}
		seen := map[string]bool{}
		for _, a := range list {
			check(dir, a)
			if seen[a.key()] {
				t.Errorf("%s: %s is declared twice", dir, a.key())
			}
			seen[a.key()] = true
		}
	}
	for _, a := range everyPackage {
		check("every package", a)
	}
	// The checker and the lowerer must stay cached across an edit of an
	// unrelated document (speed plan U2): no entry of theirs covers it, nor
	// a listing of its directory, which an atomic save changes.
	for _, dir := range []string{"internal/stage0/check", "internal/stage0/lower"} {
		for _, a := range append(slices.Clone(everyPackage), declared[dir]...) {
			for _, e := range []entry{{opOpen, "docs/tooling.md"}, {opStat, "docs/tooling.md"}, {opOpen, "docs"}} {
				if covers(a, e) {
					t.Errorf("%s: %q (%v) covers %s %s, so an edit of docs/tooling.md reruns the package", dir, a.path, a.grant, e.op, e.path)
				}
			}
		}
	}
}

// builtOutputs are the declared paths a build writes, so a checkout may
// lack them, each with the package directory whose program is built there.
// A test that looks one up records the lookup even when it is absent, and
// building it changes what the test sees, so the entry stays declared.
var builtOutputs = map[string]string{
	// examples/lintpack/cmd/policy-lint/main.go: go build -o
	// examples/lintpack/bin/policy-lint ./examples/lintpack/cmd/policy-lint
	// (examples/lintpack/.gitignore ignores bin/); the policy tests load
	// the manifest, which looks the program up (lint/run.go).
	"examples/lintpack/bin/policy-lint": "examples/lintpack/cmd/policy-lint",
}

// upwardLookups are the module files the Ergo loader looks for in a
// package's folder and in each folder above it, up to the checkout root.
// Each lookup is an input even where the file is absent (adding one makes
// the folder a module), so an entry for one in the declaring package's
// folder or above it may name an absent path.
var upwardLookups = map[string]bool{"ergo.mod": true}

// lookedUpward reports whether p is a module file the loader looks up from
// the package folder dir: in dir or in a folder above it.
func lookedUpward(dir, p string) bool {
	up := path.Dir(p)
	return upwardLookups[path.Base(p)] && (up == "." || dir == up || strings.HasPrefix(dir, up+"/"))
}

// TestDeclaredAllowancesExistOnDisk: every package of declared is a
// directory of the checkout, every declared entry without a pattern names a
// path of the checkout (a built output may be absent while the package that
// builds it is there, and a module file the loader looks up from the
// package folder upward may be absent), and every pattern matches at least
// one path. An
// entry for a path that is gone grants nothing and hides that no test reads
// it any more; the sweep would say so, but only the full tier runs it. The
// entries every package has (everyPackage) are lookups that are absent by
// nature and are not checked. Mutant: closure-allowance-keeps-deleted-path.
func TestDeclaredAllowancesExistOnDisk(t *testing.T) {
	onDisk := func(p string) string { return filepath.Join("..", "..", filepath.FromSlash(p)) }
	exists := func(p string) bool {
		_, err := os.Stat(onDisk(p))
		return err == nil
	}
	built := map[string]bool{}
	for _, dir := range slices.Sorted(maps.Keys(declared)) {
		if info, err := os.Stat(onDisk(dir)); err != nil || !info.IsDir() {
			t.Errorf("declared package %s is not a directory of the checkout", dir)
		}
		for _, a := range declared[dir] {
			switch {
			case strings.ContainsAny(a.path, `*?[\`):
				if matches, err := filepath.Glob(onDisk(a.path)); err != nil || len(matches) == 0 {
					t.Errorf("%s: the %v entry %q matches no path of the checkout", dir, a.grant, a.path)
				}
			case exists(a.path):
			case builtOutputs[a.path] != "" && exists(builtOutputs[a.path]):
				built[a.path] = true
			case lookedUpward(dir, a.path):
			default:
				t.Errorf("%s: the %v entry %q names no path of the checkout; delete it", dir, a.grant, a.path)
			}
		}
	}
	for _, out := range slices.Sorted(maps.Keys(builtOutputs)) {
		if !built[out] && !exists(out) {
			t.Errorf("built output %s: no declared entry names it, or %s that builds it is gone", out, builtOutputs[out])
		}
	}
}

// Variables that drive the sweep. The sweep runs every test binary of the
// module, so the gate does not run it; it is the acceptance check of the
// closure rule (docs/tooling.md).
const (
	// sweepVariable selects the packages: "all", or a comma list of package
	// directories relative to the module root.
	sweepVariable = "ERGO_CLOSURE_SWEEP"
	// jobsVariable bounds how many test binaries build or run at once.
	jobsVariable = "ERGO_CLOSURE_JOBS"
	// keepVariable names a directory that keeps the binaries' logs and
	// output, and each package's inputs outside its closure.
	keepVariable = "ERGO_CLOSURE_KEEP"
)

// listed is the part of `go list -json` the sweep reads.
type listed struct {
	ImportPath      string
	Dir             string
	ForTest         string
	Deps            []string
	TestGoFiles     []string
	XTestGoFiles    []string
	EmbedFiles      []string
	TestEmbedFiles  []string
	XTestEmbedFiles []string
}

// TestEveryPackageRecordsOnlyItsClosure is the closure rule: it builds the
// test binary of every test package of the module, runs it as cmd/go does
// with a test log, and fails on each recorded input inside the working tree
// that lies outside the package's closure, and on each declared entry no
// input uses. Run it unobserved and uncached, so each binary observes its
// own child processes:
//
//	ERGO_CLOSURE_SWEEP=all go test -count=1 -run TestEveryPackageRecordsOnlyItsClosure ./internal/closure
func TestEveryPackageRecordsOnlyItsClosure(t *testing.T) {
	selection := os.Getenv(sweepVariable)
	if selection == "" {
		t.Skipf("set %s=all (or a comma list of package directories) to run every test binary; see the doc comment", sweepVariable)
	}
	jobs := max(1, runtime.NumCPU()/4)
	if v := os.Getenv(jobsVariable); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			t.Fatalf("%s=%q: want a positive number", jobsVariable, v)
		}
		jobs = n
	}
	binaries := t.TempDir()
	work := binaries
	if keep := os.Getenv(keepVariable); keep != "" {
		work = keep
		if err := os.MkdirAll(work, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	out, err := exec.Command("go", "list", "-m", "-f", "{{.Path}}\n{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	module, root, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	costs, err := readCosts(root, module)
	if err != nil {
		t.Fatal(err)
	}
	cpuCosts, err := readCPUCosts(root, module)
	if err != nil {
		t.Fatal(err)
	}
	sweepCosts, err := readSweepCosts(root)
	if err != nil {
		t.Fatal(err)
	}
	roots := []string{root}
	protect, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if protect != root {
		roots = append(roots, protect)
	}
	// Each test binary runs in the sandbox, so the tree the classifier
	// resolves after the run is the tree the tests read (sandbox_test.go).
	// The sweep first checks the sandbox as a test sees it (S1 to S3);
	// without it the sweep does not run.
	if err := sandboxSupported(); err != nil {
		t.Fatalf("the sweep cannot run: %v", err)
	}
	if err := checkSandboxAsATest(protect, root, filepath.Join(work, "sandbox.out")); err != nil {
		t.Fatalf("the sweep cannot run: %v", err)
	}
	std, err := fillStdStore(root)
	if err != nil {
		t.Fatal(err)
	}
	closures, all := modulePackages(t, root)
	targets, skipped, errs := sweepTargets(selection, closures, all, unsweepable)
	for _, err := range errs {
		t.Error(err)
	}
	if len(errs) > 0 {
		t.FailNow()
	}
	for _, dir := range skipped {
		t.Logf("%s: not swept: %s", dir, unsweepable[dir])
	}
	// The table's packages are checked on every selection: the gate's full
	// tier sweeps one package per step (scripts/gate, sweepStep).
	for dir := range declared {
		if _, ok := closures[dir]; !ok {
			t.Errorf("declared package %s is not a test package of the module", dir)
		}
	}
	for dir := range runsAlone {
		if _, ok := closures[dir]; !ok {
			t.Errorf("the package %s of runsAlone is not a test package of the module", dir)
		}
	}
	for dir := range declaredKernelWrites {
		if _, ok := closures[dir]; !ok {
			t.Errorf("the package %s of a declared kernel write is not a test package of the module", dir)
		}
	}

	type result struct {
		outside  []entry
		used     map[string]bool
		identity string
		took     string
		measured sweepCost
		err      error
		// reused are the entries of the package's recorded runs, when the
		// sweep compares them with its own (reuseCompare).
		reused []entry
		// reusedOnly says the sweep did not run the package's tests: it
		// has no cost to record.
		reusedOnly bool
	}
	reuseBase, reuseMode := os.Getenv(reuseVariable), os.Getenv(reuseModeVariable)
	results := make([]result, len(targets))
	sem := make(chan struct{}, jobs)
	var wg sync.WaitGroup
	for i, dir := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Each package's line as soon as it ends (under -v, go test
			// prints a t.Log at once), so a sweep stopped before its end
			// still shows the verdicts it reached: a stopped 6-hour
			// whole-tree compare had printed none (HEAVY-COST-2 sweep4).
			defer func() {
				t.Logf("%s: done: %s", dir, verdictLine(results[i].took, results[i].err, len(results[i].outside)))
			}()
			name := strings.ReplaceAll(dir, "/", "_")
			reuseNote := ""
			if reuseBase != "" {
				reused, why := reusePackage(reuseBase, roots, dir, filepath.Join(root, filepath.FromSlash(dir)))
				switch {
				case why != "":
					reuseNote = "; reuse refused: " + why
				case reuseMode == reuseCompare:
					results[i].reused = reused
					reuseNote = "; recorded runs reused, compared with a sweep"
				default:
					results[i].took, results[i].reusedOnly = "reused its recorded runs", true
					results[i].used = map[string]bool{}
					results[i].outside = closures[dir].check(reused, results[i].used)
					results[i].identity = identityCounts(reused)
					return
				}
			}
			defer func() { results[i].took += reuseNote }()
			entries, took, measured, err := runPackage(root, protect, roots, dir, filepath.Join(binaries, name+".test"), filepath.Join(work, name), costs[dir], cpuCosts[dir], sweepCosts[dir], std, sem)
			results[i].took, results[i].measured = took, measured
			if err != nil {
				results[i].err = err
				return
			}
			results[i].used = map[string]bool{}
			results[i].outside = closures[dir].check(entries, results[i].used)
			results[i].identity = identityCounts(entries)
			if results[i].reused != nil {
				if d := sameVerdict(closures[dir], dir, entries, results[i].reused); d != "" {
					results[i].err = fmt.Errorf("the verdict on its recorded runs differs from the sweep's: %s", d)
				}
			}
		}()
	}
	wg.Wait()
	// The real costs of the packages that swept to the end, for the gate's
	// record (sweepCostFile); a sweep stopped by a deadline has no cost to
	// record.
	if out := os.Getenv(sweepCostOutVariable); out != "" {
		measured := map[string]sweepCost{}
		for i, dir := range targets {
			if results[i].err == nil && !results[i].reusedOnly {
				measured[dir] = results[i].measured
			}
		}
		data, err := json.Marshal(measured)
		if err == nil {
			err = os.WriteFile(out, data, 0o644)
		}
		if err != nil {
			t.Errorf("%s=%s: %v", sweepCostOutVariable, out, err)
		}
	}

	for i, dir := range targets {
		r := results[i]
		if r.err != nil {
			t.Errorf("%s: %v", dir, r.err)
			continue
		}
		for _, a := range declared[dir] {
			if !r.used[a.key()] {
				t.Errorf("%s: the declared entry %s is an input of no recorded access; remove it", dir, a.key())
			}
		}
		// The counts show whether a package's inputs depend on a change by a
		// process outside the sandbox (docs/tooling.md, the closure rule's
		// limit).
		t.Logf("%s: identity: %s", dir, r.identity)
		if len(r.outside) == 0 {
			t.Logf("%s: every recorded input lies in its closure", dir)
			continue
		}
		if os.Getenv(keepVariable) != "" {
			var b strings.Builder
			for _, e := range r.outside {
				fmt.Fprintf(&b, "%s %s\n", e.op, e.path)
			}
			name := filepath.Join(work, strings.ReplaceAll(dir, "/", "_")+".outside")
			if err := os.WriteFile(name, []byte(b.String()), 0o644); err != nil {
				t.Error(err)
			}
		}
		t.Errorf("%s: %d recorded inputs lie outside its closure:\n%s", dir, len(r.outside), summary(r.outside))
	}
}

// verdictLine is a swept package's line when it ends: how its runs went
// (took), then failed with err, or how many recorded inputs lie outside
// its closure.
func verdictLine(took string, err error, outside int) string {
	switch {
	case err != nil:
		return fmt.Sprintf("%s; failed: %v", took, err)
	case outside > 0:
		return fmt.Sprintf("%s; %d recorded inputs outside its closure", took, outside)
	}
	return took + "; every recorded input lies in its closure"
}

// unsweepable are the test packages the sweep does not run, by package
// directory, each with the reason its tests cannot run in the sweep's
// sandbox. Keep it short: a package here has no checked closure. An empty
// reason, or a directory that is not a test package of the module, fails
// the sweep (sweepTargets).
var unsweepable = map[string]string{
	// Measured at 0a8e52fd (batch-9 B3, b3-red-base-5.log): the merge
	// tier's tests exit 2 and TestSandboxMasksContaminatedInputs fails
	// with "no user namespace: fork/exec /usr/bin/cat: no space left on
	// device".
	"scripts/gate": "its tests start bwrap and processes in new user namespaces (the merge tier's sandbox), which the sweep's sandbox refuses by design (S3: max_user_namespaces is 0)",
}

// sweepTargets resolves the sweep's selection ("all", or a comma list of
// package directories) against the module's test packages (closures, and
// all, sorted) and the skip list: the packages to run, the selected
// packages the skip list holds, and an error for each selected directory
// that is not a test package and each skip with no reason or no package.
func sweepTargets(selection string, closures map[string]closure, all []string, skips map[string]string) (targets, skipped []string, errs []error) {
	for _, dir := range slices.Sorted(maps.Keys(skips)) {
		if strings.TrimSpace(skips[dir]) == "" {
			errs = append(errs, fmt.Errorf("the sweep skips %s with no reason; state why its tests cannot run in the sweep", dir))
		}
		if _, ok := closures[dir]; !ok {
			errs = append(errs, fmt.Errorf("the sweep skips %s, which is not a test package of the module", dir))
		}
	}
	selected := all
	if selection != "all" {
		selected = strings.Split(selection, ",")
	}
	for _, dir := range selected {
		if _, ok := closures[dir]; !ok {
			errs = append(errs, fmt.Errorf("%s: %q is not a test package of the module", sweepVariable, dir))
			continue
		}
		if _, ok := skips[dir]; ok {
			skipped = append(skipped, dir)
			continue
		}
		targets = append(targets, dir)
	}
	return targets, skipped, errs
}

// The sweep's skip list states a reason for each package it skips, names
// only test packages, and takes a skipped package out of a selection,
// "all" or a list.
func TestSweepTargets(t *testing.T) {
	closures := map[string]closure{"a": {}, "b": {}, "c": {}}
	all := []string{"a", "b", "c"}
	for _, c := range []struct {
		name, selection string
		skips           map[string]string
		targets         []string
		skipped         []string
		errs            int
	}{
		{"all, no skips", "all", nil, []string{"a", "b", "c"}, nil, 0},
		{"all, one skip", "all", map[string]string{"b": "why"}, []string{"a", "c"}, []string{"b"}, 0},
		{"a list with a skip", "c,b", map[string]string{"b": "why"}, []string{"c"}, []string{"b"}, 0},
		{"a skip with no reason", "a", map[string]string{"b": ""}, []string{"a"}, nil, 1},
		{"a skip with a blank reason", "all", map[string]string{"b": "  "}, []string{"a", "c"}, []string{"b"}, 1},
		{"a skip of no package", "a", map[string]string{"z": "why"}, []string{"a"}, nil, 1},
		{"a selection of no package", "a,z", nil, []string{"a"}, nil, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			targets, skipped, errs := sweepTargets(c.selection, closures, all, c.skips)
			if !slices.Equal(targets, c.targets) || !slices.Equal(skipped, c.skipped) || len(errs) != c.errs {
				t.Errorf("targets %v, skipped %v, errors %v; want %v, %v and %d errors", targets, skipped, errs, c.targets, c.skipped, c.errs)
			}
		})
	}
	for dir, reason := range unsweepable {
		if strings.TrimSpace(reason) == "" {
			t.Errorf("unsweepable %s has no reason", dir)
		}
	}
}

// identityCounts counts the entries that fail closed on identity: those that
// met a change during the run, those whose object changed after it, and those
// with no identity. opRaced starts with opChanged, so it is tested first.
func identityCounts(entries []entry) string {
	var raced, changed, unidentified int
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e.op, opRaced):
			raced++
		case strings.HasPrefix(e.op, opChanged):
			changed++
		case strings.HasPrefix(e.op, opUnidentified):
			unidentified++
		}
	}
	return fmt.Sprintf("%d changed during, %d changed, %d unidentified, of %d entries", raced, changed, unidentified, len(entries))
}

// modulePackages returns the closure of every test package of the module,
// by package directory, and the directories of the packages with tests.
func modulePackages(t *testing.T, root string) (map[string]closure, []string) {
	t.Helper()
	cmd := exec.Command("go", "list", "-e", "-deps", "-test", "-json=ImportPath,Dir,ForTest,Deps,TestGoFiles,XTestGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles", "./...")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	byPath := map[string]listed{}
	var order []listed
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p listed
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		byPath[p.ImportPath] = p
		order = append(order, p)
	}
	rel := func(dir string) (string, bool) { return relative(dir, []string{root}) }
	// closureOf builds the closure of the package in dir from the packages
	// named by imports.
	closureOf := func(dir string, imports []string) closure {
		var deps, embeds []string
		for _, imp := range imports {
			d, ok := byPath[imp]
			if !ok {
				continue
			}
			ddir, inside := rel(d.Dir)
			if !inside {
				continue
			}
			deps = append(deps, ddir)
			for _, files := range [][]string{d.EmbedFiles, d.TestEmbedFiles, d.XTestEmbedFiles} {
				for _, f := range files {
					embeds = append(embeds, path.Join(ddir, f))
				}
			}
		}
		return newClosure(dir, deps, embeds)
	}
	byDir := map[string]listed{}
	for _, p := range order {
		if dir, inside := rel(p.Dir); inside && p.ForTest == "" && !strings.Contains(p.ImportPath, " ") && !strings.HasSuffix(p.ImportPath, ".test") {
			byDir[dir] = p
		}
	}
	closures := map[string]closure{}
	var targets []string
	for dir, p := range byDir {
		if len(p.TestGoFiles)+len(p.XTestGoFiles) == 0 {
			continue
		}
		main, ok := byPath[p.ImportPath+".test"]
		if !ok {
			t.Fatalf("go list has no test main for %s", p.ImportPath)
		}
		c := closureOf(dir, append([]string{p.ImportPath + " [" + p.ImportPath + ".test]", p.ImportPath + "_test [" + p.ImportPath + ".test]"}, main.Deps...))
		c.programs = map[string]closure{}
		for _, a := range c.declared {
			if a.grant != program {
				continue
			}
			prog, ok := byDir[a.path]
			if !ok {
				t.Fatalf("%s: the declared program %s is not a package of the module", dir, a.path)
			}
			c.programs[a.path] = closureOf(a.path, append([]string{prog.ImportPath}, prog.Deps...))
		}
		closures[dir] = c
		targets = append(targets, dir)
	}
	slices.Sort(targets)
	return closures, targets
}

// runPackage builds the test binary of the package in dir (outside the
// sandbox, which leaves the working tree writable for the go command) and
// runs it (runTests), in the runs planRuns splits it into over costs, its
// recorded test times. The build and each run hold a slot of sem, and the
// runs take their slots heaviest first. It returns the recorded inputs of
// every run. The log and the output of a package run whole go to stem.log
// and stem.out, of a run of a split package to stem.<i>.log and
// stem.<i>.out. took says how long the build and each run took once it
// held its slot. recorded is the package's last recorded sweep
// (sweepCostFile), which bounds the build and the runs; measured is what
// this sweep took.
func runPackage(root, protect string, roots []string, dir, binary, stem string, costs, cpu map[string]float64, recorded sweepCost, std string, sem chan struct{}) (entries []entry, took string, measured sweepCost, err error) {
	sem <- struct{}{}
	start := time.Now()
	err = buildTestBinary(root, dir, binary, recorded.Run)
	build := time.Since(start)
	took = "build " + build.Round(100*time.Millisecond).String()
	<-sem
	if err != nil {
		return nil, took, measured, err
	}
	pkgDir := filepath.Join(root, filepath.FromSlash(dir))
	names, err := scanTests(pkgDir)
	if err != nil {
		return nil, took, measured, err
	}
	plan, err := sweepPlan(dir, names, costs)
	if err != nil {
		return nil, took, measured, err
	}
	plan = withDeadlineCosts(plan, cpu, recorded)
	entries, durations, err := runPlan(protect, roots, dir, pkgDir, stem, binary, plan, std, sem, nil)
	shown := make([]string, len(durations))
	for i, d := range durations {
		shown[i] = d.Round(100 * time.Millisecond).String()
	}
	took += fmt.Sprintf(", %d runs of at most %.0fs of recorded test time (%.0fs in all): %s", len(plan), sweepRunBudget, planCost(plan), strings.Join(shown, " "))
	measured = measuredSweep(build, durations, time.Since(start))
	if recorded.Sweep > 0 {
		took += fmt.Sprintf("; recorded sweep %.0fs, slowest run %.0fs (%s)", recorded.Sweep, recorded.Run, sweepCostFile)
	}
	return entries, took, measured, err
}

// runPlan runs the planned runs of one package's test binary, each in its
// own sandbox, as many at once as sem holds, the heaviest first, with extra
// in their environment, and returns the union of their recorded inputs and
// each run's wall time, in plan order.
//
// The runs share one Go build cache (sharedCache), made empty for the
// package and removed after its last run: each run's other scratch
// directories stay its own. Each run had its own empty GOCACHE until gl-
// sweep-cache, so each one built again what the tests build (the lowering's
// native tests build every program with the runtime): 9 runs of
// internal/stage0/lower took 1546 CPU-s where 4 took 1277 (fu-sweep-deadline,
// measured). A build that a run takes from the cache reads none of what the
// build read: those reads are in the log of the run of this package that
// made the entry, so the union of the runs, which the closure checks, has
// them still. A cache that another package's runs filled would hide them
// (TestSharedCacheKeepsEachPackagesInputs). A std store (std, when not
// empty; fillStdStore) seeds the cache with the standard library's
// compiles, which read nothing in the working tree.
func runPlan(protect string, roots []string, dir, pkgDir, stem, binary string, plan []sweepRun, std string, sem chan struct{}, extra []string) ([]entry, []time.Duration, error) {
	cache, err := newSharedCache()
	if err != nil {
		return nil, nil, err
	}
	defer removeTree(cache)
	if std != "" {
		if _, err := seedCache(std, cache); err != nil {
			return nil, nil, fmt.Errorf("seeding the shared cache from the std store %s: %w", std, err)
		}
	}
	runs := make([][]entry, len(plan))
	errs := make([]error, len(plan))
	durations := make([]time.Duration, len(plan))
	var wg sync.WaitGroup
	// The heaviest run takes the first slot, so the longest run starts
	// first and the package's last run to end is a light one.
	for _, i := range heaviestFirst(plan) {
		run := plan[i]
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			runStem := stem
			if len(plan) > 1 {
				runStem = fmt.Sprintf("%s.%d", stem, i+1)
			}
			start := time.Now()
			runs[i], errs[i] = runTestsWith(protect, roots, dir, pkgDir, runStem, cache, run.deadlineCost, extra, binary, run.args...)
			durations[i] = time.Since(start)
			errs[i] = runFailure(i, len(plan), run, errs[i])
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, durations, err
	}
	var entries []entry
	for _, run := range runs {
		entries = append(entries, run...)
	}
	slices.SortFunc(entries, func(a, b entry) int { return cmp.Or(strings.Compare(a.path, b.path), strings.Compare(a.op, b.op)) })
	return slices.Compact(entries), durations, nil
}

// buildTestBinary builds the test binary of the package in dir. The build
// has a run's bound (runDeadline of cost, the package's slowest recorded
// sweep run), so a build that does not end fails with its package named.
func buildTestBinary(root, dir, binary string, cost float64) error {
	bound, err := runDeadline(cost)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "test", "-c", "-o", binary, "./"+dir)
	build.Dir = root
	build.WaitDelay = bound
	if out, err := build.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("go test -c ./%s did not end within %v (%s, or this test's own deadline)\n%s", dir, bound.Round(time.Second), runDeadlineVariable, out)
		}
		return fmt.Errorf("go test -c: %v\n%s", err, out)
	}
	return nil
}

// sweepEnvironment is the environment a cached test may receive.
func sweepEnvironment() []string { return testenv.Environment(os.Environ()) }

// runTests runs a test binary the way cmd/go runs a cacheable test: from
// the package directory, with the environment a cached test may receive
// (and extra) and a test log. It runs it in a sandbox (runProtected) whose
// working tree is protect and whose scratch directories are fresh for this
// run, and returns the recorded inputs inside the roots. pkg names the
// package in a violation. The test log and the output are kept in
// stem.log and stem.out.
//
// It classifies the log before it removes the run's scratch directories:
// a path the tests recorded through a link they left in scratch then
// resolves through that link, as the read did if the link is unchanged (a
// run with identity replays the access-time walk instead). Classified after the
// removal, such a path would name an absent place in scratch, which is no
// input, and the read would be classified by nothing.
func runTests(protect string, roots []string, pkg, pkgDir, stem string, extra []string, binary string, args ...string) ([]entry, error) {
	return runTestsWith(protect, roots, pkg, pkgDir, stem, "", 0, extra, binary, args...)
}

// runTestsWith is runTests with cache, when not empty, as the run's
// GOCACHE: a directory the runs of one package share (runPlan), writable in
// the run's sandbox as its scratch directories are; and with cost, the
// run's recorded seconds, which set its deadline (runDeadline).
func runTestsWith(protect string, roots []string, pkg, pkgDir, stem, cache string, cost float64, extra []string, binary string, args ...string) ([]entry, error) {
	var entries []entry
	classify := func(run observedRun) (err error) {
		entries, err = run.entries(roots)
		return err
	}
	if _, err := runObserved(protect, pkg, pkgDir, stem, cache, cost, extra, classify, binary, args...); err != nil {
		return nil, err
	}
	return entries, nil
}

// observedRun is one run of a test binary as the sweep runs it: the test log
// and what its observer saw at access time.
type observedRun struct {
	pkgDir, stem string
	log          []byte
	id           *accessIdentity
}

// entries classifies the run's recorded inputs inside the roots (readLog).
func (o observedRun) entries(roots []string) ([]entry, error) {
	entries, err := readLog(o.log, o.pkgDir, roots, os.TempDir(), o.id)
	if err != nil {
		return nil, fmt.Errorf("%s.log: %w (run the sweep with -count=1, so it is not observed itself)", o.stem, err)
	}
	return entries, nil
}

// runObserved is runTestsWith up to the classification. classify, if not
// nil, runs while the run's scratch directories still exist.
func runObserved(protect, pkg, pkgDir, stem, cache string, cost float64, extra []string, classify func(observedRun) error, binary string, args ...string) (observedRun, error) {
	fail := func(err error) (observedRun, error) { return observedRun{}, err }
	s, err := newScratch()
	if err != nil {
		return fail(err)
	}
	defer s.remove()
	log := filepath.Join(s.log, "test.log")
	identityFile := filepath.Join(s.log, "identity.json")
	// The run is stopped when it makes no progress for its quiet window,
	// or at its end (runWithin). The binary's own deadline ends inside the
	// run's end (runTestTimeout); with no end, it has none.
	deadline, err := runDeadline(cost)
	if err != nil {
		return fail(err)
	}
	timeout := time.Duration(0)
	if end := runEnd(); !end.IsZero() {
		timeout = runTestTimeout(time.Until(end))
	}
	args = append([]string{"-test.paniconexit0", "-test.timeout=" + timeout.String(), "-test.testlogfile=" + log}, args...)
	// The observer of the test binary (testinputs.Main) records the
	// identity of each access at access time (testinputs.IdentityVariable).
	// A package the observer cannot observe gets no identity file to write.
	_, unobserved := unobservable[pkg]
	vars := []string{"PWD=" + pkgDir}
	if !unobserved {
		vars = append(vars, testinputs.IdentityVariable+"="+identityFile)
	}
	scratchEnv, scratchDirs := s.env(), s.dirs()
	if cache != "" {
		scratchEnv = withEnv(scratchEnv, "GOCACHE="+cache)
		scratchDirs = append(scratchDirs, cache)
	}
	env := withEnv(sweepEnvironment(), append(append(vars, scratchEnv...), extra...)...)
	sb := sandbox{Root: protect, Scratch: scratchDirs}
	if cache != "" {
		sb.Shared = []string{cache}
	}
	for _, k := range declaredKernelWrites[pkg] {
		sb.Kernel = append(sb.Kernel, k.point)
	}
	if err := runProtectedWithin(sb, pkg, pkgDir, env, stem+".out", deadline, binary, args...); err != nil {
		return fail(err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(stem+".log", data, 0o644); err != nil {
		return fail(err)
	}
	id, err := testinputs.ReadIdentity(identityFile)
	switch {
	case unobserved:
		// No access has an identity, so each recorded input in the
		// working tree fails closed: only an exact declared entry covers it.
		id = testinputs.Identity{}
	case err != nil:
		if bytes.HasSuffix(data, []byte("\n")) {
			return fail(fmt.Errorf("%s: the run has no access-time identity of its inputs (it did not run under testinputs.Main): %w", pkg, err))
		}
		id = testinputs.Identity{} // the log says why it is unobserved
	}
	if raw, err := os.ReadFile(identityFile); err == nil && !unobserved {
		if err := os.WriteFile(stem+".identity.json", raw, 0o644); err != nil {
			return fail(err)
		}
	}
	writable := append(append([]string{"/dev/shm"}, scratchDirs...), sb.Kernel...)
	run := observedRun{pkgDir: pkgDir, stem: stem, log: data, id: newAccessIdentity(id, writable)}
	if classify != nil {
		if err := classify(run); err != nil {
			return fail(err)
		}
	}
	return run, nil
}

// summary groups inputs by their first two path elements, with a count and
// up to three examples each.
func summary(entries []entry) string {
	groups := map[string][]entry{}
	var keys []string
	for _, e := range entries {
		parts := strings.SplitN(e.path, "/", 3)
		key := strings.Join(parts[:min(2, len(parts))], "/")
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], e)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, k := range keys {
		g := groups[k]
		fmt.Fprintf(&b, "  %s: %d", k, len(g))
		for _, e := range g[:min(3, len(g))] {
			fmt.Fprintf(&b, " [%s %s]", e.op, e.path)
		}
		b.WriteString("\n")
	}
	return b.String()
}
