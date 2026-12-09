// Package runtimefiles (directory runtime) owns the one embed of the Go
// runtime that lowered Ergo programs link: the packages runtime/rt and
// runtime/v1. The lowering copies these files into every emitted module,
// beside the generated main package, so a program needs no module download
// and its build key covers these exact bytes. runtime/v1's Source reads
// from here; no other package embeds runtime sources for emission.
//
// Files returns the files of the packages an emitted module imports and of
// every runtime package they import, so the emitted tree builds alone.
//
// Prior art: Gleam ships prelude.mjs and ReScript its runtime modules
// beside generated code; Go's own toolchain embeds the sources it copies
// into a vendor or work tree as files, not as a download.
package runtimefiles

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"sync"
)

//go:embed rt/alone.go rt/budget.go rt/carrier.go rt/cause.go rt/clock.go rt/doc.go rt/gocontext.go rt/handle.go rt/held.go rt/idle.go rt/machine.go rt/regions.go rt/run.go rt/sched.go rt/sched_explore.go rt/sched_live.go rt/scope.go rt/stall.go rt/task.go rt/tasks.go rt/text.go rt/timeout.go rt/trace.go rt/values.go
//go:embed v1/actor.go v1/actor_host.go v1/actor_recover.go v1/actor_trace.go v1/mailbox.go v1/trace.go v1/wide.go
//go:embed rt/rttrace/encode.go rt/rttrace/jsonl.go rt/rttrace/rttrace.go
//go:embed v1/context.go v1/data.go v1/deadline.go v1/defect.go v1/exit.go v1/explore_conform.go v1/explore_off.go v1/explore_on.go v1/queue.go v1/runtime.go v1/sealed.go v1/task.go v1/text.go
//go:embed v1/host.go v1/testhost.go v1/term.go v1/term_unix.go v1/term_linux.go v1/term_darwin.go
//go:embed v1/http/http.go v1/http/http_engine.go v1/http/http_engine_fast.go v1/http/http_peer.go v1/http/http_peer_bsd.go v1/http/http_peer_linux.go v1/http/http_peer_other.go v1/http/http_client.go v1/http/http_network.go v1/rpc/rpc.go
//go:embed v1/embed.go v1/leaves.go
//go:embed v1/atomic.go v1/fuse.go
//go:embed v1/shadow/shadow.go
//go:embed v1/sql/sql.go
//go:embed v1/civil.go v1/collections.go v1/intmap.go
//go:embed v1/time.go v1/timetext.go v1/timeappend.go v1/tzdata.go v1/tzhost.go v1/wire.go v1/json.go v1/json_append.go v1/json_bytes.go v1/toml.go
//go:embed v1/gotrace_on.go v1/gotrace_off.go obs/obs.go
//go:embed v1/sync.go v1/set.go v1/script.go v1/shrink.go v1/hook.go v1/allocs.go v1/evidence.go v1/sometimes.go
//go:embed v1/path.go v1/numbers.go v1/goerror.go v1/goreads.go v1/goarg.go v1/gocall.go v1/gocallback.go
//go:embed v1/view.go v1/guard.go v1/guard_unix.go v1/guard_other.go v1/cguard.go v1/cguard_unix.go v1/cguard_other.go
//go:embed v1/digest/digest.go v1/digest/keyed.go v1/csv/csv.go v1/rand/rand.go v1/gofmt/gofmt.go v1/hostwalk/hostwalk.go
//go:embed v1/profile/profile.go v1/profile/profile_linux.go v1/profile/profile_other.go
//go:embed v1/hostfs/hostfs.go v1/hostfs/getfsstat_darwin.go v1/hostfs/getfsstat_other.go v1/hostfs/statfs_linux.go v1/hostfs/statfs_darwin.go
//go:embed v1/exec/exec.go v1/exec/exec_confine.go v1/exec/exec_exit_kqueue.go v1/exec/exec_exit_linux.go v1/exec/exec_pty.go v1/exec/exec_pty_bsd_other.go v1/exec/exec_pty_darwin.go v1/exec/exec_pty_kqueue.go v1/exec/exec_pty_linux.go v1/exec/exec_pty_mem.go v1/exec/exec_pty_other.go v1/exec/exec_pty_unix.go v1/exec/exec_start.go v1/exec/exec_sandbox_linux.go v1/exec/exec_sandbox_other.go
//go:embed explore/explore.go explore/live.go
//go:embed testgen/classes.go testgen/near.go testgen/stream.go
//go:embed v1/moves.go v1/static.go v1/owned.go v1/unchecked.go v1/exits.go v1/strbuf.go
//go:embed v1/redacted/redacted.go v1/redacted/redacted_text.go v1/config_names.go v1/toml_encode.go
//go:embed explore/sched/dfs.go explore/sched/minimize.go explore/sched/pct.go explore/sched/sched.go explore/sched/token.go explore/sched/worker.go
//go:embed rt/mapfault.go rt/pace.go rt/gcknobs.go rt/seed.go rt/readsmall.go rt/readsmall_other.go rt/park.go rt/park_stock.go rt/park_word.go rt/waiter.go
//go:embed v1/lineage.go v1/mapfile_unix.go v1/mapped.go v1/stdout.go v1/ui_args.go
//go:embed v1/exec/exec_unix.go v1/net/net.go v1/net/loopback.go v1/net/unix.go v1/net/unix_other.go v1/net/unix_unix.go
//go:embed rt/group.go v1/buffer.go v1/heap.go v1/term_bsd.go v1/unsupported_os.go v1/exec/exec_spawn.go v1/exec/exec_spawn_darwin.go v1/exec/exec_spawn_linux.go v1/exec/exec_spawn_other.go v1/http/http_local.go v1/http/http_query.go
//go:embed v1/exchange_darwin.go v1/exchange_linux.go v1/exchange_linux_amd64.go v1/exchange_linux_arm64.go v1/exchange_other.go
//go:embed tzdata/tzdata.go tzdata/zones.bin
//go:embed v1/self.go v1/signal/signal.go v1/signal/term.go v1/process/process.go v1/process/process_linux.go v1/process/process_other.go v1/process/process_worker.go v1/trees.go v1/fs.go v1/fs_clone_linux.go v1/fs_clone_darwin.go v1/fs_clone_other.go v1/fs_entry.go v1/fs_entry_atim.go v1/fs_entry_timespec.go v1/fs_entry_other.go v1/fs_own.go v1/fs_own_linux.go v1/fs_own_other.go v1/fs_page.go v1/fs_page_linux.go v1/fs_page_other.go v1/fs_raw.go v1/fs_scan.go v1/fs_scan_darwin.go v1/fs_scan_linux.go v1/fs_scan_linux_amd64.go v1/fs_scan_linux_arm64.go v1/fs_scan_linux_other.go v1/fs_scan_other.go v1/bounded.go v1/bounded_linux.go v1/bounded_darwin.go v1/bounded_other.go v1/digest/stream.go v1/exec/exec_replace_unix.go
var sources embed.FS

