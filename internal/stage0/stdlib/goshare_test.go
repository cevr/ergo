package stdlib_test

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestStdGoShareOnlyFalls is NP4f's ledger of the Go that std's checked
// packages bind in the Ergo runtime (owner q202: std's computation is Ergo
// alone, and std binds Go's library through import go as a user does). It
// reads every extern of every std package whose Go target is a package of
// github.com/cevr/ergo/runtime and compares them with
// testdata/std-go-share.txt (stdGoShare):
//
//   - an extern with no row is refused: a new Go body in std is classed
//     before it lands, and a class may not grow (below);
//   - a row with no extern is stale: the body moved, so the row goes;
//   - a library, computation or language row names the unit that moves it;
//   - each class holds at most its ceiling (stdGoShareCeiling), and a
//     class below its ceiling fails until the ceiling is lowered to it:
//     the counts only fall.
//
// It is a one-way ledger, not a pinned count of a
// generated corpus: each row is a declaration a person reads.
func TestStdGoShareOnlyFalls(t *testing.T) {
	rows := readStdGoShare(t, "testdata/std-go-share.txt")
	for _, p := range stdGoShareProblems(stdRuntimeExterns(t), rows, stdGoShareCeiling) {
		t.Error(p)
	}
}

// stdGoShareCeiling is the most rows each class of testdata/std-go-share.txt
// may hold. It only falls: a move lowers its class's ceiling to the count
// it leaves.
var stdGoShareCeiling = map[string]int{
	"provider":    108, // ACTOR-OUTBOX-GATE: +3 actor.gated, pin, holdDepth (runtime/v1 ActorHeld, ActorHoldPin, ActorHoldDepth: a durable step's reply hold bound to its rt.Task, ended on every path; they move to Ergo source over the task context store when the native route has one (follow-up ACTOR-HOLD-OVER-TASK-STORE)); NB2-FRONT-POLY r4: +1 io.hostLinesFailed (runtime/v1 IOLinesFailed: Lines' read failure as a defect, which a Seq's body cannot raise); NB2-FRONT-CORE FSMapBounded: +2 (fs.rawMappedOf, rawMappedID: the runtime's Mapped made from and read as primitives, so fs's Ergo mapBoundedHost and sameAsHost serve the native route; fs.Mapped is a host-owned value whose Close unmaps, and an Ergo record would be a different type from the Go route's); HOST-EXTERNS-NATIVE: -2 (fs.confine, confineLast: Ergo bodies over fs.rawConfine*); NB-5A r6: +1 actor.halt (runtime/v1 ActorHalt: a supervisor stops a child without raising its reported defect); NOU-PROVIDER-ROWS: +1 queue.NewOpen; PROC-RUN-FLOOR: +1 task.StopAfter; PROCESS-RUN: +3; CAP stack (917): +2; I-FLIP: +1/-1; I22: +25; NET1: +1; PTY-REATTACH: +4; baseline sync (actor 3, log 1, prelude 1, task 4, tasks +2, testing 1, trace 2): 89 + 14 = 103
	"host":        117, // STD-FS-OWNERSHIP-HAS-A-NATIVE-ROW: +1 (fs.rawOwnership4, the Go route twin of ergo_fs_ownership, which fs's Ergo body of ReadOwnership reads on both routes: the Go route's oracle side of OwnershipAgreesWithGo, deleted with the Go route (NB-7b)); STD-OS-NUM-CPU-REPLACES-IMPORT-GO-RUNTIME: +1 (os.hostNumCPU, the Go route twin of the native ergo_os_num_cpu, deleted with the Go route (NB-7b)); STD-FS-CLONEFILE: +1 (fs.rawCloneFile, the Go route twin of ergo_fs_clone, which fs's Ergo body of CloneFile reads on both routes; deleted with the Go route (NB-7b)); STD-FS-LINK-AND-EXCHANGE-HAVE-NATIVE-ROWS: +2 (fs.raw{Link,Exchange}, the Go route twins of ergo_fs_link and ergo_fs_exchange, which fs's Ergo bodies of Link and Exchange read on both routes: the Go route's oracle side of LinkAndExchangeAgreeWithGo, deleted with the Go route (NB-7b)); X-EXT-HOST-EXEC-TERM: +9 the Go route twins of the native host primitives (exec.raw{RunIn,Spawn,Poll,Wait,Replace,Confine}, term.raw{Enter,Size,Peek}), each with a C body in compiler/nativert (ergo_exec.c, ergo_os.c), which std exec's and term's Ergo bodies read on both routes (decision q1, 2026-12-07), deleted with the Go route (NB-7b); NB2-FRONT-POLY r4: +3 the Go route twins of the native host primitives (io.rawRead, rawLine, os.hostRawExecutable), each with a C body in compiler/nativert (ergo_io_read_chunk, ergo_io_line, ergo_os_executable); NB2-FRONT-CORE fs roots: +5 (fs.raw{OpenRoot,RootOpenRoot,RootReadFile,RootReadDir,RootStat}, the Go route twins of ergo_root_open, ergo_root_open_root, ergo_root_read_file, ergo_root_read_dir and ergo_root_stat, which fs's Ergo bodies of OpenRoot and of HostRoot's ReadFile, ReadDir and Stat, and RootAgreesWithGo's sub-roots, read on both routes: the Go route's oracle side of RootAgreesWithGo, deleted with the Go route (NB-7b)); NB2-FRONT-CORE fs locks: +1 (fs.rawLockFile, the Go route twin of ergo_fs_lock, which fs's Ergo body of LockFile reads on both routes: the Go route's oracle side of LocksAgreeWithGo, deleted with the Go route (NB-7b)); NB2-FRONT-CORE fs entries: +5 (fs.raw{LstatEntry,PageOf,Readlink,Resolve,Symlink}, the Go route twins of ergo_fs_lstat_entry, ergo_fs_dir_page, ergo_fs_readlink, ergo_fs_resolve and ergo_fs_symlink, which fs's Ergo bodies of ReadEntry, ReadDirEntries, ReadDirPage, IsLink, Readlink, Symlink and Resolve read on both routes: the Go route's oracle side of EntriesAgreeWithGo, deleted with the Go route (NB-7b), so this rise is not permanent); NB2-FRONT-CORE FSMapBounded: +1 (fs.rawOpenBounded, the Go route twin of ergo_fs_open_bounded); NB2-EMIT-CALL host rows: -1 exec.hostRun, +6 the Go route twins of the native host primitives (fs.raw{WriteFile,Mkdir,Chmod,Rename,Remove}, exec.rawRun), each with a C body in compiler/nativert (ergo_fs.c, ergo_exec.c), which replace 9 library rows and that host row; HOST-EXTERNS-NATIVE: -1 io.hostReadAll, +10 the Go route twins of the native host primitives (fs.raw{ReadFile,ReadDir,Stat,Lstat,Confine,ConfineLast}, io.rawReadAll, os.hostEnvEntries, rawGetwd, rawStat), each with a C body in compiler/nativert, which replace 6 library and 2 provider rows; NB-PROFILER: +4 (profile.hostRead, hostRegionsPath, hostSample, hostWriteRegions: perf_event_open leaves); CAP stack (917): +5; I22: +14; NET1: +2; UC1: +1; Unix sockets: +4; PTY-REATTACH: +10; FS-ENTRY: +1; PROCESS-CHILD: +1; FS-SCAN: +1; FS-TEST-ROOT: +1 (fs.OpenTestRoot); SQL: +8 (sql.host*); FS-OWN: +1 (fs.hostOwnership); FS-PAGE: +1 (fs.hostReadDirPage); ATLAS-SERVE-CORE: +1 (net.hostOpenFileFD, a state image sent beside the cutover's sockets)
	"library":     76,  // STD-BASE64-ERGO: -2 (base64.decodeStd, decodeURL: Ergo bodies now); NB2-EMIT-CALL host rows: -9 (fs.host{WriteFile,WriteFileMode,AppendFile,Mkdir,MkdirAll,MkdirAllMode,Chmod,Rename,Remove}: Ergo bodies over the raw twins now); HOST-EXTERNS-NATIVE: -6 (fs.hostLstat, hostReadDir, hostReadFile, hostStat; os.hostEnviron, hostGetwd: Ergo bodies now); CAP stack (917): +12; I22: +14; hmac/totp digest keyState/number: +4
	"language":    12,  // I22: +2; NO-PRELUDE core map/slice ops: +9
	"computation": 46,  // I22: +5; NP4f: -11; HTTP-RAWPATH: +1; json check helpers +3; net.loopbackAddress +1; STD-FLOAT-TEXT json.appendFloat -1
	"oracle":      23,  // STD-BASE64-ERGO: +4 (base64.go{EncodeStd,EncodeURL,DecodeStd,DecodeURL} for EncodeAgreesWithGo and DecodeAgreesWithGo; the oracle twins go when the Go route goes (NB-7b)); NB2-EMIT-CALL host rows: +10 (fs.go{WriteFile,WriteFileMode,AppendFile,Mkdir,MkdirAll,MkdirAllMode,Chmod,Rename,Remove} for WriteBodiesAgreeWithGo, exec.goRun for RunBodyAgreesWithGo); HOST-EXTERNS-NATIVE: Go bindings only a law calls, the reference an Ergo body is held to (fs.go{ReadFile,ReadDir,Stat,Lstat,Confine,ConfineLast}, os.goEnviron, goGetwd, goErrnoText); no program reaches them, so they are not std binding Go
	"type":        128, // NO-UNREACHABLE: +1 (http.Started: the second answer's typed failure, from runtime/v1/http HTTPStarted); NB-PROFILER: +6 (profile.Failed, NoCounter, NotOnThisOs, Off, Reading, Run: the values those leaves return); NOU/PROC-RUN/CAP/I22/NET1/STD-COPY/UC1/Unix/PTY/FS-ENTRY: 107; PROCESS-CHILD: +4; FS-SCAN: +1 (fs.rawDirEntry); http.Denied/prelude.TestDirectory/task.Defect/sql.*: +7; FS-OWN: +1 (fs.rawOwnership); FS-PAGE: +1 (fs.rawDirPage)
}

