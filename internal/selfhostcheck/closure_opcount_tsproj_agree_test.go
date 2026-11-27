package selfhostcheck

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"ergo.local/prototype/internal/genmark"
	"ergo.local/prototype/internal/opcount"
	"ergo.local/prototype/internal/proclimit"
	"ergo.local/prototype/internal/testinputs"
	"ergo.local/prototype/internal/testwait"
	"ergo.local/prototype/internal/tsproj"
)

// TestCompilerClosureOpcountTsprojLawsRun runs the pure-Ergo tests and laws of
// compiler/genmark, compiler/opcount, compiler/closure, compiler/tsproj, and
// compiler/cmd/cotdump under ERGO_FALLBACK=off.
func TestCompilerClosureOpcountTsprojLawsRun(t *testing.T) {
	needsBuild(t)
	t.Setenv("ERGO_FALLBACK", "off")
	runCompilerLaws(t, "./genmark")
	runCompilerLaws(t, "./opcount")
	runCompilerLaws(t, "./closure")
	runCompilerLaws(t, "./tsproj")
	runCompilerLaws(t, "./cmd/cotdump")
}

// TestCompilerClosureOpcountTsprojAgrees verifies differential parity between
// pure-Ergo compiler/{genmark,opcount,closure,tsproj} (via cmd/cotdump) and
// Go internal/{genmark,opcount,testinputs,closure,tsproj}.
func TestCompilerClosureOpcountTsprojAgrees(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	ergo := ergoCLI(t, ctx)
	dump := filepath.Join(t.TempDir(), "cotdump")
	if out, err := runCompiler(t, ctx, ergo, "build", "-o", dump, "./cmd/cotdump"); err != nil {
		t.Fatalf("ergo build ./cmd/cotdump: %v\n%s", err, out)
	}
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	stdDir := filepath.Join(repoRoot(), "internal", "sketch", "std")

	t.Run("genmark", func(t *testing.T) {
		agreeGenmark(t, ctx, dump, limit)
	})

	t.Run("opcount", func(t *testing.T) {
		agreeOpcount(t, ctx, dump, limit)
	})

	t.Run("closure", func(t *testing.T) {
		agreeClosure(t, ctx, dump, limit)
	})

	t.Run("tsproj", func(t *testing.T) {
		agreeTsproj(t, ctx, dump, limit, stdDir)
	})
}

func runCotDump(t *testing.T, ctx context.Context, dump string, limit uint64, req any) string {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "req.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, dump, p)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := proclimit.Run(cmd, limit); err != nil {
		t.Fatalf("cotdump: %v\n%s", err, stderr.String())
	}
	return stdout.String()
}

type cotMarker struct {
	Kind      string   `json:"kind"`
	Generator string   `json:"generator"`
	Contract  string   `json:"contract"`
	Digest    string   `json:"digest"`
	Subjects  []string `json:"subjects"`
}

type cotRespParse struct {
	Kind      string   `json:"kind"`
	Generator string   `json:"generator"`
	Contract  string   `json:"contract"`
	Digest    string   `json:"digest"`
	Subjects  []string `json:"subjects"`
	Found     bool     `json:"found"`
	Held      bool     `json:"held"`
	Err       string   `json:"err"`
}

