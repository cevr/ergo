package eval

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestLawVerdictIsItsOwn holds a law's verdict to itself (scheduleSeed's
// rule: a case's schedule seed is the run's seed, the law's name and the
// case's number). Each seed generates a package of laws whose verdicts
// hang on the schedule: two tasks add to one sync.Ref with a back-edge
// between the read and the write, so some schedules lose an update, some
// laws drawing an argument and others not, among plain laws that run
// several cases. Each law's status, failing case and arguments must be
// the same in the whole package, in the package with its laws reversed,
// and run alone (Budget.Select). Before the counter restarted at each
// obligation, a law's schedules hung on the bodies the laws before it ran,
// so removing or reordering another law showed or hid a refutation (the
// work module's WorkLockAndRegistryConcurrentLinearizable, hidden by
// removing the law before it). A failing seed prints the source and the
// replay command. Mutant only it kills (testdata/mutants.json):
// eval-schedule-counter-spans-obligations.
func TestLawVerdictIsItsOwn(t *testing.T) {
	first, n := uint64(1), 12
	if s := os.Getenv("ERGO_SCHED_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, n = v, 1
	}
	refuted, held := 0, 0
	for seed := first; seed < first+uint64(n); seed++ {
		laws := schedLaws(seed)
		replay := fmt.Sprintf("replay: ERGO_SCHED_SEED=%d go test -run TestLawVerdictIsItsOwn ./internal/stage0/eval", seed)
		whole := schedVerdicts(t, laws, nil)
		reversed := make([]string, len(laws))
		for i, l := range laws {
			reversed[len(laws)-1-i] = l
		}
		back := schedVerdicts(t, reversed, nil)
		for name, v := range whole {
			if strings.HasPrefix(v, "refuted") {
				refuted++
			} else {
				held++
			}
			if back[name] != v {
				t.Fatalf("seed %d: %s gives %s in order and %s reversed\n%s\n%s", seed, name, v, back[name], strings.Join(laws, "\n"), replay)
			}
			alone := schedVerdicts(t, laws, func(n string) bool { return n == name })
			if alone[name] != v {
				t.Fatalf("seed %d: %s gives %s beside the others and %s alone\n%s\n%s", seed, name, v, alone[name], strings.Join(laws, "\n"), replay)
			}
		}
	}
	if n > 1 && (refuted == 0 || held == 0) {
		t.Fatalf("the seeds reached %d refuted and %d held race laws; want both", refuted, held)
	}
}

// schedLaws is seed's laws: race laws whose verdict hangs on the
// schedule, and plain laws of several cases before and between them.
func schedLaws(seed uint64) []string {
	r := rand.New(rand.NewPCG(seed, 0x5eed))
	var laws []string
	for k := range 4 + r.IntN(4) {
		switch r.IntN(3) {
		case 0:
			laws = append(laws, fmt.Sprintf("law Plain%d(x int) { x + %d != x }", k, 1+r.IntN(9)))
		case 1:
			laws = append(laws, fmt.Sprintf("law Race%d() { raced(%d) == %d }", k, 1+r.IntN(3), 0))
		default:
			laws = append(laws, fmt.Sprintf("law Drawn%d(x int) { raced(%d) == 0 || x %% %d == 0 }", k, 1+r.IntN(3), 2+r.IntN(3)))
		}
	}
	return laws
}

const schedPrelude = `import sync
import task

// raced is the updates two tasks lose adding n each to one Ref, with a
// back-edge between each read and its write.
func raced(n int) int {
	let r = sync.NewRef(0)
	let a = task.Go() { bump(r, n) }
	let b = task.Go() { bump(r, n) }
	let _ = a.Wait()
	let _ = b.Wait()
	2 * n - r.Get()
}

func bump(r sync.Ref[int], n int) int {
	for _ in 0..n {
		let v = r.Get()
		let mut spin = 0
		for i in 0..2 {
			spin = spin + i
		}
		r.Set(v + 1 + spin - spin)
	}
	0
}
`

// schedVerdicts runs laws in one package, the ones sel selects (nil: all),
// and gives each law's verdict: its status, failing case and arguments.
func schedVerdicts(t *testing.T, laws []string, sel func(string) bool) map[string]string {
	t.Helper()
	pkg := checked(t, schedPrelude+"\n"+strings.Join(laws, "\n\n")+"\n")
	b := DefaultBudget()
	if sel != nil {
		b.Select = func(name string) bool {
			title, _ := strings.CutPrefix(name, "law ")
			title, _, _ = strings.Cut(title, " ")
			return sel(title)
		}
	}
	rep, err := Run(pkg, b)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range rep.Results {
		title, _ := strings.CutPrefix(r.Name, "law ")
		title, _, _ = strings.Cut(title, " ")
		out[title] = fmt.Sprintf("%s case %d %v", r.Status, r.Case, r.Arguments)
	}
	return out
}