// stdGoShareClasses are the classes a row may name; the true ones need a
// unit.
var stdGoShareClasses = map[string]bool{
	"provider": false, "host": false, "type": false, "oracle": false,
	"library": true, "computation": true, "language": true,
}

// stdGoShareRow is one row of the ledger.
type stdGoShareRow struct {
	class, unit string
	line        int
}

// readStdGoShare reads the ledger at file: `package<TAB>name<TAB>class`,
// or with a fourth field, the unit, keyed by package.name.
func readStdGoShare(t *testing.T, file string) map[string]stdGoShareRow {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]stdGoShareRow{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := strings.Split(line, "\t")
		if len(p) < 3 || len(p) > 4 {
			t.Errorf("%s:%d: want `package<TAB>name<TAB>class[<TAB>unit]`, got %q", file, n, line)
			continue
		}
		key := p[0] + "." + p[1]
		if _, dup := out[key]; dup {
			t.Errorf("%s:%d: a second row for %s", file, n, key)
		}
		row := stdGoShareRow{class: p[2], line: n}
		if len(p) == 4 {
			row.unit = p[3]
		}
		out[key] = row
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// stdRuntimeExterns are the functions and types of the checked std
// packages whose extern binds a package of the Ergo runtime, as
// package.name.
func stdRuntimeExterns(t *testing.T) []string {
	t.Helper()
	var out []string
	// The prelude is no importable package: its declarations are read from
	// its parsed source. Its builtin.ergo is the language's own operations
	// on slices, Maps, strings and runes (builtin.ergo, PRIM-2b): their
	// bodies are the language's, as + is int's, not Go that std binds.
	for name, src := range stdlib.Prelude() {
		if name == "builtin.ergo" {
			continue
		}
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatalf("prelude %s: %v", name, err)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *syntax.FuncDecl:
				if d.Extern != nil {
					if target, _ := d.Extern.Split(); runtimeTarget(target) {
						out = append(out, "prelude."+d.Name.Name)
					}
				}
			case *syntax.TypeDecl:
				if d.Extern != nil {
					if target, _ := d.Extern.Split(); runtimeTarget(target) {
						out = append(out, "prelude."+d.Name.Name)
					}
				}
			}
		}
	}
	for _, path := range stdlib.Packages() {
		p, err := check.Std.Import(path)
		if err != nil {
			t.Fatalf("check.Std.Import(%q): %v", path, err)
		}
		for _, f := range p.Funcs {
			if f.Decl != nil && f.Decl.Extern != nil {
				if target, _ := f.Decl.Extern.Split(); runtimeTarget(target) {
					out = append(out, p.Name+"."+f.Name)
				}
			}
		}
		for _, tn := range p.Types {
			if tn.Decl != nil && tn.Decl.Extern != nil {
				if target, _ := tn.Decl.Extern.Split(); runtimeTarget(target) {
					out = append(out, p.Name+"."+tn.Name)
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

// runtimeTarget reports a Go import path of the Ergo runtime.
func runtimeTarget(path string) bool {
	return path == "github.com/cevr/ergo/runtime" || strings.HasPrefix(path, "github.com/cevr/ergo/runtime/")
}

// stdGoShareProblems compares the externs found with the ledger's rows and
// the ceilings, and returns each disagreement.
func stdGoShareProblems(externs []string, rows map[string]stdGoShareRow, ceiling map[string]int) []string {
	var out []string
	count := map[string]int{}
	seen := map[string]bool{}
	for _, key := range externs {
		seen[key] = true
		row, ok := rows[key]
		if !ok {
			out = append(out, fmt.Sprintf("std extern %s binds the Ergo runtime and has no row in testdata/std-go-share.txt: class it (a library call binds Go through import go, a computation is Ergo source)", key))
			continue
		}
		count[row.class]++
	}
	for _, key := range slices.Sorted(mapsKeys(rows)) {
		row := rows[key]
		needsUnit, known := stdGoShareClasses[row.class]
		switch {
		case !known:
			out = append(out, fmt.Sprintf("testdata/std-go-share.txt:%d: %s has the class %q; want provider, host, oracle, library, language, computation or type", row.line, key, row.class))
		case needsUnit && row.unit == "":
			out = append(out, fmt.Sprintf("testdata/std-go-share.txt:%d: %s is %s and names no unit that moves it", row.line, key, row.class))
		}
		if !seen[key] {
			out = append(out, fmt.Sprintf("testdata/std-go-share.txt:%d: %s is no std extern of the Ergo runtime now; delete its row", row.line, key))
		}
	}
	for _, class := range slices.Sorted(mapsKeys(ceiling)) {
		n, most := count[class], ceiling[class]
		switch {
		case n > most:
			out = append(out, fmt.Sprintf("std binds %d %s externs in the Ergo runtime, over the ceiling %d: the Go share of std only falls", n, class, most))
		case n < most:
			out = append(out, fmt.Sprintf("std binds %d %s externs in the Ergo runtime now; lower stdGoShareCeiling[%q] from %d to %d", n, class, class, most, n))
		}
	}
	for class := range count {
		if _, ok := ceiling[class]; !ok {
			out = append(out, fmt.Sprintf("the class %s has no ceiling in stdGoShareCeiling", class))
		}
	}
	return out
}

// TestStdGoShareRule checks the ledger's rule on planted inputs, so that a
// rule that admits too much fails even while std agrees with the ledger: a
// new extern with no row, a class over its ceiling, a stale row, a row with
// no unit, and a class under its ceiling are each refused, and the agreeing
// input is not.
func TestStdGoShareRule(t *testing.T) {
	rows := map[string]stdGoShareRow{
		"bits.Len":   {class: "library", unit: "NP4f-1", line: 1},
		"actor.Self": {class: "provider", line: 2},
	}
	ceiling := map[string]int{"library": 1, "provider": 1}
	agree := []string{"actor.Self", "bits.Len"}
	if p := stdGoShareProblems(agree, rows, ceiling); len(p) != 0 {
		t.Fatalf("the agreeing ledger is refused: %v", p)
	}
	withRow := func(key string, row stdGoShareRow) map[string]stdGoShareRow {
		m := map[string]stdGoShareRow{key: row}
		for k, v := range rows {
			m[k] = v
		}
		return m
	}
	for _, c := range []struct {
		name    string
		externs []string
		rows    map[string]stdGoShareRow
		ceiling map[string]int
		want    string
	}{
		{"unclassed", append(slices.Clone(agree), "bits.Len64"), rows, ceiling, "has no row"},
		{"rises", append(slices.Clone(agree), "bits.Len64"), withRow("bits.Len64", stdGoShareRow{class: "library", unit: "NP4f-1", line: 3}), ceiling, "over the ceiling"},
		{"stale", []string{"actor.Self"}, rows, map[string]int{"library": 0, "provider": 1}, "delete its row"},
		{"no unit", append(slices.Clone(agree), "cmp.Less"), withRow("cmp.Less", stdGoShareRow{class: "computation", line: 3}), map[string]int{"library": 1, "provider": 1, "computation": 1}, "names no unit"},
		{"falls", []string{"actor.Self"}, map[string]stdGoShareRow{"actor.Self": rows["actor.Self"]}, ceiling, "lower stdGoShareCeiling"},
		{"unknown class", agree, withRow("x.Y", stdGoShareRow{class: "misc", line: 3}), ceiling, "has the class"},
	} {
		p := stdGoShareProblems(c.externs, c.rows, c.ceiling)
		if !slices.ContainsFunc(p, func(s string) bool { return strings.Contains(s, c.want) }) {
			t.Errorf("%s: want a problem with %q, got %v", c.name, c.want, p)
		}
	}
}