func agreeGenmark(t *testing.T, ctx context.Context, dump string, limit uint64) {
	t.Helper()
	parseCases := []string{
		"kind contracts\ngenerator apigen\nsubject app.API\ncontract API\ndigest deadbeef\n",
		"kind cli\ngenerator cligen\nsubject one.Cmd\nsubject two.Cmd\ndigest 0123abcd\n",
		"kind rpc\ngenerator rpcgen\n",
		"kind contracts\ngenerator apigen\ncontract A\ncontract B\ndigest ff\n",
		"unknown field\ndigest ff\n",
	}
	for i, text := range parseCases {
		goM, goErr := genmark.Parse(text)
		raw := runCotDump(t, ctx, dump, limit, map[string]any{
			"mode": "genmark_parse",
			"text": text,
		})
		var got cotRespParse
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatalf("case %d decode: %v\n%s", i, err, raw)
		}
		if (goErr != nil) != (got.Err != "") {
			t.Fatalf("parse[%d] error mismatch: goErr=%v ergoErr=%q", i, goErr, got.Err)
		}
		if goErr == nil {
			if got.Kind != goM.Kind || got.Generator != goM.Generator || got.Contract != goM.Contract || got.Digest != goM.Digest || !slicesEqual(got.Subjects, goM.Subjects) {
				t.Fatalf("parse[%d] mismatch:\n go: %#v\n ergo: %#v", i, goM, got)
			}
			ergoText := runCotDump(t, ctx, dump, limit, map[string]any{
				"mode":   "genmark_text",
				"marker": cotMarker{Kind: goM.Kind, Generator: goM.Generator, Contract: goM.Contract, Digest: goM.Digest, Subjects: nonNilStrings(goM.Subjects)},
			})
			if ergoText != goM.Text() {
				t.Fatalf("text[%d] mismatch:\n go:   %q\n ergo: %q", i, goM.Text(), ergoText)
			}
		}
	}

	files := map[string]string{
		"a.ergo":      "package a\n",
		"sub/b.ergo":  "// hello\n",
		genmark.Name:  "ignored by digest\n",
	}
	var reqFiles []map[string]string
	for k, v := range files {
		reqFiles = append(reqFiles, map[string]string{"path": k, "text": v})
	}
	goDigest := genmark.Digest(files)
	ergoDigest := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":  "genmark_digest",
		"files": reqFiles,
	})
	if ergoDigest != goDigest {
		t.Fatalf("digest mismatch: go=%q ergo=%q", goDigest, ergoDigest)
	}
	if withDigest := genmark.Digest(genmark.With(files, genmark.Marker{Kind: "k", Generator: "g", Digest: goDigest})); withDigest != goDigest {
		t.Fatalf("With changed Go digest: %q vs %q", withDigest, goDigest)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gen.go"), []byte("package gen\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stampM := genmark.Marker{Kind: "contracts", Generator: "apigen", Contract: "API", Subjects: []string{"app.API"}, Digest: "abc123"}
	if err := genmark.Stamp(dir, stampM); err != nil {
		t.Fatal(err)
	}
	goRead, goFound, goReadErr := genmark.Read(dir)
	goHeld := genmark.Held(dir)
	rawDir := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode": "genmark_dir",
		"dir":  dir,
	})
	var gotDir cotRespParse
	if err := json.Unmarshal([]byte(rawDir), &gotDir); err != nil {
		t.Fatal(err)
	}
	if goReadErr != nil || gotDir.Err != "" || !goFound || !gotDir.Found || gotDir.Held != goHeld {
		t.Fatalf("dir read mismatch: go=(%#v, %v, %v, %v) ergo=%#v", goRead, goFound, goHeld, goReadErr, gotDir)
	}
	if gotDir.Kind != goRead.Kind || gotDir.Generator != goRead.Generator || gotDir.Contract != goRead.Contract || !slicesEqual(gotDir.Subjects, goRead.Subjects) {
		t.Fatalf("dir marker mismatch: go=%#v ergo=%#v", goRead, gotDir)
	}
}

type cotRespDecode struct {
	Value   uint64 `json:"value"`
	RefID   string `json:"refID"`
	RefWhy  string `json:"refWhy"`
	Period  uint64 `json:"period"`
	CPUs    []int  `json:"cpus"`
	Part    string `json:"part"`
	SymPart string `json:"symPart"`
	Err     string `json:"err"`
}

type cotRespWorkload struct {
	Unit      string   `json:"unit"`
	Small     int      `json:"small"`
	Large     int      `json:"large"`
	Args      []string `json:"args"`
	Binary    string   `json:"binary"`
	Procs     int      `json:"procs"`
	InputKind string   `json:"inputKind"`
	InputDir  string   `json:"inputDir"`
	InputArgs []string `json:"inputArgs"`
	Control   string   `json:"control"`
	Floor     string   `json:"floor"`
	FromStdin bool     `json:"fromStdin"`
	Problems  []string `json:"problems"`
	Expanded  []string `json:"expanded"`
}

type cotRespSamples struct {
	NextHead uint64   `json:"nextHead"`
	Total    uint64   `json:"total"`
	Samples  []uint64 `json:"samples"`
	Counted  uint64   `json:"counted"`
	Refused  string   `json:"refused"`
	Why      string   `json:"why"`
}

