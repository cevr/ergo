// Package stage counts the compiler's work by stage (compile-speed plan
// CS0): files read and parsed, packages checked, modules lowered, Go
// actions run and reused, processes started, bytes hashed and written.
// The counters are process-wide and only ever grow; a command writes them,
// with the checker's std work (check.WorkDone), to the file that
// ERGO_STAGE_REPORT names (sketchfront.WriteStageReport). They count work,
// never time: a receipt or a test compares counts, which are the same on
// any host.
package stage

import "sync/atomic"

// Counter is one stage counter.
type Counter int

const (
	// FilesRead and BytesRead count the source inputs read from disk:
	// .ergo files, ergo.mod, go.mod, bindings and embedded assets.
	FilesRead Counter = iota
	BytesRead
	// FilesParsed and BytesParsed count the program's own .ergo files
	// parsed; std's are in check.Work.
	FilesParsed
	BytesParsed
	// PackagesChecked counts the program's own packages checked, and
	// DeclsChecked their top-level declarations; std's are in check.Work.
	PackagesChecked
	DeclsChecked
	// ModulesLowered counts the emitted Go modules lowered, GoBytesLowered
	// their lowered Go bytes, and ModulesReused the emitted modules taken
	// from the emission cache.
	ModulesLowered
	GoBytesLowered
	ModulesReused
	// BytesHashed counts the bytes hashed into an emission key.
	BytesHashed
	// GoCompiles and GoCompilesReused count the direct path's package
	// compile actions run and taken from its action store; Links and
	// LinksReused its link actions.
	GoCompiles
	GoCompilesReused
	Links
	LinksReused
	// GoCommands counts go command runs (go build, go env, go list).
	GoCommands
	// Processes counts every process the compiler started: Go tools, go
	// commands and the programs it runs.
	Processes
	// BytesWritten counts the bytes of executables and emitted files
	// written.
	BytesWritten
	// OutputsPlaced counts the executables placed at an output path (a hard
	// link or a copy of the store's blob).
	OutputsPlaced
	// StdExports counts the standard archives the direct path took from the
	// go command (go list -export) for a plan: each one a compile, unless
	// Go's build cache held it. A plan whose archives come from a pin set
	// (internal/pinset) takes none.
	StdExports
	// BaseImages counts the base images a test build linked (the direct
	// path's direct_base.go); the program's own link against one is a link.
	BaseImages
	// UserLinkBytes counts the bytes the user links against a base image
	// wrote (the patched linker's -ergostats): the program's module and five
	// words, never the image, which each executable shares as a clone.
	UserLinkBytes
	// LayerImages counts the layers of the program's unchanged packages a
	// test build linked on a base image (direct_base.go, FT11e).
	LayerImages
	// UserLinkPackages counts the packages the user links against an image
	// loaded (the patched linker's -ergostats): the packages the image
	// lacks, never the image's.
	UserLinkPackages
	// UserLinkRSS sums the peak resident bytes of the user links against
	// an image (FT11g: each runs with the collector off up to a memory
	// limit); 0 where the host does not say.
	UserLinkRSS
	numCounters
)

// names are the counters' names in a report, in Counter order.
var names = [numCounters]string{
	"files_read", "bytes_read", "files_parsed", "bytes_parsed",
	"packages_checked", "decls_checked",
	"modules_lowered", "go_bytes_lowered", "modules_reused",
	"bytes_hashed",
	"go_compiles", "go_compiles_reused", "links", "links_reused",
	"go_commands", "processes", "bytes_written", "outputs_placed", "std_exports", "base_images", "user_link_bytes", "layer_images", "user_link_packages", "user_link_rss",
}

var counts [numCounters]atomic.Int64

// Add adds n to counter c.
func Add(c Counter, n int64) { counts[c].Add(n) }

// Get is counter c's value.
func Get(c Counter) int64 { return counts[c].Load() }

// Snapshot is every counter by its report name.
func Snapshot() map[string]int64 {
	out := make(map[string]int64, numCounters)
	for c := range numCounters {
		out[names[c]] = counts[c].Load()
	}
	return out
}

// Reset sets every counter to zero: a test's fresh process.
func Reset() {
	for c := range numCounters {
		counts[c].Store(0)
	}
}
