package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cevr/ergo/internal/ergobuild"
	"github.com/cevr/ergo/scripts/mutants/covfile"
)

// durationsFile records measured per-test seconds for the sharded packages.
// It only balances shards; a stale file costs wall time, never coverage.
const durationsFile = "scripts/gate/durations.json"

// shardTarget is the measured work each Go test process should receive.
const shardTargetSeconds = 12.0

// testTools are the executables Go tests spawn besides the Go toolchain,
// whose binary and version Go's test cache already keys on: git, and sh,
// which runs the shell scripts tests write.
var testTools = []string{"git", "sh"}

// hostTestPackages are test packages whose results depend on the host in
// ways Go's test cache does not record: the programs they and the code they
// test run (git, sh, ps, systemd-run, the go command), the kernel's cgroups,
// the user's service manager and the file systems of the temporary
// directories. scripts/gate is one: the gate runs git and ps on every run,
// and its storage property runs gates in real systemd scopes. The gate runs
// each with -count=1, so a host test never replays: it runs on every gate,
// with -parallel hostTestParallel.
var hostTestPackages = []string{"scripts/gate"}

// maxHostTestParallel bounds the parallel tests of a host package
// (hostTestParallel): the step passes -parallel at most 8, and at most the
// CPU budget. A test binary's default -parallel is its GOMAXPROCS, which the
// gate holds at most at the CPU budget (stepGOMAXPROCS), so the bound can
// lower the default only when that is above 8. No parallel test of scripts/gate
// starts a gate in a systemd scope: the scope tests and the output-storage
// layouts run one at a time (TestBudgetOutputStorage). The 8 dates from
// before the CPU budget (02e1653e), when the 24 storage layouts ran as
// parallel gates: on a 16-CPU host at a 1-minute load of 13 to 60 the
// package took 151 s at 4, 126 s at 6 and 114 s at 8. It was not measured
// again since.
const maxHostTestParallel = 8

// hostTestParallel is the -parallel of a host package's step.
func hostTestParallel() string {
	return strconv.Itoa(min(maxHostTestParallel, stepCPUs()))
}

// sandboxHostTests are the tests of a host package that the full tier runs
// each in a step of its own, beside the package's step, which skips them:
// the tests that start the merge tier's sandbox (startsSandbox in
// scripts/gate) and start no gate in a systemd scope. Each runs alone in
// its process (it sets the environment, so it is not parallel), and most
// build Go programs in a cold sandbox cache, so they made up most of the
// package's step, whose tests otherwise ran one after another: at batch-9
// 4377b668 the package took 509 s at a CPU budget of 4 on a quiet host, of
// which these took 300 s (TestMergeTierSandboxRegression alone 164 s), and
// under the batch gate's load of 17 the one step passed the 15 minute
// testTimeout (b9-fix-gate, measured). As steps of their own they run at
// once with the package's step, within the gate's CPU budget. A test that
// starts a gate in a systemd scope stays in the package's step, where the
// scope tests run one at a time (maxHostTestParallel).
// TestSandboxHostTestsAreTheSandboxTests keeps the list.
var sandboxHostTests = map[string][]string{
	"scripts/gate": {
		"TestMergeTierSandboxRegression",
		"TestMergeTierInputContractRegression",
		"TestMergeTierSandboxConcurrent",
		"TestMergeGateStopsOnGroupSIGTERM",
		"TestSandboxAdmitsSymlinkRoots",
		"TestSandboxArgvBindsAdmittedRoots",
		"TestSandboxModuleZipIsConstructed",
		"TestSandboxPlanOfThisHost",
		"TestMergeTierFailsClosed",
		"TestSandboxMasksContaminatedInputs",
	},
}

// hostSteps declares the full tier's steps of the host package pkg: one
// step per test of sandboxHostTests, then the package's step, which skips
// them (shardArgs), so each test runs in exactly one step. Every step runs
// uncached (-count=1) with -parallel hostTestParallel. A step weighs its
// tests' recorded time (measured, the package's rows): the package's step
// the rows that no sandbox test's step holds.
func hostSteps(root, pkg, relative string, measured map[string]float64) []*Step {
	name := fmt.Sprintf("go test %s (host, every run)", shortPackage(root, pkg))
	var groups [][]string
	for _, test := range sandboxHostTests[relative] {
		groups = append(groups, []string{test})
	}
	rest := []string{}
	for test := range measured {
		if !slices.Contains(sandboxHostTests[relative], test) {
			rest = append(rest, test)
		}
	}
	selections := shardArgs(append(groups, nil))
	var steps []*Step
	for i, selection := range selections {
		step := &Step{Name: name, Needs: []string{"go test build"}, Weight: recordedSeconds(rest, measured), Class: classHeavy}
		if i < len(groups) {
			step.Name += " " + groups[i][0]
			step.Weight = recordedSeconds(groups[i], measured)
		}
		step.Argv = append(append([]string{"go", "test", "-count=1", "-parallel", hostTestParallel(), testTimeoutFor(step.Weight)}, selection...), pkg)
		steps = append(steps, step)
	}
	return steps
}

// goRuntimeEnvironment are variables every Go-built program reads at startup.
// They change what a program prints without changing its bytes: GODEBUG=
// inittrace=1 writes to standard error, GOTRACEBACK shapes a crash report. A
// step that runs Go programs and asserts their output keys on them, through
// the "go" tool fingerprint or the test tool digest.
var goRuntimeEnvironment = []string{"GODEBUG", "GOGC", "GOMEMLIMIT", "GOMAXPROCS", "GOTRACEBACK"}

// The closure sweep (internal/closure, TestEveryPackageRecordsOnlyItsClosure)
// builds a package's test binary, runs it with a test log and fails on a
// read of the checkout outside the package's declared closure: the check
// that the fast tier's package keys (replay.PackageKey) cover what each
// package's tests read. sweepVariable selects what it sweeps: "all", or a
// comma list of package directories; the gate's steps each sweep one
// package. Which packages it skips, and why, is internal/closure's (the
// gate names none).
const (
	sweepTest     = "TestEveryPackageRecordsOnlyItsClosure"
	sweepPackage  = "./internal/closure"
	sweepVariable = "ERGO_CLOSURE_SWEEP"
	// sweepTable is the file of the sweep and of the closure table.
	sweepTable = "internal/closure/closure_test.go"
)