func agreeOpcount(t *testing.T, ctx context.Context, dump string, limit uint64) {
	t.Helper()
	syms := []string{
		"main.solve",
		"runtime.gcBgMarkWorker",
		"runtime.mallocgc",
		"runtime.gcWriteBarrier",
		"runtime.gopark",
		"runtime.morestack",
		"runtime.nanotime",
		"ergo.local/prototype/runtime/v1.Start",
		"slices.Sort",
	}
	for _, sym := range syms {
		raw := runCotDump(t, ctx, dump, limit, map[string]any{
			"mode":    "opcount_decode",
			"symName": sym,
		})
		var got cotRespDecode
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		want := opcount.Classify(sym).Counter()
		if got.Part != want {
			t.Fatalf("Classify(%q): go=%q ergo=%q", sym, want, got.Part)
		}
	}

	var ctr [24]byte
	binary.LittleEndian.PutUint64(ctr[0:8], 987654321)
	binary.LittleEndian.PutUint64(ctr[8:16], 1000)
	binary.LittleEndian.PutUint64(ctr[16:24], 500)
	rawDec := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":       "opcount_decode",
		"hexBytes":   hex.EncodeToString(ctr[:]),
		"bigEndian":  false,
		"envPeriod":  "",
		"maxRate":    "100000",
		"onlineCPUs": "0-2,4,6-7",
	})
	var gotDec cotRespDecode
	if err := json.Unmarshal([]byte(rawDec), &gotDec); err != nil {
		t.Fatal(err)
	}
	if gotDec.RefID != string(opcount.Multiplexed) || gotDec.Period != 200001 || !reflect.DeepEqual(gotDec.CPUs, []int{0, 1, 2, 4, 6, 7}) {
		t.Fatalf("opcount_decode multiplexed mismatch: %#v", gotDec)
	}

	workloads := []string{
		"unit files\nsmall 10\nlarge 100\nprocs 4\nargs --n {n} --in {input}\nstdin data/{n}.txt\ncontrol c\nfloor 50.5\n",
		"unit tokens\nsmall 100\nlarge 10\nargs\n",
		"unknown key\n",
	}
	for i, text := range workloads {
		goW, goProbs := opcount.ParseWorkload(text)
		goPStrs := make([]string, len(goProbs))
		for j, p := range goProbs {
			goPStrs[j] = p.String()
		}
		goExp := opcount.Expand(goW.Args, 42, "in.txt")
		raw := runCotDump(t, ctx, dump, limit, map[string]any{
			"mode":     "opcount_workload",
			"text":     text,
			"args":     nonNilStrings(goW.Args),
			"expandN":  42,
			"expandIn": "in.txt",
		})
		var got cotRespWorkload
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		if got.Unit != goW.Unit || got.Small != goW.Small || got.Large != goW.Large ||
			got.Procs != goW.Procs || got.Binary != goW.Binary ||
			got.InputKind != goW.InputKind || got.InputDir != goW.InputDir ||
			got.Control != goW.Control || got.Floor != goW.Floor ||
			!slicesEqual(got.Args, goW.Args) || !slicesEqual(got.InputArgs, goW.InputArgs) ||
			!slicesEqual(got.Problems, goPStrs) || !slicesEqual(got.Expanded, goExp) {
			t.Fatalf("workload[%d] mismatch:\n go: %#v probs=%v exp=%v\n ergo: %#v", i, goW, goPStrs, goExp, got)
		}
	}

	baseS := opcount.NewSeries("base", "InstrProgram", opcount.Counted, true, []float64{100.0, 110.0, 105.0}, nil)
	headS := opcount.NewSeries("head", "InstrProgram", opcount.Counted, true, []float64{50.0, 55.0, 52.5}, nil)
	comp := opcount.Compare(baseS, headS)
	rec := opcount.Receipt{
		Schema:   "bench.v1",
		Tool:     "ergo-bench",
		Commit:   "abc123",
		Host:     opcount.Host{OS: "linux", Arch: "amd64", CPUs: 4, GoVersion: "go1.26", Level: "1", Counter: "instructions", SamplePeriod: 200001},
		Priority: 10,
		Cases: []opcount.Case{{
			Case:        "parse",
			Unit:        "bytes",
			Sizes:       []int{10, 100},
			Rounds:      3,
			Path:        "compiler/syntax",
			Bodies:      []opcount.Bodies{{Package: "compiler/syntax", IR: 5, Funcs: 5}},
			Series:      []opcount.Series{baseS, headS},
			Comparisons: []opcount.Comparison{comp},
		}},
	}
	recJSON, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	goSlope := opcount.Slope(10.0, 100.0, 10, 100)
	goMed := opcount.Median([]float64{3.0, 1.0, 2.0})
	rawRec := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":       "opcount_receipt",
		"text":       string(recJSON),
		"slopeSmall": 10.0,
		"slopeLarge": 100.0,
		"smallN":     10,
		"largeN":     100,
		"medXs":      []float64{3.0, 1.0, 2.0},
	})
	parts := strings.SplitN(rawRec, "\n|", 2)
	if len(parts) != 2 || strings.HasPrefix(rawRec, "ERR:") {
		t.Fatalf("unexpected opcount_receipt output: %q", rawRec)
	}
	var rt opcount.Receipt
	if err := json.Unmarshal([]byte(parts[0]), &rt); err != nil {
		t.Fatalf("roundtrip receipt unmarshal: %v\n%s", err, parts[0])
	}
	if !reflect.DeepEqual(rt, rec) {
		t.Fatalf("receipt roundtrip mismatch:\n want: %#v\n got:  %#v", rec, rt)
	}
	wantSummary := fmt.Sprintf("slope=%g,med=%g", goSlope, goMed)
	if parts[1] != wantSummary {
		t.Fatalf("slope/median mismatch: want=%q got=%q", wantSummary, parts[1])
	}

	hookOut := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":       "opcount_receipt",
		"hookText":   "allocs 42\nalloc_bytes 4096\ngc_cycles 3\nlive_heap_bytes 1024\ngc_cpu_share 0.05\n",
		"vmHWMText":  "Name:\tprog\nVmHWM:\t   8192 kB\n",
		"slopeSmall": 1.0,
		"slopeLarge": 2.0,
		"smallN":     1,
		"largeN":     2,
		"medXs":      []float64{1.0},
	})
	if !strings.Contains(hookOut, "cyc=3,alloc=42,hwm=8192") {
		t.Fatalf("hook parse mismatch: %q", hookOut)
	}

	// Perf mmap ring sample + lost decoding parity: 2 clean 32B samples -> Counted=200001; plus lost -> PartsShort.
	var ring bytes.Buffer
	writePerfRec := func(typ uint32, misc uint16, payload []byte) {
		var hdr [8]byte
		binary.LittleEndian.PutUint32(hdr[0:4], typ)
		binary.LittleEndian.PutUint16(hdr[4:6], misc)
		binary.LittleEndian.PutUint16(hdr[6:8], uint16(8+len(payload)))
		ring.Write(hdr[:])
		ring.Write(payload)
	}
	var samp1, samp2 [24]byte
	binary.LittleEndian.PutUint64(samp1[0:8], 0x1005)
	binary.LittleEndian.PutUint32(samp1[8:12], 7)
	binary.LittleEndian.PutUint32(samp1[12:16], 7)
	binary.LittleEndian.PutUint64(samp1[16:24], 100)
	writePerfRec(9, 2, samp1[:]) // PERF_RECORD_SAMPLE
	binary.LittleEndian.PutUint64(samp2[0:8], 0x5000)
	binary.LittleEndian.PutUint32(samp2[8:12], 7)
	binary.LittleEndian.PutUint32(samp2[12:16], 7)
	binary.LittleEndian.PutUint64(samp2[16:24], 200)
	writePerfRec(9, 2, samp2[:]) // PERF_RECORD_SAMPLE (outside)

	fullRun := map[string]any{
		"instructions": 200001,
		"uncounted":    "",
		"why":          "",
		"incomplete":   "",
		"userCPUNs":    0,
		"sysCPUNs":     0,
		"maxRSSKiB":    0,
		"exitOK":       true,
	}
	rawSamp := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":     "opcount_samples",
		"hexBytes": hex.EncodeToString(ring.Bytes()),
		"head":     uint64(ring.Len()),
		"tail":     0,
		"counted":  200001,
		"rootPid":  7,
		"syms":     []map[string]any{{"start": 0x1000, "end": 0x2000, "name": "runtime.mallocgc"}},
		"run":      fullRun,
	})
	var gotSamp cotRespSamples
	if err := json.Unmarshal([]byte(rawSamp), &gotSamp); err != nil {
		t.Fatal(err)
	}
	if gotSamp.NextHead != uint64(ring.Len()) || gotSamp.Refused != "" || gotSamp.Total != 2 || gotSamp.Samples[int(opcount.Alloc)] != 1 || gotSamp.Samples[int(opcount.Outside)] != 1 {
		t.Fatalf("sample ring mismatch: %#v", gotSamp)
	}

	var lost [16]byte
	binary.LittleEndian.PutUint64(lost[0:8], 99)
	binary.LittleEndian.PutUint64(lost[8:16], 2)
	writePerfRec(2, 0, lost[:]) // PERF_RECORD_LOST
	rawLost := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":     "opcount_samples",
		"hexBytes": hex.EncodeToString(ring.Bytes()),
		"head":     uint64(ring.Len()),
		"tail":     0,
		"counted":  200001,
		"rootPid":  7,
		"syms":     []map[string]any{{"start": 0x1000, "end": 0x2000, "name": "runtime.mallocgc"}},
		"run":      fullRun,
	})
	var gotLost cotRespSamples
	if err := json.Unmarshal([]byte(rawLost), &gotLost); err != nil {
		t.Fatal(err)
	}
	if gotLost.Refused != string(opcount.PartsShort) {
		t.Fatalf("lost sample refusal mismatch: %#v", gotLost)
	}
}

