package kernelprobe_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// buildLimit bounds each process of the worker's build (the C++ compiler,
// ergo, go): a Luau source file's compile is the largest, well under it.
const buildLimit = 8 << 30

var built struct {
	once sync.Once
	dir  string
	bin  string
	err  error
}

// builtWorker is the kernel worker (atlas-kernel) built from this checkout
// by native/build_worker.sh, once per test process, so a test of it judges
// the source it sits beside (a mutant of luau_c.cpp or of the Ergo worker
// included). The Luau source is LUAU_SRC, else the clone native/build_luau.sh
// keeps in the user cache at native/luau.pin (luauSource). A test that calls
// it calls needsBuild first.
func builtWorker(t *testing.T) string {
	t.Helper()
	built.once.Do(func() {
		built.dir, built.err = os.MkdirTemp("", "kernelprobe-worker-")
		if built.err != nil {
			return
		}
		var src string
		if src, built.err = luauSource(); built.err != nil {
			os.RemoveAll(built.dir)
			built.dir = ""
			return
		}
		built.bin, built.err = buildWorker(src, built.dir)
		if built.err != nil {
			os.RemoveAll(built.dir)
			built.dir = ""
		}
	})
	if built.err != nil {
		t.Fatalf("the worker does not build: %v", built.err)
	}
	return built.bin
}

// removeBuilt removes the worker builtWorker made (builtWorker removes it
// itself when the build fails); TestMain calls it.
func removeBuilt() {
	if built.dir != "" {
		os.RemoveAll(built.dir)
	}
}

// nativeDir is modules/atlas/kernel/luauvm/native of this checkout: the
// package's directory is where go test runs it.
func nativeDir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(wd, "..", "..", "..", "modules", "atlas", "kernel", "luauvm", "native"), nil
}

// luauSource is LUAU_SRC, else the Luau clone build_luau.sh keeps under the
// user cache at the pin, made (or brought back to the pin) under an
// exclusive lock that a second test process waits on.
func luauSource() (string, error) {
	if src := os.Getenv("LUAU_SRC"); src != "" {
		return src, nil
	}
	native, err := nativeDir()
	if err != nil {
		return "", err
	}
	pinText, err := os.ReadFile(filepath.Join(native, "luau.pin"))
	if err != nil {
		return "", err
	}
	pin := strings.TrimSpace(string(pinText))
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	out := filepath.Join(cache, "ergo", "kernelprobe", "luau")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	lock, err := os.OpenFile(out+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return "", err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	clone := filepath.Join(out, "luau")
	make := "sh " + filepath.Join(native, "build_luau.sh") + " " + out
	if headOf(clone) != pin {
		var log bytes.Buffer
		cmd := exec.Command("sh", filepath.Join(native, "build_luau.sh"), out)
		cmd.Stdout, cmd.Stderr = &log, &log
		if err := runBounded(cmd, buildLimit); err != nil {
			return "", fmt.Errorf("no Luau source: LUAU_SRC is unset and %q failed (%v):\n%s", make, err, tail(log.String()))
		}
	}
	if head := headOf(clone); head != pin {
		return "", fmt.Errorf("no Luau source: LUAU_SRC is unset and the clone %s is at %q, not the pin %s; run %q", clone, head, pin, make)
	}
	return clone, nil
}

func headOf(clone string) string {
	out, err := exec.Command("git", "--no-optional-locks", "-C", clone, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// buildWorker runs build_worker.sh from this checkout into dir.
func buildWorker(src, dir string) (string, error) {
	native, err := nativeDir()
	if err != nil {
		return "", err
	}
	var log bytes.Buffer
	cmd := exec.Command("sh", filepath.Join(native, "build_worker.sh"), dir)
	cmd.Env = append(os.Environ(), "LUAU_SRC="+src, fmt.Sprintf("GOMAXPROCS=%d", min(runtime.GOMAXPROCS(0), 6)))
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := runBounded(cmd, buildLimit); err != nil {
		return "", fmt.Errorf("build_worker.sh: %v\n%s", err, tail(log.String()))
	}
	return filepath.Join(dir, "atlas-kernel"), nil
}

// runBounded runs cmd under the memory bound boundOf computes.
func runBounded(cmd *exec.Cmd, def uint64) error {
	limit, err := boundOf(def)
	if err != nil {
		return err
	}
	return proclimit.Run(cmd, limit)
}

// boundOf is the memory bound the environment names, else def, never above
// the bound this process runs under (a mutants run bounds its tests, and a
// bound cannot be raised).
func boundOf(def uint64) (uint64, error) {
	limit, err := proclimit.Limit(os.Environ(), def)
	if err != nil {
		return 0, err
	}
	var own syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_DATA, &own); err == nil && own.Max > 0 && (limit == 0 || uint64(own.Max) < limit) {
		limit = uint64(own.Max)
	}
	return limit, nil
}

func tail(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-30):], "\n")
}

