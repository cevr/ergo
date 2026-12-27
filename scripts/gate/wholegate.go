package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cevr/ergo/internal/testinputs/testenv"
	"github.com/cevr/ergo/scripts/gate/replay"
)

// The whole-gate key (package replay) covers every input of every step:
// the gate executable, the checkout (HEAD, the index and every path under
// the root), the environment a step can read, the gate's settings and the
// host fingerprint. Package replay composes it; this file collects the facts
// that need programs or the host: Git's view of the checkout, the tool
// fingerprints of the declared host programs, and the host facts.

// hostPrograms are the declared host programs: every program a step starts
// (argv[0], and the programs its shell script names), every program this
// package's code and tests start, and the C compilers go build runs for
// cgo. The whole-gate key fingerprints each one (toolVersion), so a change
// to any of them, or one removed from PATH, changes the key. A program a
// step or test starts that is not here fails TestHostProgramsDeclared.
var hostPrograms = []string{
	// The toolchain, and the gofmt PATH finds, which may be another file
	// than the toolchain's.
	"go", "gofmt", "gcc", "clang",
	// Steps' programs and their scripts'.
	"git", "sh", "cmp", "mv", "mkdir", "dirname", "mktemp", "grep",
	// The gate's own: the systemd scope, the RSS watch, darwin's memory size.
	"systemd-run", "systemctl", "ps", "true", "sysctl",
	// The merge tier's sandbox: bubblewrap, the namespace holder, and the
	// nsenter every step of the uncached run starts through.
	"bwrap", "nsenter", "cat",
	// The host tests' and their scripts' (cpus_linux_test.go runs env -u GOMAXPROCS).
	"env", "nohup", "head", "python3", "seq", "setsid", "sleep", "ls", "chmod",
	// scripts/gate.sh's, which TestGateScriptExecsTheGate runs.
	"cksum", "cut",
}

// readPhysicalMemory reads the host's physical memory in bytes, or 0 when
// it cannot. The host fingerprint calls it at every collection; a test
// replaces it to inject an unknown or a changing size.
var readPhysicalMemory = totalMemory

// hostFacts are the host fingerprint, with the installation roots the tool
// fingerprints cover (where a link may lead and stay keyed), and the facts
// the gate could not read.
type hostFacts struct {
	facts    []replay.Fact
	roots    []string
	problems []string
}

