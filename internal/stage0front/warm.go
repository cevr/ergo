package stage0front

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/cevr/ergo/internal/schemata"
	"github.com/cevr/ergo/internal/stage"
	"github.com/cevr/ergo/internal/stage0/build"
	"github.com/cevr/ergo/internal/stage0/lawcache"
	"github.com/cevr/ergo/internal/toolchain"
)

// The warm answer (compile-speed plan CS2; docs/spec/build.md, Warm
// answer). A request (a command, its package folder, its options, the
// toolchain, the environment and the compiler) has a key; its manifest
// (build.Cache.WarmManifest) lists every input the request read: each file
// with the hash of its bytes, each folder with a digest of its listing (so
// a new file is seen), and each path it found missing or found as a folder.
// A later request with the same key reads and hashes every input once, in
// parallel, and compares: all equal, it answers from the store, with no
// parse, no check and no process. Any difference runs the normal path,
// which reads the bytes the check already read (Recorder) and writes a new
// manifest. The hash of the bytes is the only evidence: no modification
// time is read. The design model is models/warmstamp.
//
// Prior art: Zig's cache manifests (inputs with their hashes, per
// request; Zig also trusts a file's stat, which this does not); Bazel's
// action keys over input digests; Go's build cache, which answers a
// warm `go build` from action IDs but hashes every package of the graph to
// find them.

// WarmVariable set to "full" in the environment selects the reference
// path: no warm answer is read or written.
const WarmVariable = "ERGO_BUILD"

// WarmEnabled reports whether the warm answer is on (ERGO_BUILD is not
// "full").
func WarmEnabled() bool { return os.Getenv(WarmVariable) != "full" }

// warmSchema versions the key and the manifest.
const warmSchema = "ergo-warm-1"