// workerFrame is a worker frame, every field a test reads.
type workerFrame struct {
	Seq      int               `json:"seq"`
	Cell     string            `json:"cell"`
	Type     string            `json:"type"`
	Snapshot bool              `json:"snapshot"`
	Status   string            `json:"status"`
	Value    json.RawMessage   `json:"value"`
	Values   []json.RawMessage `json:"values"`
	Bindings json.RawMessage   `json:"bindings"`
	Omitted  []struct {
		Name   string `json:"name"`
		Reason string `json:"reason"`
	} `json:"omitted"`
	Names   []string        `json:"names"`
	Message string          `json:"message"`
	Call    string          `json:"call"`
	Name    string          `json:"name"`
	Args    json.RawMessage `json:"args"`
}

// session runs one worker process over the host frames and returns its frames.
func session(t *testing.T, bin string, frames ...string) []workerFrame {
	t.Helper()
	cmd := exec.Command(bin)
	cmd.Stdin = strings.NewReader(strings.Join(append(frames, `{"type":"close"}`), "\n") + "\n")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	if err := runBounded(cmd, proclimit.DefaultLimit); err != nil {
		t.Fatalf("worker: %v\n%s", err, tail(out.String()))
	}
	var got []workerFrame
	sc := bufio.NewScanner(&out)
	sc.Buffer(nil, 64<<20)
	for sc.Scan() {
		var f workerFrame
		if err := json.Unmarshal(sc.Bytes(), &f); err != nil {
			t.Fatalf("a frame is not JSON: %v: %.200s", err, sc.Text())
		}
		got = append(got, f)
	}
	for i, f := range got {
		if f.Seq != i+1 {
			t.Fatalf("frame %d has seq %d", i+1, f.Seq)
		}
	}
	return got
}

func frameOf(t *testing.T, frames []workerFrame, typ, cell string) workerFrame {
	t.Helper()
	for _, f := range frames {
		if f.Type == typ && f.Cell == cell {
			return f
		}
	}
	t.Fatalf("no %s frame of cell %q in %+v", typ, cell, frames)
	return workerFrame{}
}

func evalFrame(cell, code string, tools ...string) string {
	listing := []map[string]string{}
	for _, id := range tools {
		listing = append(listing, map[string]string{"id": id, "description": id})
	}
	b, _ := json.Marshal(map[string]any{"type": "eval", "cell": cell, "code": code, "tools": listing})
	return string(b)
}

const openSession = `{"type":"open","session":"s","limits":{"computeMs":30000,"outputChars":8000},"clock":0,"seed":1}`

// kindsCell binds kept to data of every kind the snapshot keeps, h to a
// tools.start handle whose call settles at the cell's end, and one global of
// each kind it omits.
const kindsCell = `local bytes = {} for i = 0, 255 do bytes[#bytes + 1] = string.char(i) end
local shared = { "same" }
local ring = { name = "one" } ring.next = { name = "two", next = ring }
kept = { text = table.concat(bytes), utf = "h\u{e9}llo \u{1F600}", integer = 42, fraction = -1.5, negzero = -0, nan = 0 / 0,
  inf = math.huge, ninf = -math.huge, huge = 1e300, tiny = 5e-324, yes = true, no = false,
  list = { 1, "two", { 3 } }, holes = { 1, nil, 3 },
  keys = { [1] = "a", [2.5] = "b", [true] = "c", [false] = "d", [-7] = "e", x = { y = {} } },
  buf = buffer.fromstring("raw\0"), empty = buffer.create(0), v = vector.create(1, 2, 3), vw = vector.create(0 / 0, -0, math.huge),
  a = shared, b = shared, ring = ring }
kept.self = kept
local up = { "up" } kept.fn = function() return up end
kept.meta = setmetatable({}, { __index = { z = 9 } })
kept.gen = coroutine.wrap(function() for i = 1, 3 do coroutine.yield(i) end end) kept.gen()
fn = string.gmatch("ab", ".")
co = coroutine.create(function() local it = string.gmatch("ab", ".") coroutine.yield(it()) return it() end) coroutine.resume(co)
meta = newproxy()
deep = {} local t = deep for i = 1, 200 do t[1] = {} t = t[1] end
big = string.rep("x", 16 * 1024 * 1024 + 1)
h = tools.start.echo({ n = 1 })`