// sweepOS is the GOOS whose steps the gate declares: runtime.GOOS, which a
// test sets to another to read that OS's steps (TestClosureSweepTier).
var sweepOS = runtime.GOOS

// sweepSupported says whether the closure sweep can run here. Its sandbox
// needs Linux user and mount namespaces; on any other OS (macOS)
// internal/closure reports the sweep unsupported and fails it. So the gate
// declares the sweep steps of both tiers only on Linux, as it observes a
// fast step's reads only there (observable).
func sweepSupported() bool { return sweepOS == "linux" }

// sweepStdVariable names the directory of the closure sweep's std store
// (internal/closure, stdStoreVariable). Each step's TMPDIR is its own
// (stepTempDir), and the store lived under it: every sweep step filled a
// store of its own, 781 MB each, ten at once in a merge tier's sandbox
// (7.7 GB of its 12 GB; ENOSPC in the sweeps, fu-gate-sandbox). The sweeps
// of a run share sweepStdDir, beside the steps' directories: in the merge
// tier's sandbox, inside its scratch temporary directory.
const sweepStdVariable = "ERGO_CLOSURE_STD_DIR"

// sweepRunDeadlineVariable (internal/closure, runDeadlineVariable) is the
// quiet window of each run of a sweep: the sweep stops a run only when all
// its processes have used no CPU and written nothing for that long
// (SWEEP-DEADLINE), so a run that still computes is never cut, however
// long it takes. Thirty minutes stops only a hang. Before the CPU-progress
// rule it was a whole-run bound, raised to 3 hours after the merge tiers at
// fca9f4f96, 36b1f8335 and fba159c29 cut cmd/ergo's runs while they still
// used CPU at load 50-120 (I19 rerun, verify r4). AGENTS.md: a deadline
// only stops a hung test.
const (
	sweepRunDeadlineVariable = "ERGO_CLOSURE_RUN_DEADLINE"
	sweepRunDeadline         = 30 * time.Minute
)

// sweepStdDir is the one std store directory of the run's sweeps.
func sweepStdDir() string {
	return filepath.Join(os.TempDir(), "ergo-gate", "closure-std")
}

// sweepStep runs the closure sweep over selection, one package directory,
// whose expected seconds are weight (sweepWeight). The sweep runs a
// package's test binary in runs of at most a set recorded test time each
// (internal/closure, planRuns), so many at a time as its jobs allow and the
// rest in turn, and stops a run that passes its own deadline (hangDeadline
// of the run's recorded cost there) with its package and slowest tests
// named. The step's timeout, hangDeadline of weight, must outlast every
// run of the package in turn: a fixed 45 minutes let the runs of
// internal/stage0/lower, which took 2210 s under the batch-16b merge tier's
// load, reach their own 20 minute deadline (gate16b-fix3). It is a safety
// net for a sweep that hangs, as every go test step's timeout is.
//
// Each run's own deadline is sweepRunDeadline, and the step's timeout adds
// it to hangDeadline of weight, so a run started late in the step still
// has all of it.
func sweepStep(selection string, weight float64) *Step {
	return &Step{
		Name:    "closure sweep",
		Argv:    []string{"go", "test", "-timeout=" + (hangDeadline(weight) + sweepRunDeadline).String(), "-run", "^" + sweepTest + "$", sweepPackage},
		Env:     []string{sweepVariable + "=" + selection, sweepStdVariable + "=" + sweepStdDir(), sweepRunDeadlineVariable + "=" + sweepRunDeadline.String()},
		ToolEnv: testTools,
		Sweep:   selection,
		Weight:  weight,
		Class:   classHeavy,
	}
}

// buildCLIStep builds the ergo CLI into bin/ergo, once per gate run.
const buildCLIStep = "build bin/ergo"

// buildCLI is the step buildCLIStep. A whole-gate replay runs it too
// (rebuildOutputs), so bin/ergo matches the tree after a replay.
func buildCLI(root string) *Step {
	return &Step{Name: buildCLIStep, Needs: []string{"go test build"}, Argv: stagedBuild(root, "bin/ergo", "./cmd/ergo"), Env: []string{ergobuild.Cgo}, Writes: gateOutputs, Class: classFast}
}

// buildSelfStep builds the self-hosted CLI into bin/ergo-self through
// scripts/build-ergo.sh, which builds both bin/ergo and bin/ergo-self and
// leaves each file's mtime alone when its bytes are unchanged.
const buildSelfStep = "build bin/ergo-self"

// buildErgoScript runs scripts/build-ergo.sh. It is appended to
// reviewedScripts at package init, so the gate's script registry stays the
// one place a step's shell text is reviewed.
var buildErgoScript = &reviewedScript{
	name: "build ergo binaries",
	text: "sh scripts/build-ergo.sh",
}

// hygieneScript runs the repository hygiene rules with the self-hosted
// CLI that buildSelfStep wrote (ergo verify hygiene).
var hygieneScript = &reviewedScript{
	name: "hygiene rules",
	text: "./bin/ergo-self verify hygiene",
}

func init() { reviewedScripts = append(reviewedScripts, buildErgoScript, hygieneScript) }

// buildSelf is the step buildSelfStep. It needs buildCLIStep so the two
// builders of bin/ergo never write it at once; build-ergo.sh stages each
// binary beside its destination and replaces it only when the bytes differ.
func buildSelf() *Step {
	return &Step{Name: buildSelfStep, Needs: []string{buildCLIStep}, Argv: buildErgoScript.command(), Env: []string{ergobuild.Cgo}, Writes: gateOutputs, Class: classFast}
}

// cliTestPackages are the test packages whose tests run the ergo CLI. A
// test process built cmd/ergo for itself, so a package in n shards built it
// n times per run, each build racing the others after an edit of the
// compiler (fast-cpu, batch 9). In every tier each step of these packages
// needs buildCLIStep and names its output in cliTestEnvironment, so the
// tests run the binary that this run built. The package's key covers what
// the binary is built from: its closure table entry grants the cmd/ergo
// program (internal/closure), and the toolchain is in every key. The tests
// build the CLI themselves when the variable is unset (a bare go test), and
// fail when the file it names is missing.
var cliTestPackages = []string{"internal/stage0/lower"}

// cliTestEnvironment names the gate's CLI to a cliTestPackages step: the
// path is relative to the module root, so the value, a part of the step's
// key, is the same on every run and in every checkout.
var cliTestEnvironment = []string{"ERGO_TEST_CLI=bin/ergo"}

