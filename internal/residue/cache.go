package residue

import (
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// One run reads each file once and parses each Go file once, whichever
// rules read it: readFile and parseGo keep what the first reader got. A
// file's digest comes from the kept one of the last run while its stat
// (size, times, inode) is the same, so an unchanged file is not read.

// sharedFset holds the positions of every file parseGo keeps.
var sharedFset = token.NewFileSet()

type readEntry struct {
	once sync.Once
	data []byte
	err  error
}

var reads sync.Map // absolute path -> *readEntry

// readFile is os.ReadFile, read once per run. The bytes are shared: a
// caller never writes them.
func readFile(name string) ([]byte, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	noteRead(abs)
	v, _ := reads.LoadOrStore(abs, &readEntry{})
	e := v.(*readEntry)
	e.once.Do(func() { e.data, e.err = os.ReadFile(abs) })
	return e.data, e.err
}

// openFile is os.Open of a file whose bytes a rule reads; it reads them
// through readFile.
func openFile(name string) (*strings.Reader, error) {
	data, err := readFile(name)
	if err != nil {
		return nil, err
	}
	return strings.NewReader(string(data)), nil
}

// forget drops what readFile kept of name, after a rule rewrote it.
func forget(name string) {
	if abs, err := filepath.Abs(name); err == nil {
		reads.Delete(abs)
		memoState.mu.Lock()
		if rel, err := filepath.Rel(memoState.root, abs); err == nil {
			delete(memoState.stats, filepath.ToSlash(rel))
			delete(memoState.seen, filepath.ToSlash(rel))
		}
		memoState.mu.Unlock()
	}
}

type parseEntry struct {
	once sync.Once
	src  string
	file *ast.File
	err  error
}

var parses sync.Map // mode and name -> *parseEntry

// parseGo is parser.ParseFile. On sharedFset it parses a name once per
// run in one mode for every rule: with comments and object resolution
// (what any of the modes the rules ask for reads), or imports only. A
// cached tree whose source differs from src (a fixture of the same name)
// is parsed anew. The trees are shared: a caller never writes them.
func parseGo(fset *token.FileSet, name string, src []byte, mode parser.Mode) (*ast.File, error) {
	if fset != sharedFset {
		return parser.ParseFile(fset, name, src, mode)
	}
	if mode&parser.ImportsOnly == 0 {
		mode = parser.ParseComments
	} else {
		mode = parser.ImportsOnly | parser.ParseComments
	}
	if src == nil {
		data, err := readFile(name)
		if err != nil {
			return nil, err
		}
		src = data
	}
	key := strconv.Itoa(int(mode)) + "\x00" + name
	v, _ := parses.LoadOrStore(key, &parseEntry{})
	e := v.(*parseEntry)
	e.once.Do(func() {
		e.src = string(src)
		e.file, e.err = parser.ParseFile(sharedFset, name, src, mode)
	})
	if e.src != string(src) {
		return parser.ParseFile(sharedFset, name, src, mode)
	}
	return e.file, e.err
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
type statKey struct {
	Size, Mtime, Ctime int64
	Ino                uint64
}

type fileSum struct {
	Stat   statKey
	Digest string
}

// storeFile is the store's file of one repository: the executable's
// digest, the digests of the files the last run read, and the answers.
type storeFile struct {
	Version string
	Tool    string
	Stats   map[string]fileSum
	Answers map[string]memoEntry
}

// memoEntry is one kept answer with what its key was made of, so a run
// that did not ask for it still keeps it while its key is the same.
type memoEntry struct {
	ID     string
	Inputs []string
	Data   []byte
}

const memoVersion = "ergo-residue/2"

var memoState struct {
	mu      sync.Mutex
	on      bool
	root    string // the repository, absolute
	path    string // the store's file of it; "" keeps nothing
	tool    string
	written time.Time // the time of the kept file: a stat at or after it is not trusted
	stats   map[string]fileSum
	answers map[string]memoEntry // kept
	used    map[string]memoEntry // this run's, and the kept ones still valid
	listing []string             // the tree's paths, tracked and untracked unignored
	seen    map[string]fileSum
	inputs  map[string][]string // inputsOf's, by globs
	dirty   bool                // the run made an answer or saw a file change: the store is written
}

// memoStart reads the store's file of repo (path; "" keeps nothing) and
// the tree's listing.
func memoStart(repo, path, tool string, listing []string) {
	m := &memoState
	m.on, m.root, m.path, m.tool, m.listing = true, repo, path, tool, listing
	m.dirty = false
	m.stats, m.answers, m.used, m.seen, m.inputs = map[string]fileSum{}, map[string]memoEntry{}, map[string]memoEntry{}, map[string]fileSum{}, map[string][]string{}
	if path == "" {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	var kept storeFile
	info, _ := f.Stat()
	if gob.NewDecoder(f).Decode(&kept) != nil || kept.Version != memoVersion {
		return
	}
	m.stats = kept.Stats
	if info != nil {
		m.written = info.ModTime()
	}
	if kept.Tool == tool {
		m.answers = kept.Answers
	}
}

// memoFinish writes this run's digests and answers over the store's file,
// renamed into place so a reader sees one whole run; it answers the bytes
// written. A run that made no answer and saw no file change writes nothing:
// the kept file holds it already.
func memoFinish() int64 {
	m := &memoState
	if m.path == "" || !m.dirty {
		return 0
	}
	memoKeep()
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return 0
	}
	tmp := m.path + "." + strconv.Itoa(os.Getpid())
	f, err := os.Create(tmp)
	if err != nil {
		return 0
	}
	err = gob.NewEncoder(f).Encode(storeFile{Version: memoVersion, Tool: m.tool, Stats: m.seen, Answers: m.used})
	info, _ := f.Stat()
	if f.Close() != nil || err != nil || os.Rename(tmp, m.path) != nil {
		os.Remove(tmp)
		return 0
	}
	return info.Size()
}

// digest is the content digest of rel, a path from the repository root:
// the kept one while its stat is the same and older than the kept file,
// else its bytes' (read through readFile). A missing file has the digest
// "-".
func digest(rel string) string {
	m := &memoState
	m.mu.Lock()
	sum, ok := m.seen[rel]
	m.mu.Unlock()
	if ok {
		return sum.Digest
	}
	abs := filepath.Join(m.root, rel)
	var st syscall.Stat_t
	if syscall.Stat(abs, &st) != nil {
		return "-"
	}
	key := statKey{Size: st.Size, Mtime: st.Mtim.Nano(), Ctime: st.Ctim.Nano(), Ino: st.Ino}
	m.mu.Lock()
	kept, ok := m.stats[rel]
	m.mu.Unlock()
	if !ok || kept.Stat != key || !time.Unix(0, max(key.Mtime, key.Ctime)).Before(m.written.Add(-2*time.Second)) {
		data, err := readFile(abs)
		if err != nil {
			return "-"
		}
		sum := sha256.Sum256(data)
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

// memoKey is the key of an answer: its id and each input with its digest.
func memoKey(id string, inputs []string) string {
	h := sha256.New()
	h.Write([]byte(id))
	for _, p := range inputs {
		h.Write([]byte{0})
		h.Write([]byte(p))
		h.Write([]byte{0})
		h.Write([]byte(digest(p)))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func memoGet(key string) ([]byte, bool) {
	m := &memoState
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.answers[key]
	if ok {
		m.used[key] = e
	}
	return e.Data, ok
}

func memoPut(key, id string, inputs []string, data []byte) {
	m := &memoState
	m.mu.Lock()
	m.dirty = true
	m.used[key] = memoEntry{ID: id, Inputs: inputs, Data: data}
	m.mu.Unlock()
}

// memoKeep adds to this run's answers each kept one the run did not ask
// for whose key the tree still makes: the work a rule answered whole
// did per file, kept for when the rule reruns.
func memoKeep() {
	m := &memoState
	for key, e := range m.answers {
		if _, ok := m.used[key]; !ok && memoKey(e.ID, e.Inputs) == key {
			m.used[key] = e
		}
	}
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
	if !memoState.on {
		return fn()
	}
	key := memoKey(id, inputs)
	if data, ok := memoGet(key); ok {
		var r R
		if json.Unmarshal(data, &r) == nil {
			return r
		}
	}
	var r R
	recordInputs(inputs, nil, func() { r = fn() })
	if data, err := json.Marshal(r); err == nil {
		memoPut(key, id, inputs, data)
	}
	return r
}

// The law's record: while it runs, each read of a file through readFile
// that is not among the inputs of the work reading it, nor named by its
// globs while no file is there (a key of globs holds the listing), is a
// fault.
var recording struct {
	mu     sync.Mutex
	on     bool
	frame  *recordFrame // the work reading now: the law runs one rule at a time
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
	outer := recording.frame
	frame := &recordFrame{inputs: set, globs: globs, where: where}
	if outer != nil && where == "" {
		frame.where = outer.where
	}
	if len(inputs) == 1 {
		frame.where += " (file " + inputs[0] + ")"
	}
	recording.frame = frame
	recording.mu.Unlock()
	defer func() {
		recording.mu.Lock()
		recording.frame = outer
		recording.mu.Unlock()
	}()
	fn()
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
	recording.mu.Lock()
	defer recording.mu.Unlock()
	f := recording.frame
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