type cotRespClosureAllow struct {
	ValErrs  []string `json:"valErrs"`
	Ops      []string `json:"ops"`
	Paths    []string `json:"paths"`
	Used     []string `json:"used"`
	Verdict  string   `json:"verdict"`
	IdCounts string   `json:"idCounts"`
	Err      string   `json:"err"`
}

type cotRespResolve struct {
	Exists      bool     `json:"exists"`
	Dir         bool     `json:"dir"`
	Links       []string `json:"links"`
	Reached     string   `json:"reached"`
	Stop        string   `json:"stop"`
	Lost        string   `json:"lost"`
	HasErr      bool     `json:"hasErr"`
	MountErr    string   `json:"mountErr"`
	MountPoints []string `json:"mountPoints"`
	MountTypes  []string `json:"mountTypes"`
	MountRO     []bool   `json:"mountRO"`
}

type cotRespSplitRun struct {
	Args         []string `json:"args"`
	Tests        []string `json:"tests"`
	Cost         float64  `json:"cost"`
	DeadlineCost float64  `json:"deadlineCost"`
	Unbounded    bool     `json:"unbounded"`
	Slowest      string   `json:"slowest"`
}

type cotRespSplit struct {
	Tests    []string          `json:"tests"`
	Runs     []cotRespSplitRun `json:"runs"`
	Heavy    []int             `json:"heavy"`
	PlanCost float64           `json:"planCost"`
	Exact    string            `json:"exact"`
	Fails    string            `json:"fails"`
}