// collectHost reads the host fingerprint. mechanism is the memory mechanism
// this gate runs under, or would run under (mechanismFact).
func (g *gate) collectHost(mechanism string) hostFacts {
	var h hostFacts
	var mu sync.Mutex
	add := func(name, value string) {
		mu.Lock()
		h.facts = append(h.facts, replay.Fact{Name: name, Value: value})
		mu.Unlock()
	}
	problem := func(format string, args ...any) {
		mu.Lock()
		h.problems = append(h.problems, fmt.Sprintf(format, args...))
		mu.Unlock()
	}
	// A fresh fingerprint cache: nothing is remembered from the run's start.
	fresh := &gate{root: g.root, cacheDir: g.cacheDir}
	programs := hostPrograms
	if g.programs != nil {
		programs = g.programs
	}
	var wg sync.WaitGroup
	for _, program := range programs {
		wg.Go(func() {
			value := fresh.toolVersion(program)
			if reason, ok := strings.CutPrefix(value, "unlocated\x00"); ok {
				reason, _, _ = strings.Cut(reason, "\x00")
				problem("program %s cannot be fingerprinted: %s", program, reason)
				value = "unlocated"
			} else if _, after, ok := strings.Cut(value, "\x00unlocated\x00"); ok {
				reason, _, _ := strings.Cut(after, "\x00")
				problem("program %s cannot be fingerprinted: %s", program, reason)
				value = "unlocated"
			}
			add("program "+program, value)
		})
	}
	add("goos", runtime.GOOS)
	add("goarch", runtime.GOARCH)
	add("cpus", strconv.Itoa(runtime.NumCPU()))
	// The CPU budget sets the shards, the steps that run at once, every
	// step's GOMAXPROCS and the host step's -parallel, so another budget
	// can change a verdict (a timing-dependent test, a shard's selection).
	if cpus, err := currentCPUs(); err != nil {
		problem("the CPU budget: %v", err)
	} else {
		add("cpu budget", strconv.Itoa(cpus))
	}
	// Read afresh at each collection, so the end key sees a change; an
	// unknown size is never a value that matches (spec Do 2).
	if total := readPhysicalMemory(); total > 0 {
		add("physical memory", strconv.FormatInt(total, 10))
	} else {
		problem("the physical memory cannot be read")
		add("physical memory", "unknown")
	}
	add("memory mechanism", mechanism)
	if budget, err := currentBudget(); err != nil {
		problem("the memory budget: %v", err)
	} else {
		add("memory budget", fmt.Sprintf("%d %d %d", budget.step, budget.gate, budget.host))
	}
	if mechanism == mechanismScope {
		bound, err := sliceProperty()
		if err != nil {
			problem("the bound of the gates' slice cannot be read: %v", err)
		}
		add("slice bound", bound)
	}
	if release, version, err := kernelFacts(); err != nil {
		problem("the kernel cannot be read: %v", err)
	} else {
		add("kernel release", release)
		add("kernel version", version)
	}
	cgroups, problems := cgroupFacts()
	for _, fact := range cgroups {
		add(fact[0], fact[1])
	}
	for _, p := range problems {
		problem("%s", p)
	}
	for _, place := range fileSystemPlaces(g.root, g.cacheDir) {
		kind, err := fileSystemType(place[1])
		if err != nil {
			problem("the file system of %s (%s) cannot be read: %v", place[0], place[1], err)
		}
		add("file system of "+place[0], place[1]+" "+kind)
	}
	add("user id", strconv.Itoa(os.Getuid()))
	if limit, err := openFileLimit(); err != nil {
		problem("RLIMIT_NOFILE cannot be read: %v", err)
	} else {
		add("RLIMIT_NOFILE", limit)
	}
	wg.Wait()
	h.roots = fresh.installationRoots()
	return h
}

// fileSystemPlaces are the directories whose file system a step's verdict
// can depend on: the checkout, the temporary directory (each step's TMPDIR
// is below it), GOTMPDIR, GOCACHE, the gate cache and its output spools.
func fileSystemPlaces(root, cache string) [][2]string {
	places := [][2]string{{"the checkout", root}, {"the temporary directory", os.TempDir()}}
	if dir := os.Getenv("GOTMPDIR"); dir != "" {
		places = append(places, [2]string{"GOTMPDIR", dir})
	}
	goCache := os.Getenv("GOCACHE")
	if goCache == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			goCache = filepath.Join(dir, "go-build")
		}
	}
	if goCache != "" && goCache != "off" {
		places = append(places, [2]string{"GOCACHE", goCache})
	}
	spools := filepath.Join(os.TempDir(), "ergo-gate", "output")
	if cache != "" {
		places = append(places, [2]string{"the gate cache", cache})
		spools = filepath.Join(cache, "output")
	}
	return append(places, [2]string{"the output spools", spools})
}

// checkoutFacts are Git's view of the checkout: HEAD, the index entries and
// the class of every path.
type checkoutFacts struct {
	head     string
	index    []string
	classify replay.Classifier
}

// collectCheckout asks Git for HEAD, the index (mode, blob id, stage and
// path of every entry) and the untracked files. A path the index names is
// tracked; one Git lists as untracked, or below an untracked directory it
// lists whole (an embedded repository), is untracked; every other path is
// ignored.
func (g *gate) collectCheckout() (checkoutFacts, error) {
	var head, index, others []byte
	var headErr, indexErr, othersErr error
	var wg sync.WaitGroup
	wg.Go(func() { head, headErr = g.git("rev-parse", "HEAD") })
	wg.Go(func() { index, indexErr = g.git("ls-files", "-s", "-z") })
	wg.Go(func() { others, othersErr = g.git("ls-files", "-z", "--others", "--exclude-standard") })
	wg.Wait()
	for _, err := range []error{headErr, indexErr, othersErr} {
		if err != nil {
			return checkoutFacts{}, err
		}
	}
	facts := checkoutFacts{head: strings.TrimSpace(string(head))}
	tracked := map[string]bool{}
	for _, entry := range strings.Split(string(index), "\x00") {
		if entry == "" {
			continue
		}
		facts.index = append(facts.index, entry)
		if _, name, ok := strings.Cut(entry, "\t"); ok {
			tracked[name] = true
		}
	}
	untracked := map[string]bool{}
	var untrackedDirs []string
	for _, name := range strings.Split(string(others), "\x00") {
		switch {
		case name == "":
		case strings.HasSuffix(name, "/"):
			untrackedDirs = append(untrackedDirs, name)
		default:
			untracked[name] = true
		}
	}
	facts.classify = func(name string) replay.Class {
		switch {
		case tracked[name]:
			return replay.Tracked
		case untracked[name]:
			return replay.Untracked
		case slices.ContainsFunc(untrackedDirs, func(dir string) bool { return strings.HasPrefix(name, dir) }):
			return replay.Untracked
		}
		return replay.Ignored
	}
	return facts, nil
}

