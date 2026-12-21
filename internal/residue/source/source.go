// Package source finds the files a Go package of a module builds from: the
// package's own files, the module's packages it imports, transitively, and
// their embedded files. It digests them with the toolchain, so a digest
// names one build of the package. Each file's digest and imports are kept
// by its stat, so a second look reads only the files that changed.
//
// It is a superset by construction: every file of a package directory
// counts whatever its build constraints, and a package that embeds counts
// every file below its directory.
package source

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Inside refuses a working directory outside root, an absolute path: a
// command that belongs to one repository reads and writes only it.
func Inside(cwd, root string) error {
	if !filepath.IsAbs(root) {
		return fmt.Errorf("no repository root (%q)", root)
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	rel, err := filepath.Rel(real(root), real(cwd))
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return fmt.Errorf("the working directory %s is outside the repository %s", cwd, root)
	}
	return nil
}

// Cache keeps each file's digest and imports by its stat.
type Cache struct {
	files   map[string]entry
	written time.Time // a stat at or after it is not trusted
	dirty   bool
}

type entry struct {
	Stat
	Sum     [32]byte
	Imports []string // a .go file's import paths
	Embeds  bool     // a .go file with a //go:embed line
}

type cacheFile struct {
	Version string
	Files   map[string]entry
}

const version = "ergo-residue-source/1"

// Load reads the cache kept at file; a missing or unreadable one is empty.
func Load(file string) *Cache {
	c := &Cache{files: map[string]entry{}}
	f, err := os.Open(file)
	if err != nil {
		return c
	}
	defer f.Close()
	var kept cacheFile
	if gob.NewDecoder(f).Decode(&kept) != nil || kept.Version != version || kept.Files == nil {
		return c
	}
	if info, err := f.Stat(); err == nil {
		c.files, c.written = kept.Files, info.ModTime()
	}
	return c
}

// Save writes the cache to file when a look changed it, renamed into
// place so a reader sees one whole cache.
func (c *Cache) Save(file string) error {
	if !c.dirty {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := file + "." + strconv.Itoa(os.Getpid())
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = gob.NewEncoder(f).Encode(cacheFile{Version: version, Files: c.files})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, file)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// look is the entry of the file at abs, from the cache while its stat is
// the same and older than the cache, else read.
func (c *Cache) look(abs string) (entry, error) {
	st, err := StatOf(abs)
	if err != nil {
		return entry{}, err
	}
	e, ok := c.files[abs]
	if ok && e.Stat == st &&
		time.Unix(0, max(e.Mtime, e.Ctime)).Before(c.written.Add(-2*time.Second)) {
		return e, nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return entry{}, err
	}
	e = entry{Stat: st, Sum: sha256.Sum256(data)}
	if strings.HasSuffix(abs, ".go") {
		f, err := parser.ParseFile(token.NewFileSet(), abs, data, parser.ImportsOnly)
		if err == nil {
			for _, imp := range f.Imports {
				if p, err := strconv.Unquote(imp.Path.Value); err == nil {
					e.Imports = append(e.Imports, p)
				}
			}
		}
		e.Embeds = bytes.Contains(data, []byte("//go:embed"))
	}
	c.files[abs] = e
	c.dirty = true
	return e, nil
}

// Sum is the digest of the file at abs, kept by its stat.
func (c *Cache) Sum(abs string) ([32]byte, error) {
	e, err := c.look(abs)
	return e.Sum, err
}

// Closure is what a package builds from in its module.
type Closure struct {
	Digest   string   // the files' bytes, go.mod, go.sum and the toolchain
	Packages []string // the module's package directories, from the root, sorted
	Files    []string // their files, from the root, sorted
}

// Closure answers the closure of the packages at dirs (from root, the
// module's directory) and of the module's packages they import.
func (c *Cache) Closure(root string, dirs ...string) (Closure, error) {
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return Closure{}, err
	}
	module := ""
	for line := range strings.SplitSeq(string(mod), "\n") {
		if m, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			module = strings.Trim(strings.TrimSpace(m), `"`)
			break
		}
	}
	if module == "" {
		return Closure{}, fmt.Errorf("%s/go.mod names no module", root)
	}
	seen := map[string]bool{}
	sums := map[string][32]byte{}
	queue := slices.Clone(dirs)
	for len(queue) > 0 {
		dir := path.Clean(queue[0])
		queue = queue[1:]
		if seen[dir] {
			continue
		}
		seen[dir] = true
		abs := filepath.Join(root, filepath.FromSlash(dir))
		ents, err := os.ReadDir(abs)
		if err != nil {
			return Closure{}, fmt.Errorf("package %s: %v", dir, err)
		}
		embeds := false
		for _, de := range ents {
			name := de.Name()
			if !de.Type().IsRegular() || strings.HasSuffix(name, "_test.go") {
				continue
			}
			e, err := c.look(filepath.Join(abs, name))
			if err != nil {
				return Closure{}, err
			}
			sums[dir+"/"+name] = e.Sum
			embeds = embeds || e.Embeds
			for _, imp := range e.Imports {
				if rest, ok := strings.CutPrefix(imp, module+"/"); ok {
					queue = append(queue, rest)
				}
			}
		}
		if embeds {
			err := filepath.WalkDir(abs, func(p string, de fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !de.Type().IsRegular() {
					return nil
				}
				e, err := c.look(p)
				if err != nil {
					return err
				}
				rel, _ := filepath.Rel(root, p)
				sums[filepath.ToSlash(rel)] = e.Sum
				return nil
			})
			if err != nil {
				return Closure{}, err
			}
		}
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s\x00", runtime.Version(), runtime.GOOS, runtime.GOARCH, os.Getenv("GOFLAGS"), os.Getenv("CGO_ENABLED"))
	for _, name := range []string{"go.mod", "go.sum"} {
		if data, err := os.ReadFile(filepath.Join(root, name)); err == nil {
			sum := sha256.Sum256(data)
			fmt.Fprintf(h, "%s\x00%x\x00", name, sum)
		}
	}
	files := make([]string, 0, len(sums))
	for f := range sums {
		files = append(files, f)
	}
	slices.Sort(files)
	for _, f := range files {
		sum := sums[f]
		fmt.Fprintf(h, "%s\x00%x\x00", f, sum)
	}
	packages := make([]string, 0, len(seen))
	for d := range seen {
		packages = append(packages, d)
	}
	slices.Sort(packages)
	return Closure{Digest: hex.EncodeToString(h.Sum(nil)), Packages: packages, Files: files}, nil
}