// corpusGcPackage's full-tier steps set corpusGcEnvironment, which runs
// its TestCorpusCompilesWithGc: gc and go vet over the whole lowered corpus
// in one go command each (266 CPU-s at the share, test-speed T5). It runs
// once per full tier (plan Q2), and not in the package's other runs (a
// bare go test, the closure sweep, the mutant ledger). The fast tier runs
// -short, which skips it, and checks with go/types in process.
const corpusGcPackage = "internal/stage0/lower"

var corpusGcEnvironment = []string{"ERGO_TEST_CORPUS_GC=1"}

// sizesStep is the full tier's size receipt (binsize plan, BS0): the
// command internal/sizes/cmd/sizes builds the fixtures as `ergo build` does,
// default and stripped, with a Go hello control, prints one JSON receipt per
// fixture, and fails a fixture over its budget (internal/sizes/budgets.json).
// It is a command and not a test, so a checker edit reaches no extra test
// package in the fast tier. Its Weight is its measured seconds with an
// empty Go build cache (71.1 s at GOMAXPROCS=1 with its own compile, 2026-11-10).
const (
	sizesStep    = "sizes"
	sizesCommand = "./internal/sizes/cmd/sizes"
	sizesWeight  = 71.1
)

// gofmtDirectories are the Go trees the gate requires to be gofmt-clean.
var gofmtDirectories = []string{"cmd", "internal", "runtime", "scripts/gate", "scripts/conformance", "scripts/examples", "tools/provenance", "site"}

// provenanceManifest lists the checker functions that may make syntax nodes;
// the provenance analyzer flags a node made anywhere else in the checker.
const provenanceManifest = "internal/stage0/check/testdata/provenance-manifest.txt"

// gateSteps declares the gate's steps over the module's Go packages.
func gateSteps(root string) ([]*Step, error) {
	packages, err := goPackages(root)
	if err != nil {
		return nil, err
	}
	if err := checkDurationRows(root, packages); err != nil {
		return nil, err
	}
	omitted, err := omittedFromEnvironment()
	if err != nil {
		return nil, err
	}
	if packages, err = withoutOmitted(modulePath(root), packages, omitted); err != nil {
		return nil, err
	}
	return declareSteps(root, packages)
}

// checkDurationRows fails when durations.json has a row for no package of
// packages, the module's (staleDurationRows). A package with no row is no
// failure: it weighs by its count of tests (countedSeconds).
func checkDurationRows(root string, packages []string) error {
	durations, err := readDurations(root)
	if err != nil {
		return err
	}
	if stale := staleDurationRows(durations, packages); len(stale) > 0 {
		return fmt.Errorf("%s has rows for no package of the module: %s; remove them (./scripts/gate.sh -record-durations writes a package's row under its import path)", durationsFile, strings.Join(stale, ", "))
	}
	return nil
}