// collectionTime is the time of a collection, against which Walk finds
// recent stat-keyed paths. A test sets it ahead to step past RecentWindow
// without waiting.
var collectionTime = time.Now

// collectFacts collects every fact of the whole-gate key at this moment:
// the checkout and the host at once, then the links against the keyed
// roots the host fingerprint found.
func (g *gate) collectFacts(mechanism string) (*replay.Facts, error) {
	var host hostFacts
	var wg sync.WaitGroup
	wg.Go(func() { host = g.collectHost(mechanism) })
	facts, err := g.checkoutFacts(collectionTime())
	wg.Wait()
	if err != nil {
		return nil, err
	}
	facts.Host = host.facts
	facts.Unreplayable = append(facts.Unreplayable, host.problems...)
	links, err := replay.NewLinks(g.root, host.roots)
	if err != nil {
		return nil, err
	}
	facts.Unreplayable = append(facts.Unreplayable, links.FollowLinks(facts.Entries)...)
	return facts, nil
}

// checkoutFacts collects the facts of the checkout, the gate and the
// environment, without the host fingerprint and the links.
func (g *gate) checkoutFacts(now time.Time) (*replay.Facts, error) {
	checkout, err := g.collectCheckout()
	if err != nil {
		return nil, err
	}
	entries, recent, unreplayable, err := replay.Walk(g.root, checkout.classify, now)
	if err != nil {
		return nil, fmt.Errorf("walk the checkout: %w", err)
	}
	entries = slices.DeleteFunc(entries, func(e replay.Entry) bool { return gateOutput(e.Path, e.Class) })
	recent = slices.DeleteFunc(recent, func(p string) bool { return gateOutput(p, replay.Ignored) })
	executable, err := executableDigest()
	if err != nil {
		unreplayable = append(unreplayable, "the gate executable cannot be read: "+err.Error())
	}
	return &replay.Facts{
		Executable:   executable,
		Root:         g.root,
		Head:         checkout.head,
		Index:        checkout.index,
		Entries:      entries,
		Environment:  declaredEnvironment(),
		Settings:     gateSettings(g.cacheDir),
		Unreplayable: unreplayable,
		Recent:       recent,
	}, nil
}

// gateOutputs are the checkout directories the gate's own steps write:
// bin/, where "build bin/ergo" links the CLI from the sources, and
// .ergo-run/, where ergo run writes the program it starts. What is
// there is an output of the run, not an input: every step that runs
// bin/ergo needs that build and keys the file after it (Inputs.Built).
// So no key holds an ignored path there. Before, a gate started on a
// stale bin/ergo keyed it, its build rewrote it, and the end key differed:
// the whole gate and the package steps whose closure covers the checkout
// recorded nothing (batch-18 verify, "not recorded").
var gateOutputs = []string{"bin/", ".ergo-run/"}

// gateOutput reports a path of class class that is a gate output: a
// directory of gateOutputs or an ignored path under one. A tracked or
// untracked file there is a source, and stays keyed.
func gateOutput(p string, class replay.Class) bool {
	for _, dir := range gateOutputs {
		if p == strings.TrimSuffix(dir, "/") || strings.HasPrefix(p, dir) && (class == replay.Ignored || class == replay.NoClass) {
			return true
		}
	}
	return false
}

