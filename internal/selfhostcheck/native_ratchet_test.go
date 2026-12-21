package selfhostcheck

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// nativeKindsPath is the ratchet of the routes TestNativeAgreesWithGoRoute
// judges: one line per route and corpus kind, "ROUTE KIND lowers", "ROUTE
// KIND refused" or "ROUTE KIND disagrees REASON". The route is native
// (the deleted nativelower's objects) or a consumer of nativeRoutesPath. It
// is generated (nativeKindsCommand writes it) and a line only gets
// better: a lowering lane's Done is its kind's line moving to lowers.
var nativeKindsPath = filepath.Join("testdata", "native_kinds.ratchet")

const nativeKindsCommand = "ERGO_WRITE_RATCHET=1 go test -count=1 -run '^TestNativeAgreesWithGoRoute$' ./internal/selfhostcheck"

// nativeDisagreesEnv names, for the tool alone, a disagreement a ruling
// has named and a lowering lane owes: ROUTE:KIND=REASON, comma-separated.
// A line is written disagrees only when its kind disagrees and is named
// here.
const nativeDisagreesEnv = "ERGO_NATIVE_DISAGREES"

// nativeState is a kind's state on a route, worst last: every program
// lowers and agrees; some program is refused; some program lowers and
// disagrees.
type nativeState int

const (
	nativeLowers nativeState = iota
	nativeRefused
	nativeDisagrees
)

var nativeStateNames = []string{"lowers", "refused", "disagrees"}

// nativeLine is a line of the ratchet.
type nativeLine struct {
	state  nativeState
	reason string
}

// nativeRatchet is the ratchet as read, keyed "ROUTE KIND", and what this
// run saw of each key: how many of its programs ran and the worst outcome
// among them.
type nativeRatchet struct {
	lines map[string]nativeLine
	total map[string]int
	ran   map[string]int
	seen  map[string]nativeState
}