// declareSteps declares the gate's steps, testing the given Go packages. A
// test that inspects a declaration passes the packages itself: listing them
// walks the whole module, so Go's test cache would key that test on every
// directory's entries, including the ones the gate's own steps rewrite.
func declareSteps(root string, packages []string) ([]*Step, error) {
	var steps []*Step
	add := func(step *Step) *Step {
		steps = append(steps, step)
		return step
	}
	add(&Step{Name: "no tracked python bytecode", Argv: bytecodeScript.command(), Class: classFast})
	add(&Step{Name: "wayfinder snapshot check", Needs: []string{buildSelfStep}, Argv: []string{"./bin/ergo-self", "run", "./compiler/cmd/wayfinder", "check", "--snapshot"}, Inputs: wayfinderSnapshotInputs(), Writes: ergoRunOutputs, Class: classFast})

	// The Foldkit check walks the snapshot directory, so files Git ignores
	// there are inputs too.
	foldkit := ergoRunInputs("conformance", "conformance/")
	foldkit.Installed = []string{"conformance/upstream/foldkit-d21db423"}
	add(&Step{Name: foldkitStep, Needs: []string{buildSelfStep}, Argv: []string{"./bin/ergo-self", "run", "./compiler/cmd/conformance", "foldkit", "--self-check"}, Inputs: foldkit, Writes: ergoRunOutputs, Class: classFast})
	add(effectMappingStep())

	add(&Step{Name: "gofmt", Argv: gofmtScript.command(append([]string{"gofmt"}, gofmtDirectories...)...), Class: classFast})
	// The rules of the Go sources (internal/residue): one check that keeps
	// its answers in Ergo's store, so it reruns only the rules an edit
	// reaches; it writes no file (its -fix does).
	add(&Step{Name: "residue rules", Argv: []string{"go", "run", "./scripts/residue"}, Class: classFast})
	// Building every test binary once lets vet, the shards and the CLI build
	// reuse one compilation instead of racing to repeat it.
	add(&Step{Name: fullBuildStep, Argv: []string{"go", "test", testTimeout, "-run", "^$", "./..."}, Class: classHeavy})
	add(&Step{Name: "go vet", Needs: []string{"go test build"}, Argv: vetScript.command(), Inputs: vetInputs(), Class: classFast})
	// No step vets for a 32-bit target: 32-bit is not promised (AGENTS.md:
	// "Go is the only target … any other target is a diagnostic"; the native
	// backend's only target is linux/amd64).
	// Every GOOS the toolchain lists vets, or names why it cannot
	// (scripts/vetgoos; FU-freebsd). Full tier: it compiles std for 18
	// systems, 600 s cold at 4 CPUs and 20 s for six warm (load 44 to 55,
	// 2026-11-15), far past the fast tier's 2 s.
	add(&Step{Name: "go vet every GOOS", Argv: []string{"go", "run", "./scripts/vetgoos"}, Weight: 600, Class: classHeavy})
	// The round tier's backtest over the mutant runner's coverage store
	// and the ledgers, and its replay to HEAD (backtest.go, CS-ROUND). The
	// store lives on the workbox (Linux), not in the checkout: the step
	// runs there, with the store's directory and its index's digest in its
	// key, and fails on a missing store.
	if runtime.GOOS == "linux" {
		cache, err := covfile.CacheDir()
		if err != nil {
			return nil, err
		}
		add(&Step{Name: "coverage store backtest", Argv: []string{"go", "run", "./scripts/gate", "-backtest"}, Env: []string{covfile.CacheVariable + "=" + cache, "ERGO_COVER_INDEX=" + storeIndexDigest()}, Class: classHeavy})
	}
	// The analyzer's controls are a go test of another module, uncached,
	// and its run builds and loads the checker with x/tools: full tier.
	add(&Step{Name: "provenance analyzer", Argv: provenanceAnalyzer(root), Class: classHeavy})

	durations, err := readDurations(root)
	if err != nil {
		return nil, err
	}
	// pkgDir is the directory of the module's package pkg (packageSeconds
	// counts its tests when it has no row).
	pkgDir := func(pkg string) string {
		return filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(pkg, modulePath(root)+"/")))
	}
	cpu, err := readTestCPU(root)
	if err != nil {
		return nil, err
	}
	sweepCosts, err := readSweepCosts(root)
	if err != nil {
		return nil, err
	}
	rt := packageSeconds(durations[modulePath(root)+"/runtime/rt"], pkgDir(modulePath(root)+"/runtime/rt"))
	add(&Step{Name: "explored scheduler", Argv: []string{"go", "test", "-tags", "ergoexplore", testTimeoutFor(rt), "./runtime/rt"}, Weight: rt, Class: classHeavy})
	// runtime/v1 and its rpc leaf in the explored build (explore_on.go,
	// explore_laws.go, rpc explore_rpc_test.go):
	// the whole package, so a new test cannot skip the controlled
	// scheduler; its waits go through the scheduler (runtime.md, Explored
	// schedules). The tagged run has no row of its own, so the step weighs
	// runtime/v1's record.
	v1 := packageSeconds(durations[modulePath(root)+"/runtime/v1"], pkgDir(modulePath(root)+"/runtime/v1"))
	add(&Step{Name: "explored runtime/v1", Argv: []string{"go", "test", "-tags", "ergoexplore", testTimeoutFor(v1), "./runtime/v1", "./runtime/v1/rpc"}, Weight: v1, Class: classHeavy})
	var unsharded []string
	for _, pkg := range packages {
		relative := strings.TrimPrefix(pkg, modulePath(root)+"/")
		if slices.Contains(hostTestPackages, relative) {
			for _, step := range hostSteps(root, pkg, relative, durations[pkg]) {
				add(step)
			}
			continue
		}
		_, ok := durations[pkg]
		// The shards' cost per test: CPU where testCPUFile has the
		// package's rows, else wall (shardCosts).
		measured := shardCosts(durations, cpu, pkg)
		cli := slices.Contains(cliTestPackages, relative)
		// A CLI package always gets steps of its own, which need the
		// CLI's build (cliTestPackages); unmeasured, it runs in one.
		if !cli && (!ok || !slices.Contains(slowPackages, "./"+relative)) {
			unsharded = append(unsharded, pkg)
			continue
		}
		needs, env := []string{"go test build"}, []string(nil)
		if cli {
			needs, env = append(needs, buildCLIStep), cliTestEnvironment
		}
		if relative == corpusGcPackage {
			env = append(slices.Clone(env), corpusGcEnvironment...)
		}
		dir := filepath.Join(root, strings.TrimPrefix(pkg, modulePath(root)+"/"))
		names, err := testNames(dir)
		if err != nil {
			return nil, err
		}
		total := 0.0
		for _, name := range names {
			total += measured[name]
		}
		n := int(math.Ceil(total / shardTargetSeconds))
		n = max(1, min(n, stepCPUs(), len(names)))
		groups := shard(names, measured, n)
		selections, weights := shardArgs(groups), shardWeights(groups, measured)
		for i, selection := range selections {
			argv := append([]string{"go", "test", "-json", testTimeoutFor(weights[i])}, selection...)
			add(&Step{Name: fmt.Sprintf("go test %s [%d/%d]", shortPackage(root, pkg), i+1, len(selections)), Needs: needs, Argv: append(argv, pkg), Env: env, ToolEnv: testTools, Observe: true, GoStore: slices.Contains(goStorePackages, relative), Weight: weights[i], Class: classHeavy})
		}
	}
	others := 0.0
	for _, pkg := range unsharded {
		others += packageSeconds(durations[pkg], pkgDir(pkg))
	}
	add(&Step{Name: "go test (other packages)", Needs: []string{"go test build"}, Argv: append([]string{"go", "test", "-json", testTimeoutFor(others)}, unsharded...), ToolEnv: testTools, Observe: true, Weight: others, Class: classHeavy})
	add(&Step{Name: sizesStep, Needs: []string{"go test build"}, Argv: []string{"go", "run", sizesCommand}, Weight: sizesWeight, Class: classHeavy})
	// The full tier sweeps every package's closure on every run (gate-tier
	// round 1 and plan G2: "always in the full tier"; owner question 3 of
	// batch 9, on its default), one package per step, as the fast tier
	// does: as one step over every package the sweep ran about 10 minutes
	// on a quiet host, and under the batch-9 gate's load it passed the
	// 15 minute testTimeout (b9-fix-gate). Only where the sweep can run
	// (sweepSupported).
	if sweepSupported() {
		for _, pkg := range packages {
			dir := strings.TrimPrefix(pkg, modulePath(root)+"/")
			// Only a package with tests is a test package of the sweep.
			if tests, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*_test.go")); err != nil || len(tests) == 0 {
				continue
			}
			sweep := sweepStep(dir, sweepWeight(durations, pkg, pkgDir(pkg), sweepCosts[dir]))
			sweep.Name = "closure sweep ./" + dir
			sweep.Needs = []string{"go test build"}
			add(sweep)
		}
	}
	// Without a VCS stamp the binary depends only on its sources, so a commit
	// that changes none of them reuses the link instead of relinking for a
	// new revision. The gate's bin/ergo therefore declares no vcs.revision in
	// its producer identity, while its artifact digest still identifies the
	// executing bytes.
	// It writes bin/ (Step.Writes): no closure sweep runs beside it, and
	// no key holds what it writes there (gateOutputs).
	add(buildCLI(root))
	examplesRun, err := examplesStep(root)
	if err != nil {
		return nil, err
	}
	add(examplesRun)
	add(examplesFullTierStep(examplesRun))
	// scripts/build-ergo.sh also builds bin/ergo-self with the fresh bin/ergo.
	// Declared after examples (default), whose order test pins it right after
	// build bin/ergo.
	add(buildSelf())
	// The rules of the tracked tree whose subject is no Go source
	// (compiler/hygiene): the self-hosted CLI judges them, beside residue
	// rules, which keeps the rules of the Go sources.
	add(&Step{Name: "hygiene rules", Needs: []string{buildSelfStep}, Argv: hygieneScript.command(), Class: classFast})
	add(downstreamStep())
	add(&Step{Name: "model baton", Needs: []string{buildCLIStep}, Argv: []string{"./bin/ergo", "test", "models/baton"}, Class: classHeavy})

	examples, err := authoredExamples(root)
	if err != nil {
		return nil, err
	}
	add(&Step{Name: "ergo fmt --check", Needs: []string{buildCLIStep}, Argv: append([]string{"./bin/ergo", "fmt", "--check"}, examples...), Class: classFast})
	for _, step := range generatedSteps() {
		add(step)
	}

	// The site's snippets (site/snippets): every checked snippet checks
	// and is formatted, every planned one fails exactly as its markers say
	// and has its manifest row, every mark and tokens file holds against
	// its snippet, every shown number against its receipt. A checkout with
	// no site/ has none.
	if info, err := os.Stat(filepath.Join(root, "site", "cmd", "snippets")); err == nil && info.IsDir() {
		add(&Step{Name: "site snippets", Needs: []string{buildCLIStep}, Argv: []string{"./bin/ergo", "run", "./site/cmd/snippets", "-ergo", "./bin/ergo"}, Class: classFast})
	}

	// The design models (models/<name>, wf10 X3): ergo test decides each
	// model's laws by a search of its scope. A design law refuted, or a
	// mutant machine whose law Breaks is not, fails the step. The search
	// builds and runs a test binary, so the step is heavy.
	models, err := designModels(root)
	if err != nil {
		return nil, err
	}
	for _, model := range models {
		argv := append([]string{"./bin/ergo", "test", model}, modelFlags[model]...)
		add(&Step{Name: "ergo test " + model, Needs: []string{buildCLIStep}, Argv: argv, Class: classHeavy, MemoryHeavy: true})
	}

	if step := compilerErgoTests(root); step != nil {
		add(step)
	}
	if step := stdLawsInPlace(root); step != nil {
		add(step)
	}

	return steps, nil
}

