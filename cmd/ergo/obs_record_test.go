package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/linked/obs"
	"github.com/cevr/ergo/internal/profmd"
)

// TestRecordExportsPprof is NB-PROFILER's Done line through the command
// line: `ergo record examples/native-hot` builds the example on the native
// route and samples it, `ergo query <rec> hotspots` names hot.Spin first,
// and the pprof export is profile.proto that internal/profmd (a reader
// written apart from compiler/obs's encoder) reads back with hot.Spin
// holding the most sampled instructions. The law ProfileRoundTrips reads
// the export with compiler/obs's own decoder, so it cannot catch a field
// both sides agree on wrongly; this test can.
//
// It runs a program because a sampled run is the thing under test; the
// program is native-hot's, built by the native route (no Go binary), which
// allocates nothing. It needs the C compiler and a kernel that opens
// sampled user-instruction counters, and skips without them.
func TestRecordExportsPprof(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	example, err := filepath.Abs("../../examples/native-hot")
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		out, err := obs.Run(context.Background(), args)
		if err != nil {
			t.Fatalf("ergo %v: %v", args, err)
		}
		if out[0] == "4" && strings.Contains(out[2]+out[1], "NoCounter") {
			t.Skipf("this host opens no sampled counter: %s", out[2])
		}
		if out[0] != "0" {
			t.Fatalf("ergo %v: status %s\n%s%s", args, out[0], out[1], out[2])
		}
		return out[1]
	}
	rec := regexp.MustCompile(`(?m)^id: (rec_[a-z0-9]+)$`).FindStringSubmatch(run("record", example))
	if rec == nil {
		t.Fatal("ergo record named no recording")
	}
	hot := run("query", rec[1], "hotspots")
	first := regexp.MustCompile(`(?m)^hotspot (\S+) (\S+)`).FindStringSubmatch(hot)
	if first == nil || first[1] != "nativehot/hot.Spin" || !strings.HasPrefix(first[2], "hot.ergo:") {
		t.Fatalf("hotspots do not name nativehot/hot.Spin first at its position in hot.ergo (the native route's .ergo_obs and line tables):\n%s", hot)
	}
	file := regexp.MustCompile(`(?m)^file (\S+) `).FindStringSubmatch(run("query", rec[1], "pprof"))
	if file == nil {
		t.Fatal("ergo query pprof wrote no file")
	}
	data, err := os.ReadFile(file[1])
	if err != nil {
		t.Fatal(err)
	}
	p, err := profmd.ParseProfile(data)
	if err != nil {
		t.Fatalf("profmd does not read the export: %v", err)
	}
	if len(p.SampleType) != 2 || p.SampleType[0].Type != "samples" || p.SampleType[1].Type != "instructions" {
		t.Fatalf("sample types %+v, want samples and instructions", p.SampleType)
	}
	names := map[uint64]string{}
	for _, f := range p.Function {
		names[f.ID] = f.Name
	}
	leaf := map[uint64]string{}
	for _, l := range p.Location {
		if len(l.Line) > 0 {
			leaf[l.ID] = names[l.Line[0].FunctionID]
		}
	}
	flat := map[string]int64{}
	for _, s := range p.Sample {
		if len(s.LocationID) > 0 && len(s.Value) == 2 {
			flat[leaf[s.LocationID[0]]] += s.Value[1]
		}
	}
	top := ""
	for name, v := range flat {
		if top == "" || v > flat[top] {
			top = name
		}
	}
	if top != "nativehot/hot.Spin" {
		t.Fatalf("the export's most sampled function is %q, want nativehot/hot.Spin (flat %v)", top, flat)
	}
}