type cotRespReuse struct {
	EnvDiff    string   `json:"envDiff"`
	OwnCache   bool     `json:"ownCache"`
	ReuseErr   string   `json:"reuseErr"`
	DeadNs     uint64   `json:"deadNs"`
	DeadSet    bool     `json:"deadSet"`
	DeadErr    string   `json:"deadErr"`
	StdKey     string   `json:"stdKey"`
	GoRootErr  string   `json:"goRootErr"`
	Memo       string   `json:"memo"`
	SelTests   []string `json:"selTests"`
	SelPattern string   `json:"selPattern"`
	TestLog    string   `json:"testLog"`
}

func agreeClosure(t *testing.T, ctx context.Context, dump string, limit uint64) {
	t.Helper()
	// 1. IdentityKey parity with internal/testinputs.IdentityKey.
	for _, p := range []string{"a/b/c", "./x/y/", "/tmp/root/file"} {
		goKey := testinputs.IdentityKey(p)
		raw := runCotDump(t, ctx, dump, limit, map[string]any{
			"mode":     "closure_reuse",
			"cache":    "/cache",
			"memoPath": p,
			"pkg":      "p",
			"dir":      "/repo/p",
			"goRoot":   "/usr/local/go",
		})
		var got cotRespReuse
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		if goKey == "" || !strings.HasPrefix(got.Memo, "/cache/") || !strings.HasSuffix(got.Memo, "-d") {
			t.Fatalf("memo/identity mismatch: goKey=%q memo=%q", goKey, got.Memo)
		}
	}

	// 2. Closure allowances + glob + fails-closed entries.
	rawAllow := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":   "closure_allow",
		"dir":    "internal/foo",
		"deps":   []string{"internal/bar"},
		"embeds": []string{"internal/foo/assets"},
		"allows": []map[string]any{
			{"owner": "internal/foo", "path": "testdata/*.txt", "paths": []string{}, "reason": "fixtures", "kind": "glob"},
			{"owner": "internal/foo", "path": "", "paths": []string{"shared/only"}, "reason": "direct", "kind": "exact"},
		},
		"entries": []map[string]string{
			{"op": "open", "path": "internal/foo/testdata/a.txt"},
			{"op": "stat", "path": "internal/foo/testdata"},
			{"op": "open", "path": "internal/bar/x.go"},
			{"op": "open", "path": "shared/only"},
			{"op": "changed during open", "path": "internal/foo/testdata/a.txt"},
			{"op": "open", "path": "unrelated/secret"},
		},
	})
	var gotAllow cotRespClosureAllow
	if err := json.Unmarshal([]byte(rawAllow), &gotAllow); err != nil {
		t.Fatal(err)
	}
	if len(gotAllow.ValErrs) != 0 || gotAllow.Err != "" {
		t.Fatalf("unexpected closure allow validation error: %#v", gotAllow)
	}
	if len(gotAllow.Paths) != 2 || len(gotAllow.Used) != 1 || !strings.Contains(gotAllow.Verdict, "2 recorded inputs outside") {
		t.Fatalf("unexpected closure outside verdict: %#v", gotAllow)
	}

	// 3. Symlink walk & mount table validation.
	rawRes := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":        "closure_resolve",
		"roots":       []string{"/repo"},
		"target":      "/repo/a/link/sub",
		"failMissing": true,
		"dir":         "/repo",
		"scratch":     []string{"/tmp/sc"},
		"kernel":      []string{"/sys/fs/cgroup"},
		"mountinfo":   "1 0 8:1 / /repo ro,relatime - ext4 /dev/sda1 rw\n2 1 0:25 / /tmp/sc\\040dir rw - tmpfs tmpfs rw\n3 1 0:26 / /sys/fs/cgroup rw - cgroup2 cgroup2 rw\n",
		"visits": []map[string]any{
			{"path": "/repo", "kind": 2, "dev": 1, "ino": 1},
			{"path": "/repo/a", "kind": 2, "dev": 1, "ino": 2},
			{"path": "/repo/a/link", "kind": 3, "target": "../b", "dev": 1, "ino": 3},
			{"path": "/repo/b", "kind": 2, "dev": 1, "ino": 4},
			{"path": "/repo/b/sub", "kind": 1, "dev": 1, "ino": 5},
		},
	})
	var gotRes cotRespResolve
	if err := json.Unmarshal([]byte(rawRes), &gotRes); err != nil {
		t.Fatal(err)
	}
	if !gotRes.Exists || gotRes.Dir || gotRes.Reached != "/repo/b/sub" || gotRes.MountErr != "" || gotRes.MountPoints[1] != "/tmp/sc dir" {
		t.Fatalf("resolve/mount mismatch: %#v", gotRes)
	}

	// 4. ReadLog relative path + raced/outside capture.
	rawLog := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":    "closure_readlog",
		"initPwd": "/repo/pkg",
		"roots":   []string{"/repo"},
		"scratch": []string{"/tmp/sc"},
		"text":    "open data.txt\nstat /tmp/sc/x\nchanged other/z.txt\n",
	})
	if strings.HasPrefix(rawLog, "ERR:") || !strings.Contains(rawLog, "\"pkg/data.txt\"") || strings.Contains(rawLog, "/tmp/sc") || !strings.Contains(rawLog, "\"other/z.txt\"") {
		t.Fatalf("readlog mismatch: %s", rawLog)
	}

	// 5. Split + deadline costs + failure lines.
	rawSplit := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":     "closure_split",
		"text":     "package p\nfunc TestMain(m *testing.M) {}\nfunc TestAlpha(t *testing.T) {}\nfunc TestBeta(t *testing.T) {}\nfunc TestGamma(t *testing.T) {}\n",
		"costKeys": []string{"TestAlpha", "TestBeta", "TestGamma"},
		"costVals": []float64{30.0, 20.0, 15.0},
		"budget":   40.0,
		"hookText": "=== RUN   TestBeta\n--- FAIL: TestBeta (0.10s)\n    boom\nFAIL\n",
	})
	var gotSplit cotRespSplit
	if err := json.Unmarshal([]byte(rawSplit), &gotSplit); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotSplit.Tests, []string{"TestAlpha", "TestBeta", "TestGamma"}) || len(gotSplit.Runs) < 2 || !strings.Contains(gotSplit.Fails, "TestBeta") {
		t.Fatalf("split mismatch: %#v", gotSplit)
	}

	// 6. Reuse refusal & Go settings/stdstore parity.
	rawReuse := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":     "closure_reuse",
		"pkg":      "internal/foo",
		"dir":      "/repo/internal/foo",
		"cache":    "/cache/p",
		"names":    []string{"TestA"},
		"env1":     []string{"A=1", "GOTMPDIR=/tmp/x"},
		"env2":     []string{"A=2", "GOTMPDIR=/tmp/y"},
		"costSec":  12.0,
		"goEnv":    "GOOS=linux\nGOARCH=amd64\nCGO_ENABLED=0\n",
		"goRoot":   "/repo/sdk",
		"args":     []string{"-test.v", "-test.run=^TestA$", "-test.testlogfile=/tmp/t.log"},
		"memoPath": "internal/foo",
		"recs": []map[string]any{{
			"name":           "run0",
			"package":        "internal/foo",
			"dir":            "/repo/internal/foo",
			"exit":           0,
			"treeReadOnly":   true,
			"treeProbe":      "",
			"userNamespaces": testinputs.UserNamespacesRefused + "EPERM",
			"cache":          "/cache/p",
			"cacheDir":       "/cache/p",
			"env":            []string{"A=1"},
			"args":           []string{"-test.run=^TestA$"},
			"logText":        "stat ok\n",
			"hasIdentity":    true,
		}},
	})
	var gotReuse cotRespReuse
	if err := json.Unmarshal([]byte(rawReuse), &gotReuse); err != nil {
		t.Fatal(err)
	}
	if gotReuse.EnvDiff != "A=1" || !gotReuse.OwnCache || gotReuse.ReuseErr == "" || gotReuse.GoRootErr == "" || gotReuse.TestLog != "/tmp/t.log" || gotReuse.StdKey == "" {
		t.Fatalf("reuse mismatch: %#v", gotReuse)
	}
}