// modelFlags are the ergo test flags of a model step beyond the defaults
// (wf10 X4, X1b). models/runner: Design2's whole graph is just over
// 1,000,000 states, ergo test's default budget. Its Design3, the design
// with 3 senders, is left out (--skip-law): its search stops at any budget
// the gate can pay, "not proved", and it refutes no mutant that Design2's
// scope does not (every mutant and witness machine has 2 senders). It is
// opt-in: ergo test models/runner --law Design3.Safe --states N.
var modelFlags = map[string][]string{
	"models/runner": {"--states", "1200000", "--skip-law", "Design3.Safe"},
}

// designModels are the folders of models/, each one design model: a
// package of .ergo files whose laws are its checks. A checkout with no
// models/ has none.
func designModels(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "models"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var models []string
	for _, e := range entries {
		if e.IsDir() {
			models = append(models, "models/"+e.Name())
		}
	}
	return models, nil
}

// compilerErgoTests is the step that runs the Ergo tests of the compiler's
// own Ergo packages (compiler/...) at check time, as ergo check runs them,
// with no Go build (scripts/ergotests, ST-0): no Go bridge test brings
// them into the gate. A test that skips fails it. A checkout with no
// compiler/ has none.
func compilerErgoTests(root string) *Step {
	if info, err := os.Stat(filepath.Join(root, "compiler")); err != nil || !info.IsDir() {
		return nil
	}
	return &Step{Name: "ergo tests compiler/...", Argv: []string{"go", "run", "./scripts/ergotests", "./compiler/..."}, Class: classHeavy}
}

// stdLawsInPlace is the step that runs every std package's laws and tests
// on its own source, in-package, and holds that each std law no Go test
// runs passed there or is listed as red (scripts/ergotests -std,
// NATIVE-LAWS). Before it, no gate step ran a std law that has no Go
// runner. About two minutes and 0.7 GB (2026-11-22), so the full tier
// only. A checkout without the std sources has none.
func stdLawsInPlace(root string) *Step {
	if _, err := os.Stat(filepath.Join(root, "std")); err != nil {
		return nil
	}
	return &Step{Name: "std laws in place", Argv: []string{"go", "run", "./scripts/ergotests", "-std"}, Class: classHeavy}
}

// stagedBuild returns a command that builds a package's executable to a
// staging file beside the gate's cache and renames it onto out only when its
// bytes differ. go build touches its output even when it relinks nothing,
// and Go's test cache keys a test that listed a directory on every entry's
// modification time, so rewriting an unchanged bin/ergo would rerun every test
// that lists bin/. Without a cache directory it builds in place. The script
// is stagedBuildScript, a reviewed script (reviewed.go).
func stagedBuild(root, out, pkg string) []string {
	cache := cacheDirectory()
	if cache == "" {
		return []string{"go", "build", "-buildvcs=false", "-o", out, pkg}
	}
	sum := sha256.Sum256([]byte(root))
	staging := filepath.Join(cache, "build", hex.EncodeToString(sum[:8]), filepath.Base(out))
	// The script's $0 names it, not a shell.
	return stagedBuildScript.command("stagedbuild", staging, out, pkg)
}

// generatedStep and generatedFreshStep check every checked-in generated
// file against a fresh regeneration (docs/spec/build.md, Generators;
// MONOREPO WT2a): ergo.work's gen lines and each member's ergo gen
// packages, in the order their inputs give. In every tier the step takes
// the task store's hits, so a lane whose edit reaches no generator's input
// pays a lookup (about 0.4 G instructions, all hits), and a stale file
// fails naming it. The full and merge tiers also run it with --fresh,
// which trusts no hit (a landing never rests on vouched reads). Neither
// has Inputs: ergo task is its own cache. They write only the --check
// copy, under .git. TestLinkedGoIsFresh and TestStdSnapshotIsCurrent run
// beside them until the step has been green on three landings.
const (
	generatedStep      = "generated files (ergo task gen --check)"
	generatedFreshStep = "generated files, fresh (ergo task gen --check --fresh)"
)

