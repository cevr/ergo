package residue

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"hash/fnv"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cevr/ergo/internal/residue/source"
)

// One run reads each file once and parses each Go file once, whichever
// rules read it: readFile and parseGo keep what the first reader got. A
// file's digest comes from the kept one of the last run while its stat
// (size, times, inode) is the same, so an unchanged file is not read.

// sharedFset holds the positions of every file parseGo keeps.
var sharedFset = token.NewFileSet()

const (
	// maxCachedFileBytes bounds the raw file bytes pinned in reads so
	// large generated files (like internal/linked) are released to GC.
	maxCachedFileBytes = 256 << 10
	// maxCachedParseBytes bounds the ASTs pinned in parses.
	maxCachedParseBytes = 512 << 10
)

type readEntry struct {
	once sync.Once
	data []byte
	err  error
}

var reads sync.Map // absolute path -> *readEntry

// readFile is os.ReadFile, read once per run for ordinary files. The
// bytes are shared: a caller never writes them.
func readFile(name string) ([]byte, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	noteRead(abs)
	v, _ := reads.LoadOrStore(abs, &readEntry{})
	e := v.(*readEntry)
	e.once.Do(func() {
		e.data, e.err = os.ReadFile(abs)
		if len(e.data) > maxCachedFileBytes {
			reads.Delete(abs)
		}
	})
	return e.data, e.err
}