// warmEnv classifies the GO*, CGO_* and ERGO_* variables the warm key
// knows. An answer variable (true) can change what a request answers, so
// the key holds its value; a location variable (false) only names where
// something is kept, or how a run is scheduled or reported, so the key
// leaves it out: a run of the budget wrappers (scripts/budget), which
// give each run its own GOTMPDIR, finds what the last one kept. A
// variable the table does not name is held, as an answer variable is, and
// `ergo version` lists it (WarmUnclassified) so that it gets classified.
// TestWarmEnvClassifiesTheScripts holds the table to every such variable
// the repository's scripts set.
var warmEnv = map[string]bool{
	// Answer: the target, the Go build and the checker's switches.
	"GOOS": true, "GOARCH": true, "GOEXPERIMENT": true, "GOFLAGS": true,
	"GOAMD64": true, "GOARM": true, "GOARM64": true, "GO386": true,
	"GOMIPS": true, "GOMIPS64": true, "GOPPC64": true, "GORISCV64": true, "GOWASM": true,
	"GOROOT": true, "GOTOOLCHAIN": true, "CGO_ENABLED": true,
	"CGO_CFLAGS": true, "CGO_CPPFLAGS": true, "CGO_CXXFLAGS": true, "CGO_LDFLAGS": true,
	"ERGO_GO": true, "ERGO_FALLBACK": true, schemata.SpecEnv: true, "ERGO_LAWCACHE": true, "ERGO_SHARED_FALLBACK": true,
	// ERGO_STD names the std source tree a check reads
	// (compiler/cmd/ergo/stdroot.Variable), so a run against another tree
	// is another answer.
	"ERGO_STD": true,
	// The land runner's check ratchet (scripts/land/land.sh: a batch that
	// changes what the ratchet reads writes it again): a run under it reads
	// a different agreement, so its value can change an answer.
	"ERGO_WRITE_RATCHET": true,
	// Location: caches, scratch, the store's own folder, reports and the
	// run budget's scheduling.
	"GOTMPDIR": false, "GOCACHE": false, "GOMODCACHE": false, "GOPATH": false, "GOENV": false,
	"GOTELEMETRY": false, "GOTELEMETRYDIR": false, "GOMAXPROCS": false, "GOMEMLIMIT": false,
	"ERGO_CACHE": false, StageReportVariable: false, WarmVariable: false, "ERGO_PARITY_LOG": false,
	"ERGO_BUDGET": false, "ERGO_BUDGET_SCRATCH": false, "ERGO_BUDGET_CLASS": false, "ERGO_BUDGET_LANE": false,
	"ERGO_BUDGET_GRANT": false, "ERGO_BUDGET_BIN": false, "ERGO_BUDGET_CRIT": false, "ERGO_BUDGET_QUIET": false, "ERGO_BUDGET_CEILING": false,
	"ERGO_GATE_CPUS": false, "ERGO_GATE_CACHE": false,
	// The gate's omit list (scripts/gate/omit.go; scripts/verify-runner/
	// coverage.sh reads it): the packages a full-tier run leaves out. It
	// says which steps a gate run schedules, not what a check answers.
	"ERGO_GATE_OMIT": false,
	// The route a lane builds on (scripts/lanework/lanework.sh, route-go.sh:
	// go or native). It chooses which tool a lane warms and builds with; a
	// check run by this CLI answers the same under either value.
	"ERGO_ROUTE": false,
	// The verify runners' own paths: the land runner's box and checkout
	// names, and the prebuilt CLIs a step runs (internal/selfhostcheck).
	"ERGO_VERIFY_BOX": false, "ERGO_TEST_CLI": false, "ERGO_TEST_SELF_CLI": false,
	// The verify runner's trim self test (scripts/verify-runner/self_test_trim.sh):
	// the directory a runner works under and the size cap at which trim
	// cleans its Go cache. Both say where a runner keeps and bounds its
	// files; neither changes what a check answers.
	"ERGO_VERIFY_HOME": false, "ERGO_VERIFY_GOCACHE_MAX_KB": false,
	// The verify runner's backlog and step scopes (scripts/verify-runner/
	// backlog.sh and run.sh; self_test_backlog.sh sets them): the systemd
	// scope name and memory bound of a backlog item, and the name prefix of
	// a step's scope. They name and bound where a runner works; none
	// changes what a check answers.
	"ERGO_BACKLOG_UNIT": false, "ERGO_BACKLOG_MEMORY_MAX": false, "ERGO_VERIFY_STEP_PREFIX": false,
	// The lander's default build line (scripts/land/land.sh): a shell
	// variable of the script that holds the command building the CLI, not
	// an environment input of a check.
	"ERGO_BUILD_DEFAULT": false,
	// The Go-free rows runner's own paths (scripts/gofree/rows.sh): the
	// prefix it installs into, a folder it adds to its PATH and the
	// checkout it runs in. No check reads them.
	"GOFREE_PREFIX": false, "GOFREE_BIN_EXTRA": false, "GOFREE_ROOT": false,
	// The memory bound's stand-ins for its self test (scripts/bound/bound.sh:
	// the cgroup root, the caller's cgroup file and the system's name) and
	// the lane tool's two checkouts (scripts/lanework/lanework.sh). They
	// say where a script looks; no check reads them.
	"ERGO_BOUND_CGROUP_ROOT": false, "ERGO_BOUND_PROC_CGROUP": false, "ERGO_BOUND_OS": false,
	"ERGO_WORK_SOURCE": false, "ERGO_MAIN_CHECKOUT": false,
	// The IR compiler's shared root (toolchain.IRCVariable): its entries'
	// keys hold every input of the compile, so where they are kept
	// changes no answer.
	toolchain.IRCVariable: false,
}

// warmEnvName is the name of an environment entry the warm key may hold:
// a GO*, CGO_* or ERGO_* variable; "" for any other.
func warmEnvName(kv string) string {
	name, _, _ := strings.Cut(kv, "=")
	if strings.HasPrefix(name, "GO") || strings.HasPrefix(name, "CGO_") || strings.HasPrefix(name, "ERGO_") {
		return name
	}
	return ""
}