// rebuildOutputs runs, after a whole-gate replay, every step of steps that
// writes bin/ (Step.Writes), in root, and reports whether each passed. A
// step that writes only .ergo-run/ is a check whose pass the record holds.
// No key holds bin/ (gateOutputs), so a replay of a record may meet a
// bin/ergo from another tree; the build makes it this tree's again. It is "build bin/ergo", a go build the build cache serves, which
// renames its output only when the bytes differ (stagedBuild). A failed
// build fails the gate: the record replays, the checkout's binary is not
// the tree's.
func rebuildOutputs(root string, steps []*Step, out io.Writer) bool {
	ok := true
	for _, step := range steps {
		if !slices.Contains(step.Writes, "bin/") {
			continue
		}
		cmd := exec.Command(step.Argv[0], step.Argv[1:]...)
		cmd.Dir = root
		cmd.Env = stepEnvironment()
		for _, entry := range step.Env {
			name, value, _ := strings.Cut(entry, "=")
			cmd.Env = setEnvironmentVariable(cmd.Env, name, value)
		}
		ownProcessGroup(cmd)
		var output bytes.Buffer
		cmd.Stdout, cmd.Stderr = &output, &output
		start := time.Now()
		tracked, err := gateStop.track()
		if err == nil {
			if err = cmd.Start(); err == nil {
				tracked.arm(func() { killProcessGroup(cmd.Process.Pid) })
				err = cmd.Wait()
			}
			tracked.done()
		}
		if err != nil {
			fmt.Fprintf(out, "gate: %s after the replay: FAILED: %v\n%s", step.Name, err, output.Bytes())
			ok = false
			continue
		}
		fmt.Fprintf(out, "gate: %s after the replay: ok (%.1fs)\n", step.Name, time.Since(start).Seconds())
	}
	return ok
}

// executableDigest is the SHA-256 of the running gate executable.
func executableDigest() (string, error) {
	name, err := os.Executable()
	if err != nil {
		return "", err
	}
	file, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// declaredEnvironment is everything a step can read from its environment:
// each variable of testenv.Names as the caller gives it to steps, set or
// not (keyedEnvironment), but the tool digest. The gate never takes the tool
// digest from its caller: it derives it from these values and the tool
// fingerprints. The uncached default in GOFLAGS (stepEnvironment), a step's
// own variables (Env) and its TMPDIR follow from the gate's code and the
// checkout root. TestReceivedVariablesAreKeyed checks that every variable a
// step or a tool query receives is keyed here or derived.
func declaredEnvironment() []replay.Variable {
	environment := keyedEnvironment()
	var variables []replay.Variable
	for _, name := range testenv.Names {
		if name == testenv.ToolDigest {
			continue
		}
		value, set := environmentVariable(environment, name)
		variables = append(variables, replay.Variable{Name: name, Set: set, Value: value})
	}
	return variables
}

// gateSettings are the gate's own settings: every ERGO_GATE_* variable,
// XDG_CACHE_HOME and the cache directory.
func gateSettings(cacheDir string) []replay.Variable {
	var settings []replay.Variable
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "ERGO_GATE_") {
			settings = append(settings, replay.Variable{Name: name, Set: true, Value: value})
		}
	}
	value, set := os.LookupEnv("XDG_CACHE_HOME")
	settings = append(settings, replay.Variable{Name: "XDG_CACHE_HOME", Set: set, Value: value})
	return append(settings, replay.Variable{Name: "cache directory", Set: cacheDir != "", Value: cacheDir})
}

// mechanismScope is the mechanism fact of a gate in its systemd scope.
const mechanismScope = "systemd scope"

// mechanismFact is the memory mechanism a gate runs its steps under: a gate
// in its scope, or one whose probe found a scope would start (probed), runs
// in the systemd scope; any other, under the RSS watch, for its reason.
func mechanismFact(scope string, probed bool, reason string) string {
	switch {
	case scope != "" || probed:
		return mechanismScope
	case os.Getenv(mechanismVariable) != "":
		return "rss, forced by " + mechanismVariable
	}
	return "rss: " + reason
}

// cString reads a NUL-terminated C string.
func cString[T int8 | uint8](field []T) string {
	var b strings.Builder
	for _, c := range field {
		if c == 0 {
			break
		}
		b.WriteByte(byte(c))
	}
	return b.String()
}