// openFile is os.Open of a file whose bytes a rule reads; it reads them
// through readFile.
func openFile(name string) (*bytes.Reader, error) {
	data, err := readFile(name)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

// forget drops what readFile kept of name, after a rule rewrote it.
func forget(name string) {
	if abs, err := filepath.Abs(name); err == nil {
		reads.Delete(abs)
		memoState.mu.Lock()
		if rel, err := filepath.Rel(memoState.root, abs); err == nil {
			delete(memoState.stats, filepath.ToSlash(rel))
			delete(memoState.seen, filepath.ToSlash(rel))
			delete(memoState.fresh, filepath.ToSlash(rel))
		}
		memoState.mu.Unlock()
	}
}

type parseEntry struct {
	once sync.Once
	sum  [32]byte
	file *ast.File
	err  error
}

var parses sync.Map // mode and name -> *parseEntry

// parseGo is parser.ParseFile. On sharedFset it skips object resolution
// (no rule reads ast.Object or Scope) and keeps comments only for test
// files or callers that ask for them, caching ordinary files once per
// run. A cached tree whose source differs from src (a fixture of the
// same name) is parsed anew. The trees are shared: a caller never writes
// them.
func parseGo(fset *token.FileSet, name string, src []byte, mode parser.Mode) (*ast.File, error) {
	if fset != sharedFset {
		return parser.ParseFile(fset, name, src, mode)
	}
	comments := mode&parser.ParseComments != 0 || strings.HasSuffix(name, "_test.go")
	if mode&parser.ImportsOnly != 0 {
		mode = parser.ImportsOnly | parser.SkipObjectResolution
	} else {
		mode = parser.SkipObjectResolution
	}
	if comments {
		mode |= parser.ParseComments
	}
	if src == nil {
		data, err := readFile(name)
		if err != nil {
			return nil, err
		}
		src = data
	}
	if len(src) > maxCachedParseBytes {
		return parser.ParseFile(sharedFset, name, src, mode)
	}
	sum := sha256.Sum256(src)
	key := strconv.Itoa(int(mode)) + "\x00" + name
	v, _ := parses.LoadOrStore(key, &parseEntry{})
	e := v.(*parseEntry)
	e.once.Do(func() {
		e.sum = sum
		e.file, e.err = parser.ParseFile(sharedFset, name, src, mode)
	})
	if e.sum != sum {
		return parser.ParseFile(sharedFset, name, src, mode)
	}
	return e.file, e.err
}

// resetRunCaches releases per-run cached file bytes, ASTs, FileSet and
// memo maps so consecutive runs (such as tests in one process) do not
// keep whole-repository state alive.
func resetRunCaches() {
	reads.Clear()
	parses.Clear()
	runAnswers.Clear()
	sharedFset = token.NewFileSet()
	m := &memoState
	m.mu.Lock()
	m.stats = nil
	m.answers = nil
	m.used = nil
	m.kept = storeFile{}
	m.work = [workShards]workShard{}
	m.listing = nil
	m.watch = nil
	m.fresh = nil
	m.seen = nil
	m.inputs = nil
	m.mu.Unlock()
	c := &codeState
	c.mu.Lock()
	c.graph = codeGraph{}
	c.files = nil
	c.keys = nil
	c.mu.Unlock()
}

// The memo: what a rule or a rule's work on one file answered, kept by
// the digest of the files it read. A rule declares its inputs (Rule.Inputs,
// globs over the tree's paths); a rule whose inputs and the executable
// are the same as at its kept answer is answered from it. A rule over
// every Go file keeps its work per file (memoFile), so after an edit only
// the changed files are read. The law (TestMemoKeepsWhatARuleReads)
// holds each declaration to the files the rule reads.

// statKey is what says a file is unchanged: its size, modification and
// change times and inode.
type statKey = source.Stat

type fileSum struct {
	Stat   statKey
	Digest string
}

// storeFile is the store's file of one repository: the digests of the
// files the last run read, the rules' answers, this package's
// declarations (codekey.go) and what says the last run's tree: its
// listing's digest, its code's key and each rule's key. The work a rule
// keeps per file lives in workFile, beside it, read only when a rule runs.
type storeFile struct {
	Version  string
	Gen      int // the runs that wrote it
	Stats    map[string]fileSum
	Answers  map[string]memoEntry
	Code     codeGraph
	Watch    map[string]statKey // the last whole run's folders, git's index and exclude file (watch.go)
	CodeAll  string             // the last whole run's codeKey of every declaration
	RuleKeys map[string]string  // the last whole run's key of each rule with inputs
}

// workFile is the store's file of the work kept per file (memo, memoFile).
type workFile struct {
	Version string
	Gen     int // the runs that wrote it
	Count   int // the answers that follow, each its key and its memoEntry
}

// memoEntry is one kept answer: a run that does not ask for it keeps it
// for workKept runs that write its file (Gen, the last that used it).
type memoEntry struct {
	ID   string
	Gen  int
	Data []byte
}

const memoVersion = "ergo-residue/4"

// workShard is one work file's answers in a run.
type workShard struct {
	once    sync.Once
	answers map[string]memoEntry // kept, read at the first memo
	gen     int                  // this run's generation of the file
	used    map[string]memoEntry
	dirty   bool
}

var memoState struct {
	mu      sync.Mutex
	on      bool
	root    string    // the repository, absolute
	path    string    // the store's file of it; "" keeps nothing
	written time.Time // the time of the kept file: a stat at or after it is not trusted
	stats   map[string]fileSum
	answers map[string]memoEntry // kept rules' answers
	used    map[string]memoEntry // this run's, and the kept ones still valid
	kept    storeFile            // the kept file, without its maps
	work    [workShards]workShard
	listing []string           // the tree's paths, tracked and untracked unignored
	watch   map[string]statKey // this run's watched paths (watch.go)
	fresh   map[string]statKey // the listing's stats, taken as Run lists it
	seen    map[string]fileSum
	inputs  map[string][]string // inputsOf's, by globs
	keptOwn string              // the kept graph's Own
	gen     int                 // this run's generation of the store's file
	dirty   bool                // the run made an answer or saw a file change: the store is written
}

// memoStart reads the store's file of repo (path; "" keeps nothing).
func memoStart(repo, path string) error {
	m := &memoState
	m.on, m.root, m.path, m.listing, m.watch, m.fresh = true, repo, path, nil, nil, nil
	m.dirty, m.keptOwn, m.kept, m.written, m.gen = false, "", storeFile{}, time.Time{}, 0
	m.stats, m.answers, m.used, m.seen, m.inputs = map[string]fileSum{}, map[string]memoEntry{}, map[string]memoEntry{}, map[string]fileSum{}, map[string][]string{}
	for i := range m.work {
		m.work[i] = workShard{used: map[string]memoEntry{}}
	}
	var kept storeFile
	sources := ""
	if path != "" {
		sources = path + ".src"
		if f, err := os.Open(path); err == nil {
			info, _ := f.Stat()
			if gob.NewDecoder(f).Decode(&kept) == nil && kept.Version == memoVersion {
				m.stats, m.answers, m.keptOwn, m.gen = kept.Stats, kept.Answers, kept.Code.Own, kept.Gen+1
				if info != nil {
					m.written = info.ModTime()
				}
				m.kept = storeFile{Watch: kept.Watch, CodeAll: kept.CodeAll, RuleKeys: kept.RuleKeys}
			}
			f.Close()
		}
	}
	if m.stats == nil {
		m.stats = map[string]fileSum{}
	}
	if m.answers == nil {
		m.answers = map[string]memoEntry{}
	}
	return codeStart(repo, sources, kept.Code)
}

// memoHasRules reports whether the store keeps an answer under the last
// whole run's key of every rule with inputs.
func memoHasRules() bool {
	m := &memoState
	for _, r := range Rules {
		if r.Inputs == nil {
			continue
		}
		if _, ok := m.answers[m.kept.RuleKeys[r.Name]]; !ok {
			return false
		}
	}
	return true
}

// memoUnchanged reports whether the tree is the last whole run's: the
// same folders (watch.go), the same code, and every file that run read with the same
// stat (older than the kept file). Then each rule's key is its kept one,
// since a key is made of nothing else.
func memoUnchanged() bool {
	if !memoHasRules() {
		return false
	}
	m := &memoState
	if len(m.kept.Watch) == 0 || m.kept.CodeAll != codeKey([]string{"*"}) || !watchUnchanged(m.root, m.kept.Watch, m.written) {
		return false
	}
	trusted := m.written.Add(-2 * time.Second)
	paths := make([]string, 0, len(m.stats))
	for rel := range m.stats {
		paths = append(paths, rel)
	}
	var changed atomic.Bool
	source.StatAll(m.root, paths, func(i int, key statKey, err error) {
		kept := m.stats[paths[i]]
		if err != nil {
			if kept.Digest != "-" {
				changed.Store(true)
			}
			return
		}
		if kept.Stat != key || !time.Unix(0, max(key.Mtime, key.Ctime)).Before(trusted) {
			changed.Store(true)
		}
	})
	if changed.Load() {
		return false
	}
	// Every kept digest holds: a rule that still runs keeps them all.
	m.seen = maps.Clone(m.stats)
	return true
}

// memoFinish writes this run's digests and answers over the store's
// files, renamed into place so a reader sees one whole run; it answers the
// bytes written. ruleKeys is each rule's key, nil when the run kept no
// answer. A run that made no answer and saw no file change writes nothing:
// the kept files hold it already; of the work files it writes only those
// that got an answer.
func memoFinish(ruleKeys map[string]string) int64 {
	m := &memoState
	if m.path == "" {
		return 0
	}
	codeState.files.Save(m.path + ".src") // a cache: a failed save costs the next run time
	var wrote int64
	for i := range m.work {
		s := &m.work[i]
		if !s.dirty {
			continue
		}
		s.once.Do(func() { memoReadWork(i) })
		// A kept answer this run did not ask for stays for workKept runs
		// that write: checking each one's key would cost more than a
		// stale one kept that long.
		for key, e := range s.answers {
			if _, ok := s.used[key]; !ok && s.gen-e.Gen < workKept {
				s.used[key] = e
			}
		}
		wrote += writeGob(workPath(i), func(enc *gob.Encoder) error {
			// One message an answer: gob buffers a message whole.
			if err := enc.Encode(workFile{Version: memoVersion, Gen: s.gen, Count: len(s.used)}); err != nil {
				return err
			}
			for key, e := range s.used {
				if err := enc.Encode(key); err != nil {
					return err
				}
				if err := enc.Encode(e); err != nil {
					return err
				}
			}
			return nil
		})
	}
	if !m.dirty && codeState.graph.Own == m.keptOwn {
		return wrote
	}
	for key, e := range m.answers {
		if _, ok := m.used[key]; !ok && m.gen-e.Gen < workKept {
			m.used[key] = e
		}
	}
	file := storeFile{Version: memoVersion, Gen: m.gen, Stats: m.seen, Answers: m.used, Code: codeState.graph}
	if ruleKeys != nil {
		file.Watch, file.CodeAll, file.RuleKeys = m.watch, codeKey([]string{"*"}), ruleKeys
	}
	return wrote + writeGob(m.path, func(enc *gob.Encoder) error { return enc.Encode(file) })
}

// writeGob writes what encode encodes to path through a file renamed into
// place; it answers the bytes written, 0 when it could not.
func writeGob(path string, encode func(*gob.Encoder) error) int64 {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0
	}
	tmp := path + "." + strconv.Itoa(os.Getpid())
	f, err := os.Create(tmp)
	if err != nil {
		return 0
	}
	w := bufio.NewWriterSize(f, 1<<20)
	err = encode(gob.NewEncoder(w))
	if err == nil {
		err = w.Flush()
	}
	info, _ := f.Stat()
	if f.Close() != nil || err != nil || os.Rename(tmp, path) != nil {
		os.Remove(tmp)
		return 0
	}
	return info.Size()
}