// WarmUnclassified are the GO*, CGO_* and ERGO_* variables of the
// environment that warmEnv does not name, sorted: the warm key holds each
// one.
func WarmUnclassified() []string {
	var out []string
	for _, kv := range os.Environ() {
		if name := warmEnvName(kv); name != "" {
			if _, ok := warmEnv[name]; !ok {
				out = append(out, name)
			}
		}
	}
	slices.Sort(out)
	return out
}

// WarmKey is the key of a request: the parts the caller names (command,
// folder, options, toolchain), the compiler's identity, every GO*, CGO_*
// and ERGO_* variable of the environment that is not a location
// (warmEnv), and the Go experiments (goExperiments). It is "" when the
// compiler has no shared identity (a process-scoped one keys nothing
// another process may trust).
func WarmKey(parts ...string) string {
	compiler := preparedCompilerIdentity()
	if compiler == "" {
		var err error
		if compiler, err = compilerIdentity(); err != nil {
			return ""
		}
	}
	return warmKeyOf(compiler, parts, os.Environ(), goExperiments())
}

// warmKeyOf is WarmKey of its reads: the compiler's identity, the parts,
// the environment and the Go experiments (which choose a module's Go files,
// buildsFor, and may come from the go env file, which no variable holds).
// compiler/cachekey's WarmKey is its port (WarmKeyCoversTheAnswer).
func warmKeyOf(compiler string, parts, environ, experiments []string) string {
	if compiler == "" || strings.HasPrefix(compiler, "process:") {
		return ""
	}
	h := sha256.New()
	write := func(s string) { fmt.Fprintf(h, "%d:%s\x00", len(s), s) }
	write(warmSchema)
	write(compiler)
	write(fmt.Sprint(len(parts)))
	for _, p := range parts {
		write(p)
	}
	var env []string
	for _, kv := range environ {
		// An answer variable, or one warmEnv does not classify; never a
		// location (compiler/cachekey's WarmLocations is the same list).
		name := warmEnvName(kv)
		if answer, known := warmEnv[name]; name != "" && (answer || !known) {
			env = append(env, kv)
		}
	}
	slices.Sort(env)
	write(fmt.Sprint(len(env)))
	for _, kv := range env {
		write(kv)
	}
	write("experiments " + strings.Join(experiments, ","))
	return hex.EncodeToString(h.Sum(nil))
}

// Inputs are what a request read: each file's hash and size, each
// folder's listing digest, and the kind of each path it looked up
// ("missing", "dir", "file" or "other").
type Inputs struct {
	Files map[string]FileStamp `json:"files"`
	Dirs  map[string]string    `json:"dirs"`
	Stats map[string]string    `json:"stats"`
}

// FileStamp is a file's content: its SHA-256 and size.
type FileStamp struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// WarmAnswer is a request's stored answer: the executable's blob digest
// (build), the output it printed (check) or the test run's result (test).
type WarmAnswer struct {
	Executable string `json:"executable,omitempty"`
	Stdout     []byte `json:"stdout,omitempty"`
	// Test is a passing `ergo test` run's stored result (cmd/ergo,
	// testcache.go), replayed with no build and no run (compile-speed CS8).
	Test []byte `json:"test,omitempty"`
}

type warmManifest struct {
	Schema string     `json:"schema"`
	Key    string     `json:"key"`
	Inputs Inputs     `json:"inputs"`
	Answer WarmAnswer `json:"answer"`
}

// read is one file the warm check read: its bytes and their hash.
type read struct {
	data []byte
	sum  string
}

// Recorder is the file system of a request's normal path: the host's,
// recording every input it reads into the request's Inputs, and serving
// the bytes the warm check already read, so a file is read and hashed once
// per request. It implements FS. A read that fails other than by a missing
// path spoils the record: Record then writes nothing.
type Recorder struct {
	mu      sync.Mutex
	read    map[string]read
	inputs  Inputs
	spoiled bool
}

