package stage

import (
	"encoding/json"
	"os"
	"sync"

	"ergo.local/prototype/internal/opcount"
)

// RegionsVariable names the file a command writes its regions to, as
// ERGO_STAGE_REPORT names its counters' file; unset, a command records no
// region and Cell does nothing.
//
// The regions file is the one format every Ergo build route writes (the Go
// host's here; the Ergo-written native route later): a JSON object
//
//	{"events": ["instructions", "cache-misses"],
//	 "start": [I, M],
//	 "records": [{"seq": 0, "cell": "residual", "begin": [I, M], "end": [I, M]},
//	             {"seq": 1, "cell": "front", ...}, ...],
//	 "final": [I, M],
//	 "error": "..."}
//
// Every number is a reading of the tree counter the measuring process
// handed over (opcount.TreeVariable), one an event. start is the reading
// as the command's process began recording, final the one as it wrote the
// file. The records tile the span between them, in the order the regions
// ran: seq counts from 0 with no gap, the first record begins at start,
// each next one exactly where the one before it ended, and the last ends
// at final. So a reader can refuse a lost or a duplicated record
// (scripts/buildcost native's conservation). The first region is the
// residual's (CellResidual) until the command names a cell.
//
// error, when present, says why the regions are not counted (no counter
// handed over, a reading failed): a reader refuses such a file.
const RegionsVariable = "ERGO_STAGE_REGIONS"

// The cells a build's regions are named by (architecture.md, Build
// budgets): the front (load, parse, check), the backend (lowering and
// code generation), the link, the write of the outputs, and the residual:
// the work in none of them (the process's start and exit, a command's own
// set-up).
const (
	CellFront    = "front"
	CellBackend  = "backend"
	CellLink     = "link"
	CellWrite    = "write"
	CellResidual = "residual"
)

// Regions is the content of a regions file.
type Regions struct {
	Events  []string `json:"events"`
	Start   []uint64 `json:"start,omitempty"`
	Records []Record `json:"records"`
	Final   []uint64 `json:"final,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// Record is one region: its cell and the tree counter's readings at its
// start and its end.
type Record struct {
	Seq   int      `json:"seq"`
	Cell  string   `json:"cell"`
	Begin []uint64 `json:"begin"`
	End   []uint64 `json:"end"`
}

// recorder holds the process's regions; nil when RegionsVariable is
// unset, so Cell costs one comparison.
type recorder struct {
	mu      sync.Mutex
	path    string
	counter *opcount.Tree
	regions Regions
	open    *Record
}

var regions = newRecorder(os.Getenv(RegionsVariable), os.Getenv(opcount.TreeVariable))

func newRecorder(path, fds string) *recorder {
	if path == "" {
		return nil
	}
	r := &recorder{path: path, regions: Regions{Records: []Record{}}}
	if fds == "" {
		r.regions.Error = opcount.TreeVariable + " is unset: no tree counter was handed over"
		return r
	}
	c, err := opcount.InheritTree(fds)
	if err != nil {
		r.regions.Error = err.Error()
		return r
	}
	r.counter = c
	for _, e := range c.Events() {
		r.regions.Events = append(r.regions.Events, e.String())
	}
	r.regions.Start = r.read()
	r.begin(CellResidual, r.regions.Start)
	return r
}

// Cell ends the region that runs and starts one of cell: the work from
// here to the next Cell, or to WriteRegions, is cell's.
func Cell(cell string) {
	if regions != nil {
		regions.cell(cell)
	}
}

func (r *recorder) cell(cell string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.read()
	r.close(now)
	r.begin(cell, now)
}

func (r *recorder) begin(cell string, now []uint64) {
	if now != nil {
		r.open = &Record{Seq: len(r.regions.Records), Cell: cell, Begin: now}
	}
}

// read is the counter's reading, or nil after recording why there is none.
func (r *recorder) read() []uint64 {
	if r.counter == nil || r.regions.Error != "" {
		return nil
	}
	now, err := r.counter.Read()
	if err != nil {
		r.regions.Error = err.Error()
		return nil
	}
	return now
}

func (r *recorder) close(now []uint64) {
	if r.open != nil && now != nil {
		r.open.End = now
		r.regions.Records = append(r.regions.Records, *r.open)
	}
	r.open = nil
}

// WriteRegions ends the region that runs and writes the regions to the
// file RegionsVariable names, replacing it; it does nothing when the
// variable is unset. A command calls it once, as it exits.
func WriteRegions() error {
	if regions == nil {
		return nil
	}
	return regions.write()
}

func (r *recorder) write() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.regions.Final = r.read()
	r.close(r.regions.Final)
	data, err := json.Marshal(r.regions)
	if err != nil {
		return err
	}
	return os.WriteFile(r.path, append(data, '\n'), 0o644)
}