// readNativeRatchet reads the ratchet for the corpus entries on routes.
func readNativeRatchet(t *testing.T, entries []nativeEntry, routes []string) *nativeRatchet {
	t.Helper()
	r := &nativeRatchet{lines: map[string]nativeLine{}, total: map[string]int{}, ran: map[string]int{}, seen: map[string]nativeState{}}
	for _, route := range routes {
		for _, e := range entries {
			r.total[route+" "+e.Kind]++
		}
	}
	b, err := os.ReadFile(nativeKindsPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err == nil && os.Getenv("ERGO_WRITE_RATCHET") == "" {
		if why := nativeOracleMismatch(string(b), goOracle(t)); why != "" {
			t.Fatal(why)
		}
	}
	for _, l := range strings.Split(string(b), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.SplitN(l, " ", 4)
		s := -1
		if len(f) >= 3 {
			s = slices.Index(nativeStateNames, f[2])
		}
		if s < 0 || (nativeState(s) == nativeDisagrees) != (len(f) == 4) {
			t.Fatalf("%s: line %q: want ROUTE KIND lowers, ROUTE KIND refused or ROUTE KIND disagrees REASON (written by %s)", nativeKindsPath, l, nativeKindsCommand)
		}
		line := nativeLine{state: nativeState(s)}
		if len(f) == 4 {
			line.reason = f[3]
		}
		r.lines[f[0]+" "+f[1]] = line
	}
	return r
}

// nativeOraclePrefix starts the ratchet's line naming the Go toolchain
// its Go route ran on: the oracle's floor moves with the Go version and
// GOEXPERIMENT (a Go GC or compiler change), so a run on another Go is a
// deliberate re-baseline, never a silent change of the floor.
const nativeOraclePrefix = "# Oracle: "

// goOracle is the Go toolchain the Go route builds with: "GOVERSION
// GOEXPERIMENT=X" from the go command bin/ergo build runs.
func goOracle(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOVERSION", "GOEXPERIMENT").Output()
	if err != nil {
		t.Fatalf("go env: %v", err)
	}
	f := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	for len(f) < 2 {
		f = append(f, "")
	}
	return f[0] + " GOEXPERIMENT=" + f[1]
}

// nativeOracleMismatch is "" when ratchet names oracle as its Go, else
// why not.
func nativeOracleMismatch(ratchet, oracle string) string {
	for _, l := range strings.Split(ratchet, "\n") {
		if got, ok := strings.CutPrefix(l, nativeOraclePrefix); ok {
			if got == oracle {
				return ""
			}
			return fmt.Sprintf("%s was written on Go %s and this run's Go is %s: a Go upgrade moves the oracle's floor; re-baseline on purpose with %s", nativeKindsPath, got, oracle, nativeKindsCommand)
		}
	}
	return fmt.Sprintf("%s names no Go oracle (a %q line); write it with %s", nativeKindsPath, nativeOraclePrefix, nativeKindsCommand)
}

// allows is "" when the line of key admits a program's outcome s, else
// why not. A key with no line admits nothing but agreement until the
// tool writes it; in the tool's run every outcome of such a key is
// recorded and judged at the end.
func (r *nativeRatchet) allows(key string, s nativeState) string {
	line, ok := r.lines[key]
	switch {
	case !ok && os.Getenv("ERGO_WRITE_RATCHET") != "":
		return ""
	case !ok && s != nativeLowers:
		return fmt.Sprintf("%s has no line in %s; write it with %s", key, nativeKindsPath, nativeKindsCommand)
	case ok && s > line.state:
		return fmt.Sprintf("%s is listed %s in %s, and this program is %s: a line only gets better", key, nativeStateNames[line.state], nativeKindsPath, nativeStateNames[s])
	}
	return ""
}

// record notes a program's outcome.
func (r *nativeRatchet) record(key string, s nativeState) {
	r.ran[key]++
	r.seen[key] = max(r.seen[key], s)
}

// judge holds each key every program of which ran to its line: a key
// better than its line, or with no line, fails until the tool writes it;
// under ERGO_WRITE_RATCHET it rewrites the file instead, never making a
// line worse (a worse outcome has failed its program already).
func (r *nativeRatchet) judge(t *testing.T) {
	t.Helper()
	named := map[string]string{}
	for _, p := range strings.Split(os.Getenv(nativeDisagreesEnv), ",") {
		if k, why, ok := strings.Cut(p, "="); ok && why != "" {
			named[strings.Replace(k, ":", " ", 1)] = why
		}
	}
	write := os.Getenv("ERGO_WRITE_RATCHET") != ""
	out := map[string]nativeLine{}
	for k, l := range r.lines {
		if r.total[k] > 0 {
			out[k] = l
		}
	}
	for k, n := range r.total {
		if r.ran[k] != n {
			continue
		}
		s := r.seen[k]
		line, ok := r.lines[k]
		if ok && s >= line.state {
			continue
		}
		if !write {
			listed := "nowhere"
			if ok {
				listed = nativeStateNames[line.state]
			}
			t.Errorf("%s is %s, and %s lists it %s: run %s", k, nativeStateNames[s], nativeKindsPath, listed, nativeKindsCommand)
			continue
		}
		next := nativeLine{state: s}
		if s == nativeDisagrees {
			why, ok := named[k]
			if !ok {
				t.Errorf("%s disagrees with the Go route and no ruling names it (%s=%s=REASON)", k, nativeDisagreesEnv, strings.Replace(k, " ", ":", 1))
				continue
			}
			next.reason = why
		}
		out[k] = next
	}
	if !write || t.Failed() {
		return
	}
	var b strings.Builder
	b.WriteString("# Each route and corpus kind of TestNativeAgreesWithGoRoute and its state: lowers (every\n# program lowers and agrees), refused (some program is refused) or disagrees REASON (some\n# program lowers and disagrees, a fault a lowering lane owes). A line only gets better.\n# Generated by " + nativeKindsCommand + "\n" + nativeOraclePrefix + goOracle(t) + "\n")
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s %s", k, nativeStateNames[out[k].state])
		if out[k].reason != "" {
			b.WriteString(" " + out[k].reason)
		}
		b.WriteString("\n")
	}
	if err := os.WriteFile(nativeKindsPath, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