// generatedSteps are the steps generatedStep and generatedFreshStep.
func generatedSteps() []*Step {
	return []*Step{
		{Name: generatedStep, Needs: []string{buildSelfStep}, Argv: []string{"./bin/ergo-self", "task", "gen", "--check"}, Class: classFast},
		{Name: generatedFreshStep, Needs: []string{buildSelfStep}, Argv: []string{"./bin/ergo-self", "task", "gen", "--check", "--fresh"}, Class: classHeavy},
	}
}

// effectMappingStep checks the Effect behavior mapping and its evidence
// tests. The check reads the mapping, the evidence files it names and Git's
// index: an evidence file must be tracked. No digest of declared paths sees
// the index, so the step has no receipt of its own and runs on every
// whole-gate miss. A whole-gate record keys the index, so the step still
// replays inside one. It needs the foldkit step, whose run writes the same
// .ergo-run/conformance.bin.
func effectMappingStep() *Step {
	return &Step{Name: "effect conformance mapping", Needs: []string{foldkitStep}, Argv: []string{"./bin/ergo-self", "run", "./compiler/cmd/conformance", "check"}, Writes: ergoRunOutputs, Class: classFast}
}

// foldkitStep names the check of the committed Foldkit snapshot.
const foldkitStep = "foldkit corpus self-check"

// ergoRunOutputs is where ergo run writes the program it starts.
var ergoRunOutputs = []string{".ergo-run/"}

// ergoRunInputs keys a step that runs compiler/cmd/<name> with
// bin/ergo-self: the command, the package of the same name it runs (both
// import std besides, which bin/ergo-self holds), the module file, the
// binary, the data paths and Go, which ergo run builds the program with.
func ergoRunInputs(name string, data ...string) *Inputs {
	return &Inputs{
		Paths: append([]string{"compiler/cmd/" + name + "/", "compiler/" + name + "/", "compiler/ergo.mod"}, data...),
		Tools: []string{"go"},
		Built: []string{"bin/ergo-self"},
	}
}

// provenanceAnalyzer returns a command that runs the provenance analyzer's own
// controls, then the analyzer on the checker. tools/provenance is its own
// module, so the main module keeps no dependency on golang.org/x/tools and
// ./... never reaches it. The analyzer binary goes beside the gate's cache, or
// to a temporary directory without one.
//
// The controls run with -count=1, so Go's test cache never replays them. They
// read main-module sources (the checker's syntax), in their own process and
// through analysistest, and Go rechecks a cached result only against files
// inside the package's own module: a field removed from a main-module source
// would replay a stale pass (gate-testcache-gap accept-base.log). The
// observation of the main module's tests (internal/testinputs) does not reach
// another module. The gate's uncached default (stepEnvironment) gives them
// -count=1 too; the flag in the script keeps them uncached if the default
// changes. Go's build cache still skips an unchanged
// build. The script is provenanceScript, a reviewed script (reviewed.go).
func provenanceAnalyzer(root string) []string {
	binary := ""
	// go build -C resolves -o in tools/provenance, so the path is absolute;
	// like stagedBuild, each checkout gets its own.
	if cache, err := filepath.Abs(cacheDirectory()); cacheDirectory() != "" && err == nil {
		sum := sha256.Sum256([]byte(root))
		binary = filepath.Join(cache, "build", hex.EncodeToString(sum[:8]), "provenance")
	}
	return provenanceScript.command("provenance", binary, provenanceManifest)
}

// vetInputs are go vet's: the content of the files the go command and its
// analyzers read (Go and assembly sources, go.mod and go.sum, which pin
// the module cache's dependencies), the name of every other file, and Go
// (its version and settings). Go's own vet cache keys a package on its
// dependencies' build IDs, and a package's build ID holds the files it
// embeds, so an edit of one std .ergo file vets every package that
// imports std again: 38–41 CPU-s of the fast tier's std edit at 4 CPUs
// (gate-speed GS21). No analyzer reads an embedded file's content; the
// embed patterns match by name, which Listed keys.
func vetInputs() *Inputs {
	return &Inputs{
		Bases:  []string{"*.go", "*.s", "go.mod", "go.sum", "go.work"},
		Listed: true,
		Tools:  []string{"go"},
		Env:    []string{"GOFLAGS", "GOEXPERIMENT"},
	}
}

// wayfinderSnapshotInputs keys the check that the committed Wayfinder snapshot
// is a structurally valid map: the snapshot and the command. The check never
// reads GitHub, so a stale snapshot passes.
func wayfinderSnapshotInputs() *Inputs {
	return ergoRunInputs("wayfinder", "docs/wayfinder/snapshot.json")
}

// examplesStep runs the example programs of the default tag against their
// recorded cases (scripts/examples). The runner walks examples/ on disk, so
// the folder is installed: a file Git ignores there can change its result,
// and no step writes under it. It runs the bin/ergo its Need wrote, which
// holds no VCS stamp and embeds the runtime that ergo build emits, so that
// file's digest stands for the compiler. go builds the runner and, through
// ergo, the programs; sh runs setup.sh and record.sh. The runner's own Go
// inputs are its closure as go list -deps lists it (examplesRunnerInputs):
// a runner that links the checker (batch 9 D3) keys on the checker's
// sources too, so a checker edit cannot replay a stale pass.
func examplesStep(root string) (*Step, error) {
	paths, exclude, err := runnerInputs(root, examplesRunner)
	if err != nil {
		return nil, err
	}
	var env []string
	if dir := cacheDirectory(); dir != "" {
		env = []string{examplesCacheVariable + "=" + filepath.Join(dir, "examples")}
	}
	return &Step{
		Name:   examplesStepName,
		Class:  classFast,
		Weight: examplesWeight,
		Needs:  []string{"build bin/ergo"},
		Argv:   []string{"go", "run", examplesRunner},
		Env:    env,
		Inputs: &Inputs{
			Paths:     append([]string{"scripts/examples/", "go.mod"}, paths...),
			Exclude:   append([]string{"scripts/examples/*_test.go", "scripts/examples/testdata/"}, exclude...),
			Tools:     []string{"go", "sh"},
			Installed: []string{"examples", "modules"},
			Built:     []string{"bin/ergo"},
		},
	}, nil
}

