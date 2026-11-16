// Command outbox is the hand Go control of examples/outbox
// (benchmarks/stores/README.md): the same command line, the same script
// and bench workloads and the same output, over an outbox and a sink
// written as a Go programmer writes them (model.go). scripts/opcount
// builds it from this folder's non-test files alone, as a module with no
// dependencies, and measures it beside the Ergo program
// (examples/outbox/workload).
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const usage = "usage: outbox < SCRIPT (commit, refuse, deliver, wait and list lines) | outbox bench N"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// line is one command of a script.
type line struct {
	verb             string // commit, refuse, deliver, wait or list
	doc, text, topic string
	version          int64
	n                int
	topics           []string
}

// whole is the whole number text spells, if it is one and not negative.
func whole(text string) (int, bool) {
	n, err := strconv.Atoi(text)
	return n, err == nil && n >= 0
}

// lineOf is the command the words w spell; ok is false when they spell none.
func lineOf(w []string) (l line, ok bool) {
	switch w[0] {
	case "commit":
		if len(w) < 4 {
			return l, false
		}
		v, ok := whole(w[2])
		return line{verb: "commit", doc: w[1], version: int64(v), text: w[3], topics: w[4:]}, ok
	case "refuse":
		if len(w) != 3 {
			return l, false
		}
		n, ok := whole(w[2])
		return line{verb: "refuse", topic: w[1], n: n}, ok
	case "deliver", "list":
		return line{verb: w[0]}, len(w) == 1
	case "wait":
		if len(w) != 2 {
			return l, false
		}
		n, ok := whole(w[1])
		return line{verb: "wait", n: n}, ok
	}
	return l, false
}

// run is the program: its exit status for args and stdin.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "bench" {
		n, ok := whole(args[1])
		if !ok {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		fmt.Fprintln(stdout, bench(n))
		return 0
	}
	if len(args) != 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	text, err := io.ReadAll(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "outbox: %v\n", err)
		return 1
	}
	var lines []line
	for i, raw := range strings.Split(string(text), "\n") {
		code, _, _ := strings.Cut(raw, "#")
		w := strings.Fields(code)
		if len(w) == 0 {
			continue
		}
		l, ok := lineOf(w)
		if !ok {
			fmt.Fprintf(stderr, "outbox: line %d: %s is not a command\n", i+1, strings.TrimSpace(raw))
			return 2
		}
		lines = append(lines, l)
	}
	for _, p := range play(lines) {
		fmt.Fprintln(stdout, p)
	}
	return 0
}

// epoch is Unix 0, where the clock starts.
var epoch = time.Unix(0, 0)

// msText is t as milliseconds since Unix 0.
func msText(t time.Time) string { return strconv.FormatInt(t.Sub(epoch).Milliseconds(), 10) + "ms" }

// stateText is e's delivery as a line shows it.
func stateText(e Entry) string {
	switch e.State {
	case Retrying:
		return "retrying at " + msText(e.At) + " after " + strconv.Itoa(e.Attempts) + " failed"
	case Delivered:
		return "delivered after " + strconv.Itoa(e.Attempts) + " sends"
	case Dead:
		return "dead after " + strconv.Itoa(e.Attempts) + " sends: " + e.Reason
	}
	return "pending"
}

// deliver sends at most limit due entries at now and settles each, and is
// what each send did.
func deliver(o *Outbox, s *Sink, limit int, now time.Time) []string {
	var lines []string
	for _, e := range o.Due(limit, now) {
		reason, sent := s.Send(Message{ID: e.ID, Topic: e.Topic, Body: e.Body})
		after, ok := o.Settle(e.ID, sent, reason, now)
		if !ok {
			lines = append(lines, e.ID+" was settled by another delivery")
			continue
		}
		lines = append(lines, e.ID+" "+e.Topic+": "+stateText(after))
	}
	return lines
}

// play plays lines on a clock that starts at Unix 0, and is what it prints.
func play(lines []line) []string {
	o, s := NewOutbox(), NewSink(0)
	now := epoch
	var out []string
	for _, l := range lines {
		at := msText(now)
		switch l.verb {
		case "commit":
			drafts := make([]Draft, 0, len(l.topics))
			for _, t := range l.topics {
				drafts = append(drafts, Draft{Topic: t, Body: l.text})
			}
			made, current, ok := o.Commit(l.doc, l.version, l.text, drafts, now)
			if !ok {
				out = append(out, fmt.Sprintf("%s commit %s from %d: refused: the version is %d", at, l.doc, l.version, current))
				continue
			}
			ids := make([]string, 0, len(made))
			for _, e := range made {
				ids = append(ids, e.ID+" "+e.Topic)
			}
			out = append(out, fmt.Sprintf("%s commit %s to version %d: %s", at, l.doc, l.version+1, strings.Join(ids, ", ")))
		case "refuse":
			s.Refuse(l.topic, l.n)
		case "deliver":
			sent := deliver(o, s, 10, now)
			if len(sent) == 0 {
				out = append(out, at+" deliver: nothing is due")
			}
			for _, p := range sent {
				out = append(out, at+" deliver "+p)
			}
		case "wait":
			now = now.Add(time.Duration(l.n) * time.Millisecond)
		case "list":
			for _, e := range o.Entries() {
				out = append(out, at+" "+e.ID+" "+e.Topic+": "+stateText(e))
			}
			out = append(out, fmt.Sprintf("%s taken by the sink: %d", at, len(s.Taken())))
		}
	}
	return out
}

// bench is n changes, each against a new outbox and sink: it commits
// doc-1 with three notifications and runs one delivery pass.
func bench(n int) string {
	drafts := []Draft{{Topic: "t1", Body: "b"}, {Topic: "t2", Body: "b"}, {Topic: "t3", Body: "b"}}
	lines, taken := 0, 0
	for i := 0; i < n; i++ {
		o, s := NewOutbox(), NewSink(0)
		o.Commit("doc-1", 0, "b", drafts, epoch)
		lines += len(deliver(o, s, 3, epoch))
		taken += len(s.Taken())
	}
	return fmt.Sprintf("changes %d: delivery lines %d, taken by the sinks %d", n, lines, taken)
}
