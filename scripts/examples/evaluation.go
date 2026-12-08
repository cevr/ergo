package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cevr/ergo/internal/report"
)

// checkTarget uses the same package and default seed as the native test
// leg. A skipped or bounded obligation is visible, never called agreement.
// It evaluates with the law-verdict store off (tool, lawCacheOff), so
// every law it reports was evaluated and none is stored: the native leg
// then runs each law (or prints a native run's cached verdict), and the
// comparison is of two runners, never of one verdict with itself. On a
// missed program it takes the result of the key's check (keyed), made
// with the store off too.
func (r *runner) checkTarget(p *program, target, leg string) *report.Evaluation {
	o, err := r.tool(r.cfg.testTimeout, "check", target)
	if err != nil || !o.Passed() {
		r.toolFailed(p, leg, o, err)
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(o.Stdout))
	e, why := checkedEvaluation(dec)
	if why == "" && dec.More() {
		why = "no valid evaluation envelope"
	}
	if why != "" {
		fmt.Fprintf(r.out, "FAIL %s: %s: %s\n", p.name, leg, why)
		r.fail(p.name + ": " + leg)
		return nil
	}
	return e
}

// checkModule runs one `ergo check DIR/...` for a program of packages and
// returns each package's evaluation, by its import path (TEST-one): the
// command prints one envelope per package, in the order its test run
// printed the packages (order). It returns nil when the run or any of its
// envelopes is not what checkTarget accepts; the caller then checks each
// package alone, which reports it as before.
func (r *runner) checkModule(p *program, order []string) map[string]*report.Evaluation {
	o, err := r.tool(r.cfg.timeout*time.Duration(len(order)), "check", filepath.Join(p.dir, "..."))
	if err != nil || o.OverCap() != "" || o.TimedOut || !o.Passed() {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(o.Stdout))
	out := map[string]*report.Evaluation{}
	for _, pkg := range order {
		e, why := checkedEvaluation(dec)
		if why != "" {
			return nil
		}
		out[pkg] = e
	}
	if dec.More() {
		return nil
	}
	return out
}

// checkedEvaluation decodes the next check envelope of dec and returns its
// evaluation, or why it is not a valid one.
func checkedEvaluation(dec *json.Decoder) (*report.Evaluation, string) {
	var envelope struct {
		Checked    bool               `json:"checked"`
		Evaluation *report.Evaluation `json:"evaluation"`
	}
	if err := dec.Decode(&envelope); err != nil || !envelope.Checked || envelope.Evaluation == nil || envelope.Evaluation.SchemaVersion != report.EvaluationSchemaVersion {
		return nil, "no valid evaluation envelope"
	}
	var statuses []string
	for _, o := range envelope.Evaluation.Obligations {
		statuses = append(statuses, o.Status)
	}
	if envelope.Evaluation.Status != report.EvaluationStatus(statuses) {
		return nil, "inconsistent evaluation summary"
	}
	return envelope.Evaluation, ""
}

type nativeEvaluation struct {
	status, evidence string
	cases            int
}

// nativeCases reads the case count of a native verdict's detail: "(3
// cases)" and "(proved: all 3 cases)".
var nativeCases = regexp.MustCompile(`^\((?:proved: (?:all )?)?(\d+) cases?\)`)

// nativeWitnessCases reads the count a sometimes law's witness names:
// "(proved: witness found at case 2 of 3, every value: ...)" is one case of
// 3, not a single case.
var nativeWitnessCases = regexp.MustCompile(`^\(proved: witness found at case \d+ of (\d+),`)

// nativeCaseCount reads the number of cases a native verdict's detail names.
func nativeCaseCount(details string) (int, bool) {
	for _, re := range []*regexp.Regexp{nativeCases, nativeWitnessCases} {
		if m := re.FindStringSubmatch("(" + details); m != nil {
			n, err := strconv.Atoi(m[1])
			return n, err == nil
		}
	}
	return 0, false
}