func newRecorder(prefill map[string]read) *Recorder {
	return &Recorder{read: prefill, inputs: Inputs{Files: map[string]FileStamp{}, Dirs: map[string]string{}, Stats: map[string]string{}}}
}

// ReadDir lists dir and records its listing.
func (r *Recorder) ReadDir(dir string) ([]fs.DirEntry, error) {
	entries, err := hostFS{}.ReadDir(dir)
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil:
		r.inputs.Dirs[dir] = listingDigest(entries)
	case errors.Is(err, fs.ErrNotExist):
		r.inputs.Stats[dir] = "missing"
	default:
		r.spoiled = true
	}
	return entries, err
}

// ReadFile reads a regular file once per request and records its hash.
func (r *Recorder) ReadFile(name string) ([]byte, error) {
	r.mu.Lock()
	p, ok := r.read[name]
	r.mu.Unlock()
	if !ok {
		data, err := hostFS{}.ReadFile(name)
		if err != nil {
			r.mu.Lock()
			if errors.Is(err, fs.ErrNotExist) {
				r.inputs.Stats[name] = "missing"
			} else {
				r.spoiled = true
			}
			r.mu.Unlock()
			return nil, err
		}
		p = read{data: data, sum: hashInput(data)}
	}
	r.mu.Lock()
	r.inputs.Files[name] = FileStamp{SHA256: p.sum, Size: int64(len(p.data))}
	r.mu.Unlock()
	return slices.Clone(p.data), nil
}

// Stat describes name and records its kind.
func (r *Recorder) Stat(name string) (fs.FileInfo, error) {
	info, err := hostFS{}.Stat(name)
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil:
		r.inputs.Stats[name] = kindOf(info)
	case errors.Is(err, fs.ErrNotExist):
		r.inputs.Stats[name] = "missing"
	default:
		r.spoiled = true
	}
	return info, err
}

// Lstat describes name without following a link and records its kind,
// marked "l" so the warm check looks it up the same way.
func (r *Recorder) Lstat(name string) (fs.FileInfo, error) {
	info, err := hostFS{}.Lstat(name)
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil:
		r.inputs.Stats[name] = "l" + kindOf(info)
	case errors.Is(err, fs.ErrNotExist):
		r.inputs.Stats[name] = "lmissing"
	default:
		r.spoiled = true
	}
	return info, err
}

// NewRecorder is a Recorder with nothing read yet.
func NewRecorder() *Recorder { return newRecorder(nil) }

// Inputs are what the request read so far; ok is false when a read
// spoiled the record.
func (r *Recorder) Inputs() (in Inputs, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Inputs{Files: maps.Clone(r.inputs.Files), Dirs: maps.Clone(r.inputs.Dirs), Stats: maps.Clone(r.inputs.Stats)}, !r.spoiled
}

// Fresh reports whether every input still has the bytes, listing and kind
// in holds, reading each file once.
func (in Inputs) Fresh() bool {
	for name, want := range in.Files {
		data, err := hostFS{}.ReadFile(name)
		if err != nil || int64(len(data)) != want.Size || hashInput(data) != want.SHA256 {
			return false
		}
	}
	return in.listingsFresh(hostListing)
}

// Record stores answer under key with the inputs the request read, each
// path inside root (the request's module folder) written relative to it
// (lawcache.Within), so the manifest serves every workspace of the same
// tree. An answer that names root is not stored when root is set: another
// workspace's hit would print this one's folder.
func (r *Recorder) Record(c build.Cache, key, root string, answer WarmAnswer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.spoiled || key == "" || answer.names(root) {
		return nil
	}
	data, err := json.Marshal(warmManifest{Schema: warmSchema, Key: key, Inputs: r.inputs.Within(root), Answer: answer})
	if err != nil {
		return err
	}
	return c.PutWarmManifest(key, data)
}

// names reports whether the answer's printed text holds root.
func (a WarmAnswer) names(root string) bool {
	return lawcache.Names(string(a.Stdout), root) || lawcache.Names(string(a.Test), root)
}

