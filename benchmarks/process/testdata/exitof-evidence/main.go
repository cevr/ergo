// exitof-evidence compares private, isolated variants of the existing
// untimed benchmark; it is not a product fix or a semantic acceptance test.
//
// Use the held product's lane-built ergo: build benchmarks/process/cmd/processbench
// with -work for EMITTED_MODULE, and run scripts/opcount -control -work on
// benchmarks/process/run for its matching control-bin. Run this program
// with those two paths and a fresh scratch directory, under the run budget.
// The overlays do not write into the emitted module.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"ergo.local/prototype/internal/experimental/irspike"
	"ergo.local/prototype/internal/opcount"
	"ergo.local/prototype/internal/sketch/build"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 4 {
		return fmt.Errorf("usage: exitof-evidence EMITTED_MODULE HAND_GO_CONTROL_BIN SCRATCH")
	}
	mod, control, scratch := os.Args[1], os.Args[2], os.Args[3]
	if !filepath.IsAbs(mod) || !filepath.IsAbs(control) || !filepath.IsAbs(scratch) {
		return fmt.Errorf("use absolute paths")
	}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return err
	}
	_, ir, err := irspike.ErgoToolchains()
	if err != nil {
		return err
	}
	tc := build.HostToolchain()
	tc.Go, tc.Root = filepath.Join(ir.GOROOT, "bin", "go"), ir.GOROOT
	tc.GoBuild = true
	list := exec.Command(tc.Go, "list", "-f", "{{.Dir}}", "ergo.local/prototype/runtime/v1")
	list.Dir, list.Env = mod, tc.Command(build.Module{Dir: mod}, "").Env
	dir, err := list.Output()
	if err != nil {
		return err
	}
	task, runtimeTask := filepath.Join(mod, "std", "task", "task.go"), filepath.Join(strings.TrimSpace(string(dir)), "task.go")
	source, err := os.ReadFile(task)
	if err != nil {
		return err
	}
	runtimeSource, err := os.ReadFile(runtimeTask)
	if err != nil {
		return err
	}
	// An IR-style failure branch uses a direct named error arm. Leave
	// every ownership operation intact: openScopeOf/listLet still register
	// a taken Task parameter, even after treeIR.leaf stops falling back.
	direct, err := replace(source, fallbackBranch, directBranch)
	if err != nil {
		return err
	}
	// Prototype only: this re-arms the embedded entry on an explicit Hand.
	// It does not model return/queue transfers or prove the full invariants
	// needed by a production reusable-entry design.
	transfer, err := replace(runtimeSource, hand, handTransfer)
	if err != nil {
		return err
	}
	slot, err := replace(direct, register, slotRegister)
	if err != nil {
		return err
	}
	for _, edit := range [][2]string{
		{"ergo.TaskReason[T](ergo.Hand(own, t))", "ergo.TaskReason[T](t)\n\tlive = false"},
		{"ergo.Hand[struct{}](own, struct{}{})", "live = false"},
	} {
		if bytes.Count(slot, []byte(edit[0])) != 2 {
			return fmt.Errorf("static slot probe: wanted exactly two occurrences of %q", edit[0])
		}
		slot = bytes.ReplaceAll(slot, []byte(edit[0]), []byte(edit[1]))
	}
	hook, err := write(scratch, "hook.go", []byte(opcount.Hook))
	if err != nil {
		return err
	}
	type side struct{ name, bin string }
	sides := []side{{"hand-go", control}}
	for _, x := range []struct {
		name    string
		task    []byte
		runtime []byte
	}{
		{"baseline", nil, nil},
		{"direct", direct, nil},
		{"transfer", nil, transfer},
		{"both", direct, transfer},
		{"static-slot-projection", slot, nil},
	} {
		replacements := map[string]string{filepath.Join(mod, opcount.HookFile): hook}
		for target, content := range map[string][]byte{task: x.task, runtimeTask: x.runtime} {
			if content != nil {
				name := "runtime"
				if target == task {
					name = "task"
				}
				path, err := write(scratch, x.name+"-"+name+".go", content)
				if err != nil {
					return err
				}
				replacements[target] = path
			}
		}
		data, err := json.Marshal(map[string]any{"Replace": replacements})
		if err != nil {
			return err
		}
		overlay, err := write(scratch, x.name+".json", data)
		if err != nil {
			return err
		}
		tc.GOFLAGS = "-overlay=" + overlay + " -ldflags=-checklinkname=0"
		bin := filepath.Join(scratch, x.name)
		cmd := tc.Command(build.Module{Dir: mod}, bin)
		fmt.Println(cmd)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
		sides = append(sides, side{x.name, bin})
	}
	const rounds = 5
	rows := make(map[string][]float64)
	allocs := make(map[string][]float64)
	for round := range rounds {
		order := slices.Clone(sides)
		if round%2 != 0 {
			slices.Reverse(order)
		}
		for _, s := range order {
			var inst, obj [2]float64
			for i, n := range []int{100_000, 1_100_000} {
				var stdout bytes.Buffer
				metric := filepath.Join(scratch, s.name+"-metrics")
				cmd := exec.Command(s.bin, "bench", "run", fmt.Sprint(n))
				cmd.Env = append(os.Environ(), "GOMAXPROCS=1", "GOGC=off", opcount.HookVariable+"="+metric)
				cmd.Stdout, cmd.Stderr = &stdout, os.Stderr
				r, err := opcount.Count(cmd, 4<<30)
				if err != nil {
					return err
				}
				if id, why := r.Refusal(); id != "" {
					return fmt.Errorf("%s %s: %s", s.name, id, why)
				}
				if stdout.String() != fmt.Sprintf("%d\n", n*3/2) {
					return fmt.Errorf("%s output at %d: %q", s.name, n, stdout.String())
				}
				data, err := os.ReadFile(metric)
				if err != nil {
					return err
				}
				if _, err = fmt.Sscanf(string(data), "allocs %f", &obj[i]); err != nil {
					return err
				}
				inst[i] = float64(r.Instructions)
			}
			diff, alloc := (inst[1]-inst[0])/1e6, (obj[1]-obj[0])/1e6
			rows[s.name] = append(rows[s.name], diff)
			allocs[s.name] = append(allocs[s.name], alloc)
			fmt.Printf("round=%d %s instructions=%.2f allocations=%.3f\n", round+1, s.name, diff, alloc)
		}
	}
	for _, s := range sides {
		ins, alloc := slices.Clone(rows[s.name]), slices.Clone(allocs[s.name])
		ratios := make([]float64, rounds)
		for i := range ratios {
			ratios[i] = ins[i] / rows["hand-go"][i]
		}
		slices.Sort(ins)
		slices.Sort(alloc)
		slices.Sort(ratios)
		m := rounds / 2
		fmt.Printf("%-23s instructions %.2f spread %.2f%%, ratio %.3f [%.3f..%.3f], allocations %.3f [%.3f..%.3f]\n",
			s.name, ins[m], 100*(ins[rounds-1]-ins[0])/ins[m], ratios[m], ratios[0], ratios[rounds-1], alloc[m], alloc[0], alloc[rounds-1])
	}
	return nil
}