// proofMark ends a verdict line a proof answered (cmd/ergo affected.go,
// provedLine): where the verdict came from, not what it is.
var proofMark = regexp.MustCompile(` \(proof [0-9a-f]+ at [^)]*\)$`)

// nativeEvaluations reads the native runner's verdict lines, not its
// summary (exit 0 alone would also accept missing or skipped obligations).
func nativeEvaluations(stdout []byte) map[string]nativeEvaluation {
	out := map[string]nativeEvaluation{}
	for _, line := range strings.Split(string(stdout), "\n") {
		var v nativeEvaluation
		switch {
		case strings.HasPrefix(line, "ok "):
			line, v.status, v.evidence, v.cases = strings.TrimPrefix(line, "ok "), "passed", "evaluated", 1
		case strings.HasPrefix(line, "FAIL ") && !strings.HasPrefix(line, "FAIL ("):
			line, v.status = strings.TrimPrefix(line, "FAIL "), "refuted"
		case strings.HasPrefix(line, "skip "):
			line, v.status = strings.TrimPrefix(line, "skip "), "skipped"
		default:
			continue
		}
		// The marks of a verdict the evaluator decided or the store kept
		// (test-speed FT1, FT2) say where it came from, not what it is.
		line = proofMark.ReplaceAllString(line, "")
		for _, mark := range []string{" (evaluated)", " (cached)"} {
			line = strings.TrimSuffix(line, mark)
		}
		name, details, _ := strings.Cut(line, " (")
		name, _, _ = strings.Cut(name, ":")
		if details != "" && v.status == "passed" {
			v.evidence = "tested"
			if strings.HasPrefix(details, "proved:") || strings.HasPrefix(details, "proved by ") {
				v.evidence = "proved"
			}
			if n, ok := nativeCaseCount(details); ok {
				v.cases = n
			}
		}
		out[name] = v
	}
	return out
}

func (r *runner) compareEvaluation(p *program, leg string, e *report.Evaluation, stdout []byte) {
	native := nativeEvaluations(stdout)
	seen := map[string]bool{}
	fail := func(name, why string) {
		fmt.Fprintf(r.out, "FAIL %s: %s: %s: %s\n", p.name, leg, name, why)
		r.fail(p.name + ": " + leg)
	}
	for _, o := range e.Obligations {
		seen[o.Name] = true
		switch o.Status {
		case "skipped", "incomplete", "not run":
			fmt.Fprintf(r.out, "skip %s: %s: %s: %s (%s); native test still runs\n", p.name, leg, o.Name, o.Status, o.Reason)
		case "native":
			// A law over a Go-backed provider (types.md, Laws 10): the check
			// runs no Go, so the native run must have run it and passed.
			if n, ok := native[o.Name]; !ok || n.status != "passed" {
				fail(o.Name, fmt.Sprintf("check native (%s), but the native run did not pass it (native %s; present %t)", o.Reason, n.status, ok))
			} else {
				fmt.Fprintf(r.out, "native %s: %s: %s runs only natively, and `%s` passed it (%s)\n", p.name, leg, o.Name, o.Replay, n.evidence)
			}
		case "passed":
			n, ok := native[o.Name]
			if !ok || n.status != "passed" || n.evidence != o.Evidence || (o.Machine == nil && n.cases != o.Cases) {
				fail(o.Name, fmt.Sprintf("check %s/%s (%d cases), native %s/%s (%d cases; present %t)", o.Status, o.Evidence, o.Cases, n.status, n.evidence, n.cases, ok))
			} else {
				fmt.Fprintf(r.out, "ok %s: %s: %s agrees (%s)\n", p.name, leg, o.Name, o.Evidence)
			}
		default:
			fail(o.Name, "check "+o.Status+": "+o.Reason)
		}
	}
	for name := range native {
		if !seen[name] {
			fail(name, "native obligation missing from check")
		}
	}
	if len(e.Obligations) == 0 && len(native) == 0 {
		fmt.Fprintf(r.out, "ok %s: %s (no obligations)\n", p.name, leg)
	}
}