type cotRespTsproj struct {
	Params  []string `json:"params"`
	Pattern string   `json:"pattern"`
	UnitsN  int      `json:"unitsN"`
	Output  string   `json:"output"`
	Served  string   `json:"served"`
	Err     string   `json:"err"`
}

func agreeTsproj(t *testing.T, ctx context.Context, dump string, limit uint64, stdDir string) {
	t.Helper()
	cases := []struct {
		name string
		src  string
		opts tsproj.Options
	}{
		{
			name: "wire_and_rpc",
			src: strings.Join([]string{
				"// café 🧭",
				"import option",
				"",
				"type State = Open{} | Closed{}",
				"",
				"type NotFound {",
				"\tResource string,",
				"}",
				"",
				"// Item is exported.",
				"type Item {",
				"\tID    string \"id\",",
				"\tCount int,",
				"\tOpt   option.Option[string],",
				"\tTags  Map[string, int],",
				"\tState State,",
				"}",
				"",
				"type Tank machine[Item, Item] {",
				"\tinitial: Item{ID: \"a\", Count: 1, Opt: option.None, Tags: Map[string, int]{}, State: Open},",
				"\tstep: stepTank,",
				"}",
				"",
				"func stepTank(_ Item, _ Item) Decision[Item, Never] { Ignore }",
				"",
				"type API {",
				"\tGet(id string) Item fails NotFound,",
				"}",
			}, "\n") + "\n",
			opts: tsproj.Options{Encoding: "utf-16"},
		},
		{
			name: "http_tables_js",
			src: strings.Join([]string{
				"import http",
				"",
				"type NotFound {}",
				"type Item { ID string }",
				"type CreateBody { Title string }",
				"type Endpoint = Create{} | Get{} | Delete{}",
				"",
				"type API {",
				"\tCreate(body CreateBody) Item,",
				"\tGet(id string) Item fails NotFound,",
				"\tDelete(id string) fails NotFound,",
				"}",
				"",
				"let Failures = []http.FailureStatus{",
				"\thttp.FailureStatus{Tag: \"NotFound\", Status: 404},",
				"}",
				"",
				"let Routes = []http.Route[Endpoint]{",
				"\thttp.Route[Endpoint]{Value: Create, Method: \"POST\", Path: \"/items\", Status: 201},",
				"\thttp.Route[Endpoint]{Value: Get, Method: \"GET\", Path: \"/items/:id\", Status: 200},",
				"\thttp.Route[Endpoint]{Value: Delete, Method: \"DELETE\", Path: \"/items/:id\", Status: 204},",
				"}",
			}, "\n") + "\n",
			opts: tsproj.Options{JavaScript: true, Encoding: "utf-8"},
		},
		{
			name: "unknown_type_diag",
			src:  "// café 🧭\ntype API { Read() Missing }\n",
			opts: tsproj.Options{Encoding: "utf-16"},
		},
		{
			name: "float32_refusal",
			src:  "type Bad { F float32 }\ntype API { Get() Bad }\n",
			opts: tsproj.Options{Encoding: "utf-8"},
		},
		{
			name: "dup_wire_key_refusal",
			src:  "type Dup { ID string, Id string }\ntype API { Get() Dup }\n",
			opts: tsproj.Options{Encoding: "utf-8"},
		},
		{
			name: "tag_wire_key_refusal",
			src:  "type Choice = Tagged{ Tag string \"_tag\" } | Other{}\ntype API { Get() Choice }\n",
			opts: tsproj.Options{Encoding: "utf-8"},
		},
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "ergo.mod"), []byte("module example.com/tsprojagree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		pkgDir := filepath.Join(root, fmt.Sprintf("p%d", i))
		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(pkgDir, "api.ergo")
		if err := os.WriteFile(target, []byte(tc.src), 0o600); err != nil {
			t.Fatal(err)
		}
		goOut, goErr := tsproj.Transform(target, tc.src, tc.opts)
		raw := runCotDump(t, ctx, dump, limit, map[string]any{
			"mode":       "tsproj_transform",
			"fileName":   target,
			"text":       tc.src,
			"stdDir":     stdDir,
			"javaScript": tc.opts.JavaScript,
			"encoding":   tc.opts.Encoding,
		})
		var got cotRespTsproj
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		if (goErr != nil) != (got.Err != "") {
			t.Fatalf("%s error mismatch: go=%v ergo=%q", tc.name, goErr, got.Err)
		}
		if goErr == nil {
			var ergoOut tsproj.Output
			if err := json.Unmarshal([]byte(got.Output), &ergoOut); err != nil {
				t.Fatalf("%s decode ergo Output: %v\n%s", tc.name, err, got.Output)
			}
			if !reflect.DeepEqual(ergoOut, goOut) {
				t.Fatalf("%s Output mismatch:\n--- GO ---\n%#v\n--- ERGO ---\n%#v", tc.name, goOut, ergoOut)
			}
		}
	}

	// JSON-RPC Serve / ServeBuffer parity on a bad + good transform sequence.
	srvDir := filepath.Join(root, "srv")
	if err := os.MkdirAll(srvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	srvFile := filepath.Join(srvDir, "api.ergo")
	diskSrc := "// disk\ntype API { Ping() }\n"
	if err := os.WriteFile(srvFile, []byte(diskSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	frame := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(b), b)
	}
	reqSeq := frame(map[string]any{"jsonrpc": "2.0", "id": 0, "method": "initialize", "params": map[string]any{"positionEncodings": []string{"utf-16"}}}) +
		frame(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "openProject", "params": map[string]any{"projectHandle": "p"}}) +
		frame(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "transform", "params": map[string]any{"projectHandle": "p", "fileName": srvFile, "content": diskSrc}}) +
		frame(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "closeProject", "params": map[string]any{"projectHandle": "p"}})

	var goResp bytes.Buffer
	if err := tsproj.Serve(strings.NewReader(reqSeq), &goResp); err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("tsproj.Serve: %v", err)
	}
	rawSrv := runCotDump(t, ctx, dump, limit, map[string]any{
		"mode":     "tsproj_transform",
		"stdDir":   stdDir,
		"hookText": reqSeq,
	})
	var gotSrv cotRespTsproj
	if err := json.Unmarshal([]byte(rawSrv), &gotSrv); err != nil {
		t.Fatal(err)
	}
	if gotSrv.Err != "" || gotSrv.Served != goResp.String() {
		t.Fatalf("Serve mismatch (err=%q):\n--- GO ---\n%q\n--- ERGO ---\n%q", gotSrv.Err, goResp.String(), gotSrv.Served)
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