// Module is the path of the runtime's Go module, which an emitted module
// requires and replaces with the copied tree.
const Module = "github.com/cevr/ergo"

// pkg is one runtime package: its directory under runtime/, the files of it
// that an emitted module holds, and the runtime packages it imports.
type pkg struct {
	files   []string
	imports []string
}

// packages are the runtime packages, by import path relative to Module.
// The list of files is every non-test file of the directory except those
// that serve only the compiler (runtime/v1/files.go and files_gen.go); a test keeps both
// lists and the imports equal to the directories.
var packages = sync.OnceValue(func() map[string]pkg {
	return map[string]pkg{
		"runtime/testgen": {files: []string{"classes.go", "near.go", "stream.go"}},
		"runtime/explore": {
			files: []string{"explore.go", "live.go"},
		},
		"runtime/rt": {
			files: []string{"alone.go", "budget.go", "carrier.go", "cause.go", "clock.go", "doc.go", "gcknobs.go", "gocontext.go", "group.go", "handle.go", "held.go", "idle.go", "machine.go", "mapfault.go", "pace.go", "park.go", "park_stock.go", "park_word.go", "readsmall.go", "readsmall_other.go", "regions.go", "run.go", "sched.go", "sched_explore.go", "sched_live.go", "scope.go", "seed.go", "stall.go", "task.go", "tasks.go", "text.go", "timeout.go", "trace.go", "values.go", "waiter.go"},
		},
		"runtime/v1": {
			files:   []string{"actor.go", "actor_host.go", "actor_recover.go", "actor_trace.go", "allocs.go", "atomic.go", "bounded.go", "bounded_darwin.go", "bounded_linux.go", "bounded_other.go", "buffer.go", "cguard.go", "cguard_other.go", "cguard_unix.go", "civil.go", "collections.go", "config_names.go", "context.go", "data.go", "deadline.go", "defect.go", "embed.go", "evidence.go", "exchange_darwin.go", "exchange_linux.go", "exchange_linux_amd64.go", "exchange_linux_arm64.go", "exchange_other.go", "exit.go", "exits.go", "explore_conform.go", "explore_off.go", "explore_on.go", "fs.go", "fs_clone_darwin.go", "fs_clone_linux.go", "fs_clone_other.go", "fs_entry.go", "fs_entry_atim.go", "fs_entry_other.go", "fs_entry_timespec.go", "fs_own.go", "fs_own_linux.go", "fs_own_other.go", "fs_page.go", "fs_page_linux.go", "fs_page_other.go", "fs_raw.go", "fs_scan.go", "fs_scan_darwin.go", "fs_scan_linux.go", "fs_scan_linux_amd64.go", "fs_scan_linux_arm64.go", "fs_scan_linux_other.go", "fs_scan_other.go", "fuse.go", "goarg.go", "gocall.go", "gocallback.go", "goerror.go", "goreads.go", "gotrace_off.go", "gotrace_on.go", "guard.go", "guard_other.go", "guard_unix.go", "heap.go", "hook.go", "host.go", "intmap.go", "json.go", "json_append.go", "json_bytes.go", "leaves.go", "lineage.go", "mailbox.go", "mapfile_unix.go", "mapped.go", "moves.go", "numbers.go", "owned.go", "path.go", "queue.go", "runtime.go", "script.go", "sealed.go", "self.go", "set.go", "shrink.go", "sometimes.go", "static.go", "stdout.go", "strbuf.go", "sync.go", "task.go", "term.go", "term_bsd.go", "term_darwin.go", "term_linux.go", "term_unix.go", "testhost.go", "text.go", "time.go", "timeappend.go", "timetext.go", "toml.go", "toml_encode.go", "trace.go", "trees.go", "tzdata.go", "tzhost.go", "ui_args.go", "unchecked.go", "unsupported_os.go", "view.go", "wide.go", "wire.go"},
			imports: []string{"runtime/explore/sched", "runtime/obs", "runtime/rt", "runtime/rt/rttrace", "runtime/tzdata"},
		},
		// std tz/iana's copy of the IANA zone database: runtime/v1 imports it,
		// and its index has no package initializer, so Go's linker drops the
		// copy from a program that never calls tz/iana.
		"runtime/tzdata": {
			files: []string{"tzdata.go", "zones.bin"},
		},
		// Go's tracer and pprof labels for the task tree: the --go-trace
		// build's runtime/v1 imports it (gotrace_on.go).
		"runtime/obs": {
			files:   []string{"obs.go"},
			imports: []string{"runtime/rt"},
		},
		// The schedule explorer's strategies and worker transport: the
		// explored build's runtime/v1 imports it (explore_on.go).
		"runtime/explore/sched": {
			files: []string{"dfs.go", "minimize.go", "pct.go", "sched.go", "token.go", "worker.go"},
		},
		// The leaves of runtime/v1: each brings Go packages of its own (and
		// their init tasks, which the Go linker keeps for every imported
		// package), so only a program that calls one imports it (binsize BS1).
		"runtime/v1/csv": {
			files: []string{"csv.go"},
		},
		// fmt and reflect: a test build's rewrite shadow (LF6c), which no run
		// build imports.
		"runtime/v1/shadow": {
			files: []string{"shadow.go"},
		},
		"runtime/v1/digest": {
			files: []string{"digest.go", "keyed.go", "stream.go"},
		},
		"runtime/v1/gofmt": {
			files:   []string{"gofmt.go"},
			imports: []string{"runtime/rt"},
		},
		"runtime/v1/hostwalk": {
			files:   []string{"hostwalk.go"},
			imports: []string{"runtime/rt"},
		},
		"runtime/v1/exec": {
			files:   []string{"exec.go", "exec_confine.go", "exec_exit_kqueue.go", "exec_exit_linux.go", "exec_pty.go", "exec_pty_bsd_other.go", "exec_pty_darwin.go", "exec_pty_kqueue.go", "exec_pty_linux.go", "exec_pty_mem.go", "exec_pty_other.go", "exec_pty_unix.go", "exec_replace_unix.go", "exec_sandbox_linux.go", "exec_sandbox_other.go", "exec_spawn.go", "exec_spawn_darwin.go", "exec_spawn_linux.go", "exec_spawn_other.go", "exec_start.go", "exec_unix.go"},
			imports: []string{"runtime/rt", "runtime/v1"},
		},
		// os/exec and bufio: std process's child, its memory-limit wrapper
		// and its test worker, which run in the leaf's init (HELLO-SIZE).
		"runtime/v1/process": {
			files:   []string{"process.go", "process_linux.go", "process_other.go", "process_worker.go"},
			imports: []string{"runtime/rt", "runtime/v1"},
		},
		// os/signal: std signal's Watch and Unwatch and std term's key
		// read, which watches the window's size (HELLO-SIZE).
		"runtime/v1/signal": {
			files:   []string{"signal.go", "term.go"},
			imports: []string{"runtime/rt", "runtime/v1"},
		},
		// database/sql and reflect: std sql's Host (wf10 TX1).
		"runtime/v1/sql": {
			files:   []string{"sql.go"},
			imports: []string{"runtime/rt"},
		},
		"runtime/v1/rand": {
			files: []string{"rand.go"},
		},
		// perf_event_open: std profile's counter tree and sampler.
		"runtime/v1/profile": {
			files:   []string{"profile.go", "profile_linux.go", "profile_other.go"},
			imports: []string{"runtime/rt"},
		},
		// Go's net: std net's sockets and memory pipe, and the Listener std
		// http serves.
		"runtime/v1/net": {
			files:   []string{"loopback.go", "net.go", "unix.go", "unix_other.go", "unix_unix.go"},
			imports: []string{"runtime/rt", "runtime/v1"},
		},
		// A file's metadata as values: os's Stat, Lstat and ReadDir are bound
		// to it (HOST-ROW-3). Plain Go, bound as any Go package is, not a leaf
		// of bodies (v1.Owns).
		"runtime/v1/hostfs": {
			files: []string{"getfsstat_darwin.go", "getfsstat_other.go", "hostfs.go", "statfs_darwin.go", "statfs_linux.go"},
		},
		// net/http links fmt, reflect, crypto/tls and encoding/* (binsize BS8).
		"runtime/v1/http": {
			files:   []string{"http.go", "http_client.go", "http_engine.go", "http_engine_fast.go", "http_local.go", "http_network.go", "http_peer.go", "http_peer_bsd.go", "http_peer_linux.go", "http_peer_other.go", "http_query.go"},
			imports: []string{"runtime/rt", "runtime/v1", "runtime/v1/net"},
		},
		// fmt and log/slog: Redacted's Format and LogValue (binsize BS8).
		"runtime/v1/redacted": {
			files: []string{"redacted.go", "redacted_text.go"},
		},
		// encoding/json and net/http (binsize BS8).
		"runtime/v1/rpc": {
			files:   []string{"rpc.go"},
			imports: []string{"runtime/rt", "runtime/v1", "runtime/v1/http"},
		},
		"runtime/rt/rttrace": {
			files:   []string{"encode.go", "jsonl.go", "rttrace.go"},
			imports: []string{"runtime/rt"},
		},
	}
})