// examplesCacheVariable names the examples runner's verdict cache
// (scripts/examples, cache.go). The step keeps it in the gate's cache
// directory: a program whose inputs (its folder, bin/ergo, the runner, Go,
// the environment) are unchanged replays its recorded pass instead of
// building and testing again (gate-speed GS1). In the merge tier's sandbox
// the gate cache is an empty scratch directory, so every program runs.
const examplesCacheVariable = "ERGO_EXAMPLES_CACHE"

// examplesStepName names the examples step in both tiers; the fast tier
// narrows its programs (fastExamples).
const examplesStepName = "examples (default)"

// examplesWeight and fastExamplesWeight are the examples step's expected
// seconds when every program builds again (a compiler edit) at the gate's
// 2-CPU share: 434 s for the 51 default programs and 134 s for the fast
// tier's 16 (gate-speed GS1 and GS3 receipts). The step runs no recorded
// tests, so without them it weighed unrecordedWeight and started at 101 s
// of the batch-18 fast tier, behind steps of seconds. A host's own record
// (stepTimesFile) replaces them after one run.
const (
	examplesWeight     = 434.0
	fastExamplesWeight = 134.0
)

// examplesFullTierStep runs the module package folders the examples step
// leaves out: those each module's full-tier file names (laws run against
// the host in every case), in the full and merge tiers only. Its inputs
// are the examples step's. Its -timeout is the runner's hang guard, not a
// bound: such a package prints nothing until its laws end (git/checkout
// took 27 s at load 52, over the default 30 s's margin).
func examplesFullTierStep(examples *Step) *Step {
	inputs := *examples.Inputs
	return &Step{
		Name:   "examples (full tier)",
		Class:  classHeavy,
		Needs:  slices.Clone(examples.Needs),
		Argv:   []string{"go", "run", examplesRunner, "-full-tier", "-timeout", "10m"},
		Inputs: &inputs,
	}
}

// downstreamRunner is the Ergo package the downstream step runs
// (compiler/cmd/downstream over compiler/downstream's Run).
const downstreamRunner = "./compiler/cmd/downstream"

// downstreamStep is the downstream check (docs/tooling.md, Downstream
// check): each commit downstream/pins names, from the cache the
// integrator's `bin/ergo run ./compiler/cmd/downstream fetch` fills,
// checked, tested, built and its cases run with bin/ergo. Full tier only:
// the fast tier cannot promise the cache and stays offline. Its key holds
// the pins and the moved paths (zero pins pass only while none moved), the
// runner's Ergo packages and bin/ergo's bytes (which embed std and pin the
// Go release bin/ergo builds with); the cache is not keyed, as each entry
// is the pinned commit's tree.
func downstreamStep() *Step {
	return &Step{
		Name:  "downstream",
		Class: classHeavy,
		Needs: []string{buildCLIStep},
		Argv:  []string{"./bin/ergo", "run", downstreamRunner},
		Inputs: &Inputs{
			Paths:   []string{"compiler/cmd/downstream/", "compiler/downstream/", "compiler/ergo.mod", "downstream/"},
			Exclude: []string{"compiler/downstream/testdata/"},
			Built:   []string{"bin/ergo"},
		},
	}
}

// examplesRunner is the package the examples step runs.
const examplesRunner = "./scripts/examples"

// runnerInputs are the Go files of the module that a runner (the
// examples runner) links besides its own directory:
// for each package of the module in `go list -deps` of the runner, its
// non-test Go files and the files it embeds, as Inputs patterns. A
// checkout with no runner directory (a test fixture module) has nothing to
// list: the step's own paths key it, and the step, if it runs there, fails.
func runnerInputs(root, runner string) (paths, exclude []string, err error) {
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(runner, "./")))); os.IsNotExist(err) {
		return nil, nil, nil
	}
	command := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.Dir}}\t{{join .EmbedFiles \"\\t\"}}{{end}}", runner)
	command.Dir = root
	command.Env = stepEnvironment()
	output, err := listOutput(command)
	if err != nil {
		return nil, nil, fmt.Errorf("go list -deps %s: %w", runner, err)
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, nil, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Split(line, "\t")
		if fields[0] == "" {
			continue
		}
		dir := fields[0]
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		rel, err := filepath.Rel(resolved, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			// Outside the module: go.mod and the go fingerprint key it.
			continue
		}
		rel = filepath.ToSlash(rel)
		if rel == strings.TrimPrefix(runner, "./") {
			continue
		}
		paths = append(paths, rel+"/*.go")
		exclude = append(exclude, rel+"/*_test.go")
		for _, embedded := range fields[1:] {
			if embedded != "" {
				paths = append(paths, rel+"/"+embedded)
			}
		}
	}
	return paths, exclude, nil
}

func goPackages(root string) ([]string, error) {
	command := exec.Command("go", "list", "./...")
	command.Dir = root
	output, err := listOutput(command)
	if err != nil {
		return nil, fmt.Errorf("go list ./...: %w", err)
	}
	return strings.Fields(string(output)), nil
}

func modulePath(root string) string {
	content, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(content), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

func shortPackage(root, pkg string) string {
	return "./" + strings.TrimPrefix(pkg, modulePath(root)+"/")
}

func readDurations(root string) (map[string]map[string]float64, error) {
	content, err := os.ReadFile(filepath.Join(root, durationsFile))
	if os.IsNotExist(err) {
		return map[string]map[string]float64{}, nil
	}
	if err != nil {
		return nil, err
	}
	var durations map[string]map[string]float64
	if err := json.Unmarshal(content, &durations); err != nil {
		return nil, fmt.Errorf("%s: %w", durationsFile, err)
	}
	return durations, nil
}

func authoredExamples(root string) ([]string, error) {
	const list = "scripts/authored_examples.txt"
	content, err := os.ReadFile(filepath.Join(root, list))
	if err != nil {
		return nil, err
	}
	var examples []string
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for scanner.Scan() {
		example := scanner.Text()
		if example == "" {
			return nil, fmt.Errorf("empty authored example entry in %s", list)
		}
		if info, err := os.Stat(filepath.Join(root, example)); err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("missing authored example: %s", example)
		}
		examples = append(examples, example)
	}
	if len(examples) == 0 {
		return nil, fmt.Errorf("authored example selection is empty: %s", list)
	}
	return examples, nil
}