// workKept is how many runs that write a file of answers keep an answer
// none of them asked for.
const workKept = 8

// workShards is how many files the work's answers are kept in: an answer
// lives in the file of its first input's hash, so an edit to one file
// rewrites the one work file that file's answers live in.
const workShards = 32

// shardOf is the work file of an answer whose inputs are inputs.
func shardOf(inputs []string) int {
	if len(inputs) == 0 {
		return 0
	}
	h := fnv.New32a()
	h.Write([]byte(inputs[0]))
	return int(h.Sum32() % workShards)
}

// workPath is the path of work file i.
func workPath(i int) string {
	return memoState.path + ".work." + strconv.Itoa(i)
}

// memoReadWork reads kept work file i, once, at its first memo.
func memoReadWork(i int) {
	s := &memoState.work[i]
	s.answers = map[string]memoEntry{}
	if memoState.path == "" {
		return
	}
	f, err := os.Open(workPath(i))
	if err != nil {
		return
	}
	defer f.Close()
	dec := gob.NewDecoder(bufio.NewReaderSize(f, 1<<20))
	var kept workFile
	if dec.Decode(&kept) != nil || kept.Version != memoVersion {
		return
	}
	answers := make(map[string]memoEntry, kept.Count)
	for range kept.Count {
		var key string
		var e memoEntry
		if dec.Decode(&key) != nil || dec.Decode(&e) != nil {
			return
		}
		answers[key] = e
	}
	s.answers, s.gen = answers, kept.Gen+1
}

var digestBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 32<<10)
		return &b
	},
}

// streamDigest computes the SHA-256 of abs by streaming without pinning
// the file's bytes in reads.
func streamDigest(abs string) ([32]byte, error) {
	f, err := os.Open(abs)
	if err != nil {
		return [32]byte{}, err
	}
	defer f.Close()
	h := sha256.New()
	bp := digestBufPool.Get().(*[]byte)
	_, err = io.CopyBuffer(h, f, *bp)
	digestBufPool.Put(bp)
	if err != nil {
		return [32]byte{}, err
	}
	var sum [32]byte
	h.Sum(sum[:0])
	return sum, nil
}

// digest is the content digest of rel, a path from the repository root:
// the kept one while its stat is the same and older than the kept file,
// else its bytes' streamed SHA-256. A missing file has the digest "-".
func digest(rel string) string {
	m := &memoState
	m.mu.Lock()
	sum, ok := m.seen[rel]
	m.mu.Unlock()
	if ok {
		return sum.Digest
	}
	abs := filepath.Join(m.root, rel)
	m.mu.Lock()
	key, ok := m.fresh[rel]
	m.mu.Unlock()
	var err error
	if !ok {
		key, err = source.StatOf(abs)
	}
	if err != nil {
		return "-"
	}
	m.mu.Lock()
	kept, ok := m.stats[rel]
	m.mu.Unlock()
	if !ok || kept.Stat != key || !time.Unix(0, max(key.Mtime, key.Ctime)).Before(m.written.Add(-2*time.Second)) {
		sum, err := streamDigest(abs)
		if err != nil {
			return "-"
		}
		fresh := fileSum{Stat: key, Digest: hex.EncodeToString(sum[:])}
		if fresh != kept {
			m.mu.Lock()
			m.dirty = true
			m.mu.Unlock()
		}
		kept = fresh
	}
	m.mu.Lock()
	m.stats[rel], m.seen[rel] = kept, kept
	m.mu.Unlock()
	return kept.Digest
}

