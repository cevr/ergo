package sketchfront

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/check/snapshot"
	"ergo.local/prototype/internal/sketch/lawcache"
	"ergo.local/prototype/internal/sketch/lower"
	"ergo.local/prototype/internal/store"
	"ergo.local/prototype/internal/toolchain"
)

// The checked std cache (CHK1b): a process installs the snapshot of the
// checked prelude and std (snapshot.ExportStd, snapshot.InstallStd) before its
// first check, so it checks no std package from source; it reads and
// decodes a std package only on the package's first import
// (check/snapshot; CHK1c reads the file by offset). The snapshot is a
// file under the cache root, named by the key of the compiler's identity,
// the digest of the compiler's bytes, which embed the std sources
// (internal/sketch/std): a std edit is a new compiler and a new key, and a
// process never reads its 2.3 MB of std sources to name the snapshot
// (CHK1c: hashing them cost a check 3 MB of peak memory and 4 M
// instructions, measured). A miss checks every std package from source once,
// writes the snapshot and goes on with that state, which is the snapshot's.
// A file that does not decode is a miss. The compiler enables the cache
// (UseStdCache); a library caller and the tests check from source.
//
// NP5 (std is the toolchain's module): a required module is read-only and
// named by its content hash, as std is, so its packages get the same
// snapshot. A program whose packages import packages of required modules
// (loader.moduleSegments) installs the snapshot of std and those packages,
// named by the compiler's identity and the packages' segment keys (each
// names its module's go.sum hash and its imports' keys), when the cache
// holds it: the check then decodes them and checks none from source
// (Work.ModulePackagesDecoded). A miss installs std's snapshot as above;
// the loader checks the module packages first and writes the snapshot of
// std and them before it checks a package of the program's own module, so
// the snapshot holds nothing of the program. One snapshot is installed per
// process, before its first check, so the decoded objects' ids never meet
// ids this process gave out.
//
// Prior art: Gleam keeps each checked module's interface in build/ as a
// cache file keyed by the source hash, for its dependencies as for the
// project; OCaml and ReScript ship the compiled .cmi of their std; Go's
// compiler reads std's and every dependency's export data from the build
// cache, keyed by the toolchain and the package's inputs.

var stdCache struct {
	mu       sync.Mutex
	root     string
	compiler string
	// modules is the path of the module snapshot the first check of the
	// process looked for: the only one this process may write.
	modules string
	// taken counts the module packages the loader took from the snapshot
	// instead of checking them from source (a warm check's hits).
	taken int64
	once  sync.Once
}

// UseStdCache makes this process read and write the checked std snapshot
// under root (the compiler's cache root, build.DefaultRoot). It takes
// effect at the first check of the process. A process with no GOROOT of
// its own (a -trimpath build, internal/ergobuild) types Go's standard
// library from the release its builds run (ReleaseSource).
func UseStdCache(root string) {
	stdCache.mu.Lock()
	stdCache.root = root
	stdCache.mu.Unlock()
	// Foreign keys are kept in the one store of kept answers (lawcache),
	// opened when the first key is looked up.
	lower.UseForeignKeyCache(func() *lawcache.Store {
		compiler, err := compilerIdentity()
		if err != nil {
			return nil
		}
		return lawcache.Open(root, compiler)
	})
	lower.UseStdRoot(func() string {
		selected, _ := toolchain.Status(os.Getenv, root)
		source, err := ReleaseSource(selected, root)
		if err != nil {
			return ""
		}
		return source
	})
}

// prepareStd installs the snapshot once per process, before the first
// check, when UseStdCache set a root: the snapshot of std and the module
// packages of segment keys modules when the cache holds it, else std's.
// Every failure falls back to checking from source: the cache only ever
// saves work.
func prepareStd(modules []string) {
	stdCache.mu.Lock()
	root := stdCache.root
	stdCache.mu.Unlock()
	useEmbedded := embeddedEnabled()
	if root == "" && !useEmbedded {
		return
	}
	stdCache.once.Do(func() {
		if root != "" {
			registerHead(root)
		}
		// The embedded snapshot first (stdsnap.go): it needs no cache and
		// no compiler identity.
		if useEmbedded && installEmbedded() {
			return
		}
		if root == "" {
			return
		}
		compiler, err := compilerIdentity()
		if err != nil {
			return
		}
		stdCache.mu.Lock()
		stdCache.compiler = compiler
		stdCache.mu.Unlock()
		if !reusable(compiler) {
			return
		}
		if len(modules) > 0 {
			path := snapshotPath(root, compiler, moduleSnapshotKey(compiler, modules))
			stdCache.mu.Lock()
			stdCache.modules = path
			stdCache.mu.Unlock()
			if installSnapshot(path) {
				return
			}
		}
		path := snapshotPath(root, compiler, stdSnapshotKey(compiler))
		if installSnapshot(path) {
			return
		}
		data, err := snapshot.ExportStd()
		if err != nil {
			return
		}
		writeSnapshot(root, path, data)
	})
}

