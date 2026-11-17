package lower

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/lower/ownrun"
)

// TestOwnershipRunModel is the model-based run test of the release
// lowering, on the text path (its generator and model are package ownrun;
// irspike's TestIRGuaranteeModel runs them on the IR) (#197 L8 B1; resources R5-R10, R21, R41, R43; plan section 3,
// the single-task part of the Quint machine ownership.qnt). It generates
// admitted bodies over: an acquisition (open, or give, whose callee
// returns its owned local, R10), a lend, a move by let, an explicit Close,
// a call of a taking function, a reassignment of a let mut (R41), a
// temporary (R43), if/else (its header a comparison, a starting try, or a
// match on a starting try), a for loop with break and continue (R6), a
// try of a failing call (R7), a defect in the body or in a Close (R9),
// and a stop at a generated point of a task, reached by a queue handshake
// (no fixed waits). A Go reference model of the frame's list (the Quint
// machine) runs the same body and predicts the trace of opens, uses and
// closes and the exit. Each seed is one program; the programs of a run are
// linked into one binary (buildAll). A failing seed prints the Ergo
// source, both traces and the replay command (ERGO_SEED=n).
//
// It builds Go because its subject is the emitted scope code on its
// failure, defect and stop paths: go/types cannot run them, and Ergo has
// no reference interpreter yet (test-speed T8).
//
// Mutants it catches that nothing else does (internal/sketch/lower
// mutants.json, L8-B1): release at function end, not iteration end; a
// statement's temporaries not released; a moved local still released; a
// reassignment does not release the old value; a returned local released
// by its frame; the branch releases skipped; a try's failure releases
// keyed as the header it starts (check mutants.json,
// try1-failure-shares-header-key).
func TestOwnershipRunModel(t *testing.T) {
	needsBuild(t)
	seeds, first := 48, 1
	if s := os.Getenv("ERGO_SEED"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("ERGO_SEED %q: %v", s, err)
		}
		first, seeds = n, 1
	}
	type runCase struct {
		name, src, want string
	}
	var cases []runCase
	var programs []*lowered
	for seed := first; seed < first+seeds; seed++ {
		src, want := ownrun.Generate(seed)
		name := fmt.Sprintf("ownrun_%d", seed)
		cases = append(cases, runCase{name, src, want})
		programs = append(programs, mustLower(t, name, src))
	}
	if os.Getenv("ERGO_SEED") == "" {
		// The R41 case few seeds reach (ownrun.Reassign).
		src, want := ownrun.Reassign()
		cases = append(cases, runCase{"ownrun_reassign", src, want})
		programs = append(programs, mustLower(t, "ownrun_reassign", src))
	}
	exes := buildAll(t, programs, true)
	if exes == nil {
		return
	}
	for i, c := range cases {
		cmd := exec.Command(exes[c.name])
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := runProgram(t, cmd)
		got := stdout.String()
		if err != nil {
			got += "defect\n"
		}
		if got != c.want {
			t.Errorf("seed %d (ERGO_SEED=%d replays)\n%s\ngot:\n%s\nwant:\n%s\nstderr:\n%s", first+i, first+i, numbered(c.src), got, c.want, stderr.String())
		}
	}
}

// numbered is src with line numbers.
func numbered(src string) string {
	var b strings.Builder
	for i, l := range strings.Split(src, "\n") {
		fmt.Fprintf(&b, "%3d  %s\n", i+1, l)
	}
	return b.String()
}