// globMatch reports whether glob names p, a path from the root: `*`
// matches any run of characters, `/` included, as a git pathspec's; a glob
// without `*` names a file or everything below a folder.
func globMatch(glob, p string) bool {
	return globParts(strings.Split(glob, "*"), p)
}

// globParts is globMatch on a glob split at its stars.
func globParts(parts []string, p string) bool {
	if len(parts) == 1 {
		g := strings.TrimSuffix(parts[0], "/")
		return p == g || strings.HasPrefix(p, g+"/")
	}
	if !strings.HasPrefix(p, parts[0]) {
		return false
	}
	rest := p[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, mid := range parts[1 : len(parts)-1] {
		i := strings.Index(rest, mid)
		if i < 0 {
			return false
		}
		rest = rest[i+len(mid):]
	}
	return len(rest) >= len(last) && strings.HasSuffix(rest, last)
}

// inputsOf is the paths of the tree that globs name, sorted; one run
// lists each set of globs once.
func inputsOf(globs []string) []string {
	key := strings.Join(globs, "\x00")
	m := &memoState
	m.mu.Lock()
	out, ok := m.inputs[key]
	m.mu.Unlock()
	if ok {
		return out
	}
	// A glob that starts with ! takes the paths it names out of the rest.
	var split, not [][]string
	for _, g := range globs {
		if rest, ok := strings.CutPrefix(g, "!"); ok {
			not = append(not, strings.Split(rest, "*"))
			continue
		}
		split = append(split, strings.Split(g, "*"))
	}
	for _, p := range m.listing {
		if slices.ContainsFunc(split, func(g []string) bool { return globParts(g, p) }) && !slices.ContainsFunc(not, func(g []string) bool { return globParts(g, p) }) {
			out = append(out, p)
		}
	}
	m.mu.Lock()
	m.inputs[key] = out
	m.mu.Unlock()
	return out
}

// globsDigest is the digest of the files globs name, each path with its
// digest; one run makes it once for each set of globs.
func globsDigest(globs []string) string {
	key := "\x01" + strings.Join(globs, "\x00")
	m := &memoState
	m.mu.Lock()
	d, ok := m.inputs[key]
	m.mu.Unlock()
	if ok {
		return d[0]
	}
	h := sha256.New()
	for _, p := range inputsOf(globs) {
		h.Write([]byte(p + "\x00" + digest(p) + "\x00"))
	}
	sum := hex.EncodeToString(h.Sum(nil))
	m.mu.Lock()
	m.inputs[key] = []string{sum}
	m.mu.Unlock()
	return sum
}

// memoKey is the key of an answer: its id, the code that made it (roots,
// codeKey) and each input with its digest.
func memoKey(id string, roots, inputs []string) string {
	h := sha256.New()
	h.Write([]byte(id))
	h.Write([]byte{0})
	h.Write([]byte(codeKey(roots)))
	for _, p := range inputs {
		h.Write([]byte{0})
		h.Write([]byte(p))
		h.Write([]byte{0})
		h.Write([]byte(digest(p)))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// memoGet answers the kept answer of key: a rule's (shard -1) from the
// store's file, a work's from work file shard.
func memoGet(shard int, key string) ([]byte, bool) {
	m := &memoState
	kept, used, gen := m.answers, m.used, &m.gen
	if shard >= 0 {
		s := &m.work[shard]
		s.once.Do(func() { memoReadWork(shard) })
		kept, used, gen = s.answers, s.used, &s.gen
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := kept[key]
	if ok {
		e.Gen = *gen
		used[key] = e
	}
	return e.Data, ok
}

// memoPut keeps data as the answer of key (shard as memoGet's).
func memoPut(shard int, key, id string, data []byte) {
	m := &memoState
	m.mu.Lock()
	defer m.mu.Unlock()
	if shard < 0 {
		m.dirty = true
		m.used[key] = memoEntry{ID: id, Gen: m.gen, Data: data}
		return
	}
	s := &m.work[shard]
	s.dirty = true
	s.used[key] = memoEntry{ID: id, Gen: s.gen, Data: data}
}

// memoFile answers fn's result for the file rel (a path from the root)
// from the store while rel's bytes are the same; fn reads only rel.
func memoFile[R any](id, rel string, fn func() R) R {
	return memo("file\x00"+id, []string{rel}, fn)
}

// memo answers fn's result from the store while the bytes of inputs
// (paths from the root, sorted) are the same; fn reads only inputs. Off
// the memo (a pin) it runs fn.
func memo[R any](id string, inputs []string, fn func() R) R {
	return memoGlobs(id, inputs, nil, fn)
}

// memoGlobs is memo whose work reads, besides inputs, the files globs name
// (inputsOf): their digest is made once a run, however many works share
// them.
func memoGlobs[R any](id string, inputs, globs []string, fn func() R) R {
	if !memoState.on {
		return fn()
	}
	recordNeeds(id, inputs, globs)
	// One run answers a work once: a work many rules ask for (a file's
	// tests) is made, or read from the store, once. Its id names one
	// work, whichever rule asks.
	once := id + "\x00" + strings.Join(inputs, "\x00") + "\x01" + strings.Join(globs, "\x00")
	if v, ok := runAnswers.Load(once); ok {
		if r, ok := v.(R); ok {
			return r
		}
	}
	roots := stackRoots()
	keyID := id
	if globs != nil {
		keyID += "\x00" + globsDigest(globs)
	}
	key := memoKey(keyID, roots, inputs)
	shard := shardOf(inputs)
	if data, ok := memoGet(shard, key); ok {
		var r R
		if json.Unmarshal(data, &r) == nil {
			runAnswers.Store(once, r)
			return r
		}
	}
	var r R
	read := inputs
	if globs != nil && recording.on {
		read = append(slices.Clone(inputs), inputsOf(globs)...)
	}
	recordInputs(read, globs, func() { r = fn() })
	if data, err := json.Marshal(r); err == nil {
		memoPut(shard, key, id, data)
	}
	runAnswers.Store(once, r)
	return r
}

// runAnswers is this run's answers of works, by id and inputs (memoGlobs).
var runAnswers sync.Map

// The law's record: while it runs, each read of a file through readFile
// that is not among the inputs of the work reading it, nor named by its
// globs while no file is there (a key of globs holds the listing), is a
// fault.
var recording struct {
	mu     sync.Mutex
	on     bool
	frames map[uint64]*recordFrame // the work reading now, by reader
	faults []string
}

// recordFrame is the work reading now: its inputs, its globs
// (a path they name that the tree lacks is an input too) and its name.
type recordFrame struct {
	inputs map[string]bool
	globs  []string
	where  string
}

func recordInputs(inputs, globs []string, fn func()) { recordWork("", inputs, globs, fn) }

// recordWork is recordInputs for the work named where ("": the work
// around it on this goroutine).
func recordWork(where string, inputs, globs []string, fn func()) {
	if !recording.on {
		fn()
		return
	}
	set := map[string]bool{}
	for _, p := range inputs {
		set[p] = true
	}
	recording.mu.Lock()
	g := reader()
	outer := recording.frames[g]
	frame := &recordFrame{inputs: set, globs: globs, where: where}
	if outer != nil && where == "" {
		frame.where = outer.where
	}
	if len(inputs) == 1 {
		frame.where += " (file " + inputs[0] + ")"
	}
	recording.frames[g] = frame
	recording.mu.Unlock()
	defer func() {
		recording.mu.Lock()
		if outer == nil {
			delete(recording.frames, g)
		} else {
			recording.frames[g] = outer
		}
		recording.mu.Unlock()
	}()
	fn()
}

// recordNeeds, under the law, holds a work's inputs (and the files its
// globs name) to the inputs of the work around it: a rule answered from
// the store never runs the work, so its key must hold what the work reads.
func recordNeeds(id string, inputs, globs []string) {
	if !recording.on {
		return
	}
	needs := inputs
	if globs != nil {
		needs = append(slices.Clone(inputs), inputsOf(globs)...)
	}
	g := reader()
	recording.mu.Lock()
	defer recording.mu.Unlock()
	f := recording.frames[g]
	if f == nil {
		return
	}
	for _, rel := range needs {
		if !f.inputs[rel] && !slices.ContainsFunc(f.globs, func(g string) bool { return globMatch(g, rel) }) {
			recording.faults = append(recording.faults, f.where+" keeps work "+strings.ReplaceAll(id, "\x00", " ")+" on "+rel+", which its inputs do not name")
		}
	}
}

func noteRead(abs string) {
	if !recording.on {
		return
	}
	rel, err := filepath.Rel(memoState.root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return
	}
	rel = filepath.ToSlash(rel)
	g := reader()
	recording.mu.Lock()
	defer recording.mu.Unlock()
	f := recording.frames[g]
	if f != nil && !f.inputs[rel] && !(missing(abs) && slices.ContainsFunc(f.globs, func(g string) bool { return globMatch(g, rel) })) {
		recording.faults = append(recording.faults, f.where+" reads "+rel+", which its inputs do not name")
	}
}

// listEntry is a path of the listing as a walk sees it.
type listEntry struct {
	name string
	dir  bool
}

func (e listEntry) Name() string { return e.name }
func (e listEntry) IsDir() bool  { return e.dir }
func (e listEntry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}
	return 0
}
func (e listEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

// walkTree is filepath.WalkDir over the run's listing (the files git
// lists, tracked or untracked and not ignored) below top, an absolute
// folder of the repository: fn sees each folder before the files in it
// and may skip it with filepath.SkipDir. A rule walks what its key holds,
// never a file the listing lacks. Off a run (a pin on a fixture) it is
// filepath.WalkDir.
func walkTree(top string, fn fs.WalkDirFunc) error {
	if !memoState.on {
		return filepath.WalkDir(top, fn)
	}
	m := &memoState
	top, err := filepath.Abs(top)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(m.root, top)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("%s is outside the repository", top)
	}
	rel = filepath.ToSlash(rel)
	prefix := ""
	if rel != "." {
		prefix = rel + "/"
	}
	if err := fn(top, listEntry{filepath.Base(top), true}, nil); err != nil {
		if err == filepath.SkipDir {
			return nil
		}
		return err
	}
	seen := map[string]bool{}
	var skipped []string
	// The listing is sorted, so the paths under prefix are one run of it.
	start, _ := slices.BinarySearch(m.listing, prefix)
	for _, p := range m.listing[start:] {
		if !strings.HasPrefix(p, prefix) {
			break
		}
		if slices.ContainsFunc(skipped, func(s string) bool { return strings.HasPrefix(p, s) }) {
			continue
		}
		parts := strings.Split(p[len(prefix):], "/")
		skip := false
		for i := 1; i < len(parts) && !skip; i++ {
			d := prefix + strings.Join(parts[:i], "/")
			if seen[d] {
				continue
			}
			seen[d] = true
			switch err := fn(filepath.Join(m.root, d), listEntry{parts[i-1], true}, nil); {
			case err == filepath.SkipDir:
				skipped, skip = append(skipped, d+"/"), true
			case err != nil:
				return err
			}
		}
		if skip {
			continue
		}
		switch err := fn(filepath.Join(m.root, p), listEntry{parts[len(parts)-1], false}, nil); {
		case err == filepath.SkipDir:
			skipped = append(skipped, path.Dir(p)+"/")
		case err == filepath.SkipAll:
			return nil
		case err != nil:
			return err
		}
	}
	return nil
}

// missing reports whether no file is at abs.
func missing(abs string) bool {
	_, err := os.Lstat(abs)
	return os.IsNotExist(err)
}

// perFile is fn's findings for the file name (a path from the root of
// repo), kept by the file's bytes: fn reads only src. A file deleted in
// the working tree has none.
func perFile(t TB, repo, id, name string, fn func(src []byte) []string) []string {
	return memoFile(id, name, func() []string {
		src, err := readFile(filepath.Join(repo, name))
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		return fn(src)
	})
}

// sortedCopy is the sorted copy of a listing.
func sortedCopy(xs []string) []string {
	out := slices.Clone(xs)
	slices.Sort(out)
	return slices.Compact(out)
}