// shardWeights are the recorded seconds of each shard that shardArgs and
// fastShardArgs make of groups, in their order: they skip an empty group
// before the last, and the last shard runs the last group.
func shardWeights(groups [][]string, measured map[string]float64) []float64 {
	var weights []float64
	for i, group := range groups {
		if len(group) == 0 && i < len(groups)-1 {
			continue
		}
		weights = append(weights, recordedSeconds(group, measured))
	}
	return weights
}

// recordedSeconds is the recorded time of the tests names, or, when their
// package has no row (measured is nil), their counted weight
// (countedSeconds). A recorded total under minRecordedWeight counts as it,
// so a package of quick tests is not taken for one with no record.
func recordedSeconds(names []string, measured map[string]float64) float64 {
	if measured == nil {
		return countedSeconds(names)
	}
	total := 0.0
	for _, name := range names {
		total += measured[name]
	}
	return max(total, minRecordedWeight)
}

// minRecordedWeight is the least weight of a recorded step: the resolution
// of durations.json (writeDurations rounds to a hundredth of a second).
const minRecordedWeight = 0.01

// countedSeconds is the weight of tests that durations.json has no row for:
// unrecordedTestSeconds for each, from the names the source declares. A new
// package weighs by its count of tests, so it needs no measured row before
// the gate can order it; its rows only sharpen the order (-record-durations).
func countedSeconds(names []string) float64 {
	return float64(len(names)) * unrecordedTestSeconds
}

// unrecordedTestSeconds is the expected seconds of one test with no row:
// the mean of the recorded tests (2734 rows, 2.06 s, 2026-11-22). The
// median is 0.06 s, but a step's weight is a sum, and the mean is what a
// sum of unknown tests expects.
const unrecordedTestSeconds = 2.0

// staleDurationRows are the rows of durations.json that name no test
// package of the module (packages, import paths): a package that was
// moved or deleted, or a row written by hand under another key. Such a row
// weighs nothing the gate runs, so it fails the gate instead of drifting.
func staleDurationRows(durations map[string]map[string]float64, packages []string) []string {
	var stale []string
	for pkg := range durations {
		if !slices.Contains(packages, pkg) {
			stale = append(stale, pkg)
		}
	}
	slices.Sort(stale)
	return stale
}

// sweepWeightFactor is a closure sweep's expected time over its package's
// recorded test time (Step.Weight): the sweep runs every test observed,
// with a cold GOCACHE per run. internal/stage0/lower recorded 368 s and its
// sweep took 1472 CPU-s in the batch-10 merge tier (try9), a factor of 4.
const sweepWeightFactor = 4

// sweepWeight is the expected seconds of the closure sweep of the package
// importPath, whose directory is dir (packageSeconds). A host package's sweep weighs 0 too: the sweep does not run its tests
// (internal/closure's unsweepable: they start bwrap), so their recorded
// time, hundreds of seconds for scripts/gate, does not predict the step. A
// package whose sweep was recorded (sweepCostFile) weighs at least what it
// took (GS23).
func sweepWeight(durations map[string]map[string]float64, importPath, dir string, recorded sweepCost) float64 {
	for _, host := range hostTestPackages {
		if strings.HasSuffix(importPath, "/"+host) {
			return 0
		}
	}
	return max(sweepWeightFactor*packageSeconds(durations[importPath], dir), recorded.Sweep)
}

// packageSeconds is the recorded time of every test of a package's rows
// (recordedSeconds), or, with no rows, the counted weight of the tests its
// directory dir declares (countedSeconds; none when dir is "" or unread,
// which the slot pool reads as unrecordedWeight).
func packageSeconds(measured map[string]float64, dir string) float64 {
	if measured == nil {
		if dir == "" {
			return 0
		}
		names, err := testNames(dir)
		if err != nil {
			return 0
		}
		return countedSeconds(names)
	}
	return recordedSeconds(slices.Collect(maps.Keys(measured)), measured)
}

// slowPackages are sharded by the gate over their recorded durations.
// The checker and the lowering have run their tests in one process, one at
// a time: 294 s and 509 s serial at a CPU budget of 4 (gate-fast plan, run
// wf10, section 1.1, measured). Their shards are processes, so they need no
// t.Parallel audit; each shard is a step with its own TMPDIR (stepTempDir).
// The shard count is the measured work over shardTargetSeconds, at most the
// CPU budget. The IR tests (internal/experimental/irspike) run in the full
// tier with ergo's patched compile since IRT0b; their agreement and text
// checks are split by example target (1046 s and 1261 s whole at
// GOMAXPROCS=1), so the shards spread them and no step's timeout holds
// them all.
var slowPackages = []string{"./cmd/ergo", "./internal/experimental/irspike", "./internal/stage0/check", "./internal/stage0/lower"}

// testedPackages are the module's packages that have tests, as "./dir".
func testedPackages(root string) ([]string, error) {
	command := exec.Command("go", "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}", "./...")
	command.Dir = root
	output, err := listOutput(command)
	if err != nil {
		return nil, fmt.Errorf("go list ./...: %w", err)
	}
	var packages []string
	for _, pkg := range strings.Fields(string(output)) {
		packages = append(packages, shortPackage(root, pkg))
	}
	return packages, nil
}

// writeDurations measures each package's tests serially (as a single
// process runs them), each under the memory budget of limit, and rewrites
// their rows of the durations file, keeping the rows of the packages it
// did not measure. The sharded packages (slowPackages) balance their
// shards by these rows; every package's rows decide its large tests (the
// size rule, sizeCutoff).
func writeDurations(root string, limit limiter, packages []string) error {
	durations, err := readDurations(root)
	if err != nil {
		return err
	}
	module := modulePath(root)
	for _, pkg := range packages {
		name := "go test -json " + pkg
		command := exec.Command("go", "test", "-count=1", "-json", testTimeout, pkg)
		command.Env = stepEnvironment()
		command.Dir = root
		var stdout bytes.Buffer
		command.Stdout = &stdout
		command.Stderr = os.Stderr
		used, err := runBudgeted(limit, name, command)
		if used.verdict != "" {
			return fmt.Errorf("%s: %s", name, used.verdict)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		measured, err := testWallSeconds(&stdout)
		if err != nil {
			return err
		}
		importPath := module + "/" + strings.TrimPrefix(pkg, "./")
		durations[importPath] = measured[importPath]
	}
	data, err := json.MarshalIndent(durations, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, durationsFile), append(data, '\n'), 0644)
}
