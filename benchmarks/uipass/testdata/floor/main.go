// Command floor is the Go floor of uipass (benchmarks/uipass/cmd/uipass):
// hand Go that updates only what changed. It keeps the host's copy of the
// screen (one text per node, as ui.Mirror keeps a node) and, per pass,
// formats the one text the state change touches, stores it if it differs
// and records one Set op (UI-COMPILE's r/floor). Run as
// `floor bench MODE N`; it prints the ops of the N passes after two warm
// ones, as uipass does.
package main

import (
	"fmt"
	"os"
	"strconv"
)

const rows = 200

// reps is how many times the floor does each pass: one pass of the floor is
// a few hundred instructions, too short for scripts/opcount to sample its
// parts, so each pass runs reps times (each one a real change) and its ops
// count once. Divide the floor's per-pass numbers by reps.
const reps = 10000

type op struct {
	id   int
	text string
}

type screen struct {
	texts []string // the host's copy: node id -> text
	ops   []op
}

//go:noinline
func (s *screen) set(id int, text string) {
	s.ops = s.ops[:0]
	if s.texts[id] == text {
		return
	}
	s.texts[id] = text
	s.ops = append(s.ops, op{id, text})
}

func main() {
	if len(os.Args) != 4 || os.Args[1] != "bench" {
		fmt.Fprintln(os.Stderr, "usage: floor bench MODE N")
		os.Exit(2)
	}
	mode := os.Args[2]
	iters, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Fprintln(os.Stderr, "floor: N is not a count")
		os.Exit(2)
	}
	s := &screen{texts: make([]string, 2+2*rows), ops: make([]op, 0, 4)}
	s.texts[0] = "tick 0"
	s.texts[1] = "running"
	for i := 0; i < rows; i++ {
		s.texts[2+2*i] = "row " + strconv.Itoa(i) + " 0"
		s.texts[3+2*i] = "go"
	}
	ops := 0
	for t := 0; t < iters+2; t++ {
		for r := 0; r < reps; r++ {
			pass(s, mode, t*reps+r)
		}
		if t >= 2 {
			ops += len(s.ops)
		}
	}
	fmt.Printf("ops %d\n", ops)
}

// pass is one pass of the floor: the text the state change at step t
// touches, set (an op) when it differs.
func pass(s *screen, mode string, t int) {
	switch mode {
	case "none-comp":
		s.ops = s.ops[:0]
	case "tick-comp", "tick-inline", "tick-same":
		s.set(0, "tick "+strconv.Itoa(t%2))
	case "row-comp", "row-inline", "row-same":
		k := rows / 2
		s.set(2+2*k, "row "+strconv.Itoa(k)+" "+strconv.Itoa(t%2))
	case "form-inline", "form-comp":
		// the form's changing text sits where the tick does
		s.set(0, "saved "+strconv.Itoa(t%2)+" times")
	default:
		fmt.Fprintln(os.Stderr, "floor: unknown mode "+mode)
		os.Exit(2)
	}
}