// Within is in with every path below root written relative to it
// (lawcache.Within), to be stored under a key that names no workspace.
func (in Inputs) Within(root string) Inputs { return in.rooted(root, lawcache.Within) }

// Under is Within's inverse: stored inputs read under root.
func (in Inputs) Under(root string) Inputs { return in.rooted(root, lawcache.Unroot) }

// rooted is in with every path rewritten by to(root, path).
func (in Inputs) rooted(root string, to func(root, path string) string) Inputs {
	if root == "" {
		return in
	}
	out := Inputs{Files: make(map[string]FileStamp, len(in.Files)), Dirs: make(map[string]string, len(in.Dirs)), Stats: make(map[string]string, len(in.Stats))}
	for name, stamp := range in.Files {
		out.Files[to(root, name)] = stamp
	}
	for dir, digest := range in.Dirs {
		out.Dirs[to(root, dir)] = digest
	}
	for name, kind := range in.Stats {
		out.Stats[to(root, name)] = kind
	}
	return out
}

func hashInput(data []byte) string {
	sum := sha256.Sum256(data)
	stage.Add(stage.BytesHashed, int64(len(data)))
	return hex.EncodeToString(sum[:])
}

func kindOf(info fs.FileInfo) string {
	switch {
	case info.IsDir():
		return "dir"
	case info.Mode().IsRegular():
		return "file"
	}
	return "other"
}

// listingDigest is the digest of a folder's names and their types, in
// name order.
func listingDigest(entries []fs.DirEntry) string {
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, fmt.Sprintf("%d:%s%d", len(e.Name()), e.Name(), e.Type()))
	}
	slices.Sort(names)
	sum := sha256.Sum256([]byte(strings.Join(names, "\x00")))
	return hex.EncodeToString(sum[:])
}

// WarmLookup answers the request key from its manifest when every input
// still has the bytes, listing and kind the manifest holds and valid
// accepts the stored answer (a build's blob is still in the store); then ok
// is true. Otherwise it returns the Recorder the normal path reads through,
// holding the bytes this check read. Each input file is read and hashed
// once, by up to eight readers at a time. root is the request's module
// folder, which the manifest's relative paths are read under (Record).
func WarmLookup(c build.Cache, key, root string, valid func(WarmAnswer) bool) (answer WarmAnswer, rec *Recorder, ok bool) {
	if key == "" {
		return WarmAnswer{}, newRecorder(nil), false
	}
	data, found := c.WarmManifest(key)
	var m warmManifest
	if !found || json.Unmarshal(data, &m) != nil || m.Schema != warmSchema || m.Key != key {
		return WarmAnswer{}, newRecorder(nil), false
	}
	m.Inputs = m.Inputs.Under(root)
	names := make([]string, 0, len(m.Inputs.Files))
	for name := range m.Inputs.Files {
		names = append(names, name)
	}
	slices.Sort(names)
	reads := make([]read, len(names))
	same := make([]bool, len(names))
	var next sync.Mutex
	i := 0
	var wg sync.WaitGroup
	for range min(8, max(1, runtime.GOMAXPROCS(0)*2), len(names)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				next.Lock()
				k := i
				i++
				next.Unlock()
				if k >= len(names) {
					return
				}
				data, err := hostFS{}.ReadFile(names[k])
				if err != nil {
					continue
				}
				reads[k] = read{data: data, sum: hashInput(data)}
				want := m.Inputs.Files[names[k]]
				same[k] = int64(len(data)) == want.Size && reads[k].sum == want.SHA256
			}
		}()
	}
	fresh := m.Inputs.listingsFresh(hostListing)
	wg.Wait()
	prefill := map[string]read{}
	for k, name := range names {
		if reads[k].data != nil || reads[k].sum != "" {
			prefill[name] = reads[k]
		}
		if !same[k] {
			fresh = false
		}
	}
	if fresh && valid(m.Answer) {
		return m.Answer, nil, true
	}
	return WarmAnswer{}, newRecorder(prefill), false
}