func replace(src []byte, old, new string) ([]byte, error) {
	anchor := []byte(old)
	if bytes.Count(src, anchor) != 1 {
		return nil, fmt.Errorf("probe requires exactly one occurrence of %q", old)
	}
	return bytes.Replace(src, anchor, []byte(new), 1), nil
}

func write(dir, base string, b []byte) (string, error) {
	p := filepath.Join(dir, base)
	return p, os.WriteFile(p, b, 0o644)
}

const fallbackBranch = `	var v_1 int
	if err != nil {
		err_1 := err
		ergo.TaskReason[T](ergo.Hand(own, t))
		return (Xtask__Exit[T, E]{}).of1(Xtask__Failed[E]{Error: any(err_1).(E)})
	} else {
		v_1 = v
	}
	var k int = v_1
	switch k {`

const directBranch = `	if err != nil {
		failure := err.(E)
		ergo.TaskReason[T](ergo.Hand(own, t))
		return (Xtask__Exit[T, E]{}).of1(Xtask__Failed[E]{Error: failure})
	}
	switch v {`

const hand = `func Hand[T any](h *Owned, v T) T {
	h.drop()
	return v
}`

const handTransfer = `func Hand[T any](h *Owned, v T) T {
	var e *entry
	if h != nil {
		e = h.e
	}
	h.drop()
	if e != nil && e.self != nil {
		e.self = nil
	}
	return v
}`

const register = `	fs := ergo.NewOwnerScope(env.Xtask)
	defer fs.End(nil)
	own := (&fs).Owner()
	ergo.Owning(own, t, func(owned *ergo.Task[T]) { (owned).Close(env.Xtask) })`

// Model a fixed live slot as a third, independent lowering. It opens the
// original scope only on the unwind path, so scope.End still joins defects.
// The already checked Task[int] workload has no result resource to drain.
const slotRegister = `	live := true
	defer func() {
		if !live {
			return
		}
		p := recover()
		fs := ergo.NewOwnerScope(env.Xtask)
		defer fs.End(nil)
		ergo.Owning((&fs).Owner(), t, func(owned *ergo.Task[T]) { owned.Close(env.Xtask) })
		if p != nil {
			panic(p)
		}
	}()`