// registerHead records this compiler as a live head of the store at root
// for the rest of the process (store.SetSelf): its identity, its
// executable, and the releases and patches its lock ports, which name its
// shared IR compiler and its managed release. A process-scoped identity
// keeps nothing in the store, so it records nothing.
func registerHead(root string) {
	compiler, err := compilerIdentity()
	if err != nil || !reusable(compiler) {
		return
	}
	releases, patches := toolchain.LockPorts()
	exe, _ := os.Executable()
	_ = store.SetSelf(root, store.Head{Identity: compiler, Exe: exe, Patches: patches, Releases: releases})
}

// installSnapshot installs the snapshot at path and reports whether it
// did. The open file stays with the installed snapshot, which reads a std
// package's segment from it on the package's first import (CHK1c): the
// process holds only what its imports reach, never the whole file. A
// rename that replaces the cache file later leaves this file unchanged.
func installSnapshot(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	info, err := f.Stat()
	if err == nil && snapshot.InstallStd(f, info.Size()) == nil {
		return true
	}
	_ = f.Close()
	return false
}

// preparedCompilerIdentity shares the producer already acquired for the std
// key with the emission key. With the cache off, Build keeps its lazy acquire.
func preparedCompilerIdentity() string {
	stdCache.mu.Lock()
	defer stdCache.mu.Unlock()
	if stdCache.root == "" {
		return ""
	}
	return stdCache.compiler
}

// reusable reports a compiler identity that names the compiler's bytes; a
// process-scoped identity names one process, whose snapshot no later
// process may read.
func reusable(compiler string) bool {
	return len(compiler) > 7 && compiler[:7] == "sha256:"
}

// stdSnapshotKey is the file name of the snapshot: the digest of the
// snapshot format and the compiler's identity. The identity is reusable
// (reusable) only when it is the digest of the compiler's bytes, and those
// bytes embed every std package's sources, so the identity keys std too.
func stdSnapshotKey(compiler string) string {
	h := sha256.New()
	fmt.Fprintf(h, "ergo-std-snapshot-2\x00%d:%s", len(compiler), compiler)
	return hex.EncodeToString(h.Sum(nil))
}

// moduleSnapshotKey is the file name of the snapshot of std and the module
// packages of segment keys modules, in any order.
func moduleSnapshotKey(compiler string, modules []string) string {
	sorted := slices.Sorted(slices.Values(modules))
	h := sha256.New()
	fmt.Fprintf(h, "ergo-module-snapshot-1\x00%d:%s", len(compiler), compiler)
	for _, m := range sorted {
		fmt.Fprintf(h, "\x00%d:%s", len(m), m)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// writeModuleSnapshot writes the snapshot of std and the checked module
// packages pkgs (segment keys keys, in dependency order) as the snapshot of
// the program whose segment keys are modules, when the first check of this
// process looked for that snapshot and missed it.
func writeModuleSnapshot(modules []string, pkgs []*check.Package, keys []string) {
	stdCache.mu.Lock()
	root, compiler, want := stdCache.root, stdCache.compiler, stdCache.modules
	stdCache.mu.Unlock()
	if root == "" || !reusable(compiler) {
		return
	}
	path := snapshotPath(root, compiler, moduleSnapshotKey(compiler, modules))
	if path != want {
		return
	}
	data, err := snapshot.ExportSnapshot(pkgs, keys)
	if err != nil {
		return
	}
	writeSnapshot(root, path, data)
}

// snapshotPath is where the snapshot of key, written by the compiler of
// identity compiler, lives under root: in the folder of that compiler's
// tag (store.Tag), so the store tells a live tool's snapshots from a gone
// one's by the folder alone (STORE-EVICTION). The key still names the
// compiler: a snapshot is the checker's tables, and only the compiler's
// bytes name the checker that made them.
func snapshotPath(root, compiler, key string) string {
	return filepath.Join(root, "std", store.Tag(compiler), key+".snap")
}

// writeSnapshot writes data as the snapshot at path, one name of the
// store's content file of those bytes (store.WriteShared), so tools whose
// identities differ and whose checked tables do not keep one copy
// (measured on the workbox, 2026-11-29: 167 snapshots written since
// 2026-11-22 held 100 contents; 25 of them one 40 MB content). The name
// appears by one rename, so a reader sees the whole snapshot or none, and
// a failure leaves no name. The bytes the store grew by go to its ledger,
// which evicts past the cap (store.Wrote).
func writeSnapshot(root, path string, data []byte) {
	grew, _ := store.WriteShared(filepath.Join(root, "std", "content"), path, data)
	store.Wrote(root, grew)
}
