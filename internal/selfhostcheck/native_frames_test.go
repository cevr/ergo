package selfhostcheck

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// defectFramesFixtures are programs that stop on a defect a few calls
// deep: one whose straight-line calls the IR and compiler/ssaopt inline
// (each frame of the Go route's report is then an inline site in the
// native line table), one whose callee has a loop (inlined by
// compiler/ssaopt, within its budget), and one whose call goes through a
// function value and stays a call (its frame a return address).
var defectFramesFixtures = map[string]string{
	"inlined": `func div(a int, b int) int {
	a / b
}

func mid(b int) int {
	div(10, b) + 1
}

func main() {
	let x = mid(0)
	let _ = x
}
`,
	"called": `func pick(xs []int, i int) int {
	let mut s = 0
	for k in 0..i {
		s = s + k
	}
	xs[i] + s
}

func walk(n int) int {
	let mut t = 0
	for k in 0..n {
		t = t + pick([]int{1, 2}, k)
	}
	t
}

func main() {
	let _ = walk(5)
}
`,
	"closure": `func picker() func([]int, int) int {
	func(xs []int, i int) int {
		let mut s = 0
		for k in 0..i {
			s = s + k
		}
		xs[i] + s
	}
}

func walk(n int) int {
	let p = picker()
	let mut t = 0
	for k in 0..n {
		t = t + p([]int{1, 2}, k)
	}
	t
}

func main() {
	let _ = walk(5)
}
`,
}

// framePos is one frame of a defect report: its source file, line and
// column (0 when the report gives none).
type framePos struct {
	file      string
	line, col int
}

// goReportFrames are the frames runtime/v1's report lists after its first
// line, innermost first: "F at FILE:LINE" for the frame that stopped and
// "F calls G at FILE:LINE:COL" for each call around it.
func goReportFrames(t *testing.T, report string) []framePos {
	t.Helper()
	var out []framePos
	for _, ln := range strings.Split(report, "\n")[1:] {
		ln = strings.TrimSpace(ln)
		at := strings.LastIndex(ln, " at ")
		if at < 0 {
			continue
		}
		parts := strings.Split(ln[at+4:], ":")
		p := framePos{file: parts[0]}
		if len(parts) > 1 {
			p.line, _ = strconv.Atoi(parts[1])
		}
		if len(parts) > 2 {
			p.col, _ = strconv.Atoi(parts[2])
		}
		out = append(out, p)
	}
	return out
}

// nativeReportFrames are the frames nativeagree frames names from the
// native executable's tables (debug.DefectFrames), innermost first, up to
// the first frame with no source position (the entry's). DefectFrames
// itself reads a call inlined at an address into a frame of its own
// (debug.InlineFrames), so the listing holds every frame the Go route
// reports.
func nativeReportFrames(t *testing.T, listing string) []framePos {
	t.Helper()
	var out []framePos
	for _, ln := range strings.Split(strings.TrimSpace(listing), "\n") {
		f := strings.Split(ln, "\t")
		if len(f) != 4 || f[1] == "" {
			break
		}
		line, _ := strconv.Atoi(f[2])
		col, _ := strconv.Atoi(f[3])
		out = append(out, framePos{file: f[1], line: line, col: col})
	}
	return out
}

// defectFramesAgree is DefectFramesAgreeWithGoRoute: for each fixture the
// native executable's defect report, its frames named by its own debug
// tables (positions, frame rules, inline sites), lists the source
// positions the Go route's report lists, in the same order: the frame
// that stopped by file and line (the Go route gives no column), each call
// around it by file, line and column.
//
// Mutants: nativelower-frames-not-reported (the defect routines skip
// ergo_frames_report), ssaopt-inline-site-dropped (an inlined op
// keeps the callee's place), debug-inline-frames-flat (DefectFrames
// reads no inline site), native-op-col-dropped (emit records no
// column).
func defectFramesAgree(t *testing.T, ctx context.Context, cli, tool, tmp string, rt []string) {
	for name, src := range defectFramesFixtures {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(tmp, "ir", "frames-"+name)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			ir := singleIR(t, ctx, cli, dir, dir)
			if why := nativeIRProgram(t, ctx, tool, dir, "frames", ir, rt); why != "" {
				t.Fatalf("native route refused: %s", why)
			}
			_, nerr, nst, err := boundedRun(t, ctx, filepath.Join(dir, "frames"))
			if err != nil {
				t.Fatal(err)
			}
			_, gerr, gst, err := boundedRun(t, ctx, filepath.Join(dir, "single.bin"))
			if err != nil {
				t.Fatal(err)
			}
			if nst != 2 || gst != 2 {
				t.Fatalf("want a defect on both routes: native status %d %q, go route status %d %q", nst, nerr, gst, gerr)
			}
			report := filepath.Join(dir, "frames.report")
			if err := os.WriteFile(report, []byte(nerr), 0o644); err != nil {
				t.Fatal(err)
			}
			listing, err := runCompiler(t, ctx, tool, "frames", filepath.Join(dir, "frames"), report)
			if err != nil {
				t.Fatalf("nativeagree frames: %v\n%s", err, listing)
			}
			native, goFrames := nativeReportFrames(t, listing), goReportFrames(t, gerr)
			if len(goFrames) == 0 {
				t.Fatalf("the Go route's report lists no frames:\n%s", gerr)
			}
			ok := len(native) == len(goFrames)
			for i := 0; ok && i < len(native); i++ {
				n, g := native[i], goFrames[i]
				ok = n.file == g.file && n.line == g.line && (g.col == 0 || n.col == g.col)
			}
			if !ok {
				t.Fatalf("native frames %v, go route frames %v\nnative report:\n%s\nframes:\n%s\ngo route report:\n%s", native, goFrames, nerr, listing, gerr)
			}
		})
	}
}