// keptChecks are what a cell reading kept sees, each one value of its end.
var keptChecks = []string{
	"kept.text == table.concat(bytes)",
	`kept.utf == "h\u{e9}llo \u{1F600}"`,
	"kept.integer == 42 and kept.fraction == -1.5",
	"1 / kept.negzero == -math.huge",
	"kept.nan ~= kept.nan",
	"kept.inf == math.huge and kept.ninf == -math.huge",
	"kept.huge == 1e300 and kept.tiny == 5e-324",
	"kept.yes == true and kept.no == false",
	`#kept.list == 3 and kept.list[2] == "two" and kept.list[3][1] == 3`,
	"kept.holes[1] == 1 and kept.holes[2] == nil and kept.holes[3] == 3",
	`kept.keys[1] == "a" and kept.keys[2.5] == "b" and kept.keys[true] == "c" and kept.keys[false] == "d" and kept.keys[-7] == "e"`,
	`type(kept.keys.x.y) == "table" and next(kept.keys.x.y) == nil`,
	`buffer.tostring(kept.buf) == "raw\0" and buffer.len(kept.empty) == 0`,
	"kept.v == vector.create(1, 2, 3)",
	"kept.vw.x ~= kept.vw.x and 1 / kept.vw.y == -math.huge and kept.vw.z == math.huge",
	`kept.a == kept.b and kept.a[1] == "same"`,
	"kept.self == kept",
	`kept.ring.next.next == kept.ring and kept.ring.next.name == "two"`,
	"getmetatable(kept) == nil",
	`kept.fn()[1] == "up"`,
	"kept.meta.z == 9 and rawget(kept.meta, \"z\") == nil",
	"kept.gen() == 2 and kept.gen() == 3",
	"tools.await(h) == 1 and tools.all({ h })[1] == 1",
}

// TestWorkerSnapshotRestoresEveryDataKind builds and runs the worker because
// its question is the C++ shim's snapshot codec over the real Luau VM: one
// worker binds data of every kind and is snapshotted, a second worker process
// restores what it stored (each value through a JSON decode and encode, as a
// host keeps it) and a cell there reads each value back, the identity of a
// table held twice and a cycle included, and a settled call handle gives its
// value again, a closure and a table with a metatable of its own work again;
// a C closure with state of its own, a thread, a userdata, a value nested too
// deep and one too large are named omitted with their reasons; and a cell's end carries every
// value it returned. A half-read coroutine.wrap generator in kept goes on
// from where it stopped; a thread with a C closure of state on its stack is
// omitted as live. The worker's decisions are the laws of
// modules/atlas/kernel/worker on its scripted VM; no in-process check reaches
// the encoder, which is C++ behind the static link.
func TestWorkerSnapshotRestoresEveryDataKind(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)

	first := session(t, bin, openSession, evalFrame("bind", kindsCell, "echo"),
		`{"type":"result","call":"k1","ok":true,"value":1}`, `{"type":"snapshot"}`)
	if ready := first[0]; ready.Type != "ready" || !ready.Snapshot {
		t.Fatalf("ready does not say snapshot: %+v", ready)
	}
	if end := frameOf(t, first, "ended", "bind"); end.Status != "ok" {
		t.Fatalf("the binding cell failed: %s", end.Value)
	}
	stored := frameOf(t, first, "stored", "")
	var bindings []struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(stored.Bindings, &bindings); err != nil {
		t.Fatal(err)
	}
	values := map[string]any{}
	for _, b := range bindings {
		// A host keeps each value as JSON: decode and encode it again.
		var v any
		if err := json.Unmarshal(b.Value, &v); err != nil {
			t.Fatal(err)
		}
		values[b.Name] = v
	}
	if len(bindings) != 2 || values["kept"] == nil || values["h"] == nil {
		t.Fatalf("stored bindings = %s, want kept and h", stored.Bindings)
	}
	omitted := map[string]string{}
	for _, o := range stored.Omitted {
		omitted[o.Name] = o.Reason
	}
	want := map[string]string{"fn": "function", "co": "live", "meta": "unsupported", "deep": "too-deep", "big": "too-large"}
	if fmt.Sprint(omitted) != fmt.Sprint(want) {
		t.Errorf("omitted = %v, want %v", omitted, want)
	}

	restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": []map[string]any{
		{"name": "h", "value": values["h"]},
		{"name": "kept", "value": values["kept"]},
		{"name": "bogus", "value": map[string]any{"t": "ref", "id": 99}},
		{"name": "json", "value": 1},
	}})
	probe := "local bytes = {} for i = 0, 255 do bytes[#bytes + 1] = string.char(i) end\nreturn " + strings.Join(keptChecks, ",\n  ")
	second := session(t, bin, openSession, string(restore), evalFrame("probe", probe),
		evalFrame("three", `return 1, "two", nil`), evalFrame("nil", "return nil"),
		evalFrame("none", "x = 1"), evalFrame("empty", `return ""`), evalFrame("rawnul", "return \"a\x00b\""))
	// The worker compiles the bytes it is given: a raw NUL in a quoted
	// string is stock Luau's parse error, never rewritten.
	if f := frameOf(t, second, "ended", "rawnul"); f.Status != "error" || !strings.Contains(string(f.Value), "ParseError") {
		t.Errorf("a raw NUL in a quoted string ended %s %s, want a ParseError", f.Status, f.Value)
	}
	if restored := frameOf(t, second, "restored", ""); fmt.Sprint(restored.Names) != "[h kept]" {
		t.Errorf("restored names = %v, want [h kept] (bogus and json are not defined)", restored.Names)
	}
	end := frameOf(t, second, "ended", "probe")
	if end.Status != "ok" || len(end.Values) != len(keptChecks) {
		t.Fatalf("the probe ended %s with %d values: %s", end.Status, len(end.Values), end.Value)
	}
	for i, v := range end.Values {
		if string(v) != "true" {
			t.Errorf("after the restore, %s is %s", keptChecks[i], v)
		}
	}
	for cell, want := range map[string]string{"three": `[1,"two",null] 1`, "nil": "[null] null", "none": "[] null", "empty": `[""] ""`} {
		f := frameOf(t, second, "ended", cell)
		parts := []string{}
		for _, v := range f.Values {
			parts = append(parts, string(v))
		}
		if got := "[" + strings.Join(parts, ",") + "] " + string(f.Value); f.Values == nil || got != want {
			t.Errorf("cell %s ended with values and value %s, want %s", cell, got, want)
		}
	}
}

