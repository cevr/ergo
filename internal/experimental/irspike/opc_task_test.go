package irspike

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIRFrameTasksMatchSource is the seeded property over bodies that start
// a task with task.Go on their frame scope (FLIP OPC-TASK,
// GenerateFrameTask): a task's value, its failure through the Wait, and an
// exit action around it print the same under both lowerings, and the
// functions have IR bodies. A failing seed prints the Ergo source, both
// outcomes and its replay command.
//
// It builds Go because the task runs on a goroutine runtime/v1 starts under
// the frame scope; only the compiled program runs it.
//
// Mutant opc-task-frame-scope-dropped: task.Go is passed a nil frame scope
// in place of the body's, so starting the task panics.
func TestIRFrameTasksMatchSource(t *testing.T) {
	f7Property(t, "TestIRFrameTasksMatchSource", GenerateFrameTask, frameTaskFuncs...)
}

// TestIRFrameTasksHaveBodies checks in process, on LowerIR's report, that
// GenerateFrameTask's bodies that start a task have IR bodies.
//
// Mutant opc-task-call-refused: a call that starts a task is refused again,
// so they keep their source bodies.
func TestIRFrameTasksHaveBodies(t *testing.T) {
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		text := GenerateFrameTask(seed)
		file := filepath.Join(t.TempDir(), "p.ergo")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatalf("seed %d: the program does not check: %v\n%s", seed, err, text)
		}
		_, rep, err := lower.LowerIR(u)
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, text)
		}
		for _, f := range frameTaskFuncs {
			if !slices.Contains(rep.IR, f) {
				t.Errorf("seed %d: %s has no IR body (IR bodies: %v, fallbacks: %v)\n%s", seed, f, rep.IR, rep.Fallback, text)
			}
		}
	}
}