// File is one runtime source file, at its slash-separated path relative to
// the runtime module's root, such as runtime/rt/task.go.
type File struct {
	Path string
	Data []byte
}

// Files returns the files of each named runtime package (an import path
// relative to Module, such as runtime/v1) and of every runtime package it
// imports, transitively, sorted by path. Each Data is a fresh copy.
func Files(imports ...string) ([]File, error) {
	need := map[string]bool{}
	var visit func(string) error
	visit = func(path string) error {
		if need[path] {
			return nil
		}
		p, ok := packages()[path]
		if !ok {
			return fmt.Errorf("runtimefiles: %s is not a runtime package", path)
		}
		need[path] = true
		for _, dep := range p.imports {
			if err := visit(dep); err != nil {
				return err
			}
		}
		return nil
	}
	for _, path := range imports {
		if err := visit(path); err != nil {
			return nil, err
		}
	}
	var files []File
	for path := range need {
		for _, name := range packages()[path].files {
			data, err := sources.ReadFile(path[len("runtime/"):] + "/" + name)
			if err != nil {
				return nil, fmt.Errorf("runtimefiles: %s/%s is not embedded: %w", path, name, err)
			}
			files = append(files, File{Path: path + "/" + name, Data: data})
		}
	}
	slices.SortFunc(files, func(a, b File) int {
		if a.Path < b.Path {
			return -1
		}
		if a.Path > b.Path {
			return 1
		}
		return 0
	})
	return files, nil
}

// Package returns the embedded files of one runtime package directory, such
// as "v1", as a file system rooted at that directory.
func Package(dir string) fs.FS {
	sub, err := fs.Sub(sources, dir)
	if err != nil {
		panic("runtimefiles: " + err.Error())
	}
	return sub
}