// TestWorkerSnapshotBuildsNoTree: a snapshot writes each global's encoding
// as text once, so one snapshot of one large global grows the worker by less
// than 7 times the bytes of the stored frame. Measured on this cell's frame
// (2,546,812 bytes): the base worker, which built both trees, 21.5 times; the
// worker that writes text, 4.5 times; the worker-side tree alone (Stored
// writing Raw(b.Value.Wire())) 9.5 to 10.6 times; the shim's tree alone
// (JsonVal parsed and dumped back) 15.6 times. 7 lies between the fixed
// worker and the nearest tree. It builds and runs the worker because no Ergo
// test or in-process check can reach the C++ shim's malloc heap (SnapEncoder
// in native/luau_c/luau_c.cpp) or read the resident memory of the linked
// worker process; the Ergo worker side is guarded by the law
// SnapshotFrameAllocationsDoNotScaleWithValueMembers. GOGC=100 and
// MALLOC_ARENA_MAX=1 keep the Go heap's floor and glibc's arenas out of the
// reading.
func TestWorkerSnapshotBuildsNoTree(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := startWorker(t, bin, "GOGC=100", "GOMAXPROCS=6", "MALLOC_ARENA_MAX=1")
	w.send(openSession)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	const code = `big = {} for i = 1, 10000 do big[i] = { file = "src/module/file_" .. i .. ".ts", line = i, text = string.rep("x", 150) } end return #big`
	if e := w.cell("c1", code, nil, nil); e.Status != "ok" || string(e.Value) != "10000" {
		t.Fatalf("the cell ended %s with %s, want ok with 10000", e.Status, e.Value)
	}
	a := w.privateKB()
	w.send(`{"type":"snapshot"}`)
	line, err := w.out.ReadBytes('\n')
	if err != nil {
		t.Fatalf("the worker's output ended: %v", err)
	}
	n := len(line)
	b := w.privateKB()
	var f workerFrame
	if err := json.Unmarshal(line, &f); err != nil || f.Type != "stored" {
		t.Fatalf("snapshot: got %.200s, want a stored frame", line)
	}
	if n < 2<<20 || !strings.Contains(string(f.Bindings), `"name":"big"`) {
		t.Fatalf("the stored frame is %d bytes (want at least %d) and keeps %.100s (want big)", n, 2<<20, f.Bindings)
	}
	if (b-a)*1024 >= 7*n {
		t.Fatalf("one snapshot of a %d-byte frame grew the worker by %d kB (%.1f times the frame): a global is built as a tree on its way out (the base worker grew 21.5 times, the fixed one 4.5, the worker's json.Value tree alone 9.5 to 10.6, the shim's JsonVal tree alone 15.6)", n, b-a, float64(b-a)*1024/float64(n))
	}
	t.Logf("one snapshot of a %d-byte frame: private memory %d kB before, %d kB after (%.1f times the frame)", n, a, b, float64(b-a)*1024/float64(n))
	w.close()
}
