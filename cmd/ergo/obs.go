package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/cevr/ergo/internal/linked/obs"
)

const obsHelp = `usage: ergo record [PATH] [-- ARGS...]
       ergo query ID [VIEW] [WORDS...] | ergo query ID..ID [VIEW] | ergo query ADDRESS VIEW | ergo query host
       ergo replay ID AT [CONDITION]
       ergo bench [PATH] [BASE]
       ergo ps [PID]

The observability commands (docs/specs/native-backend/observability.md):
one Api, compiler/obs's Observe, whose answers are data with store ids
(rec_, exp_, pt_). A new question is a new view of ergo query, never a
new command or flag. The views: summary, insights, events, spans, tree,
causes, waits, machines, actors, hotspots, regions, allocs, rc, heap,
why, stack, locals, next, back, in, out, host, pprof, otlp, perfetto.
A view whose data a later unit produces is refused NotRecorded, naming
that unit. --json writes each answer as one JSON object.

Exit status: 0 answered; 1 the observed program or check failed; 2
usage; 4 refused; 124 a deadline that named a hang; 130 stopped.
`

// obsCommand is `ergo WORD`, one of the five observability commands
// (docs/specs/native-backend/observability.md): the command line of
// compiler/obs's Observe over this host, compiler/obs/host's Run, lowered
// to Go (internal/linked/obs).
func obsCommand(word string) func(args []string) error {
	return func(args []string) error {
		out, err := obs.Run(context.Background(), append([]string{word}, args...))
		if err != nil {
			return exitStatusError{code: 1, message: "ergo " + word + ": " + err.Error()}
		}
		if len(out) != 3 {
			return exitStatusError{code: 1, message: fmt.Sprintf("ergo %s: the command line gave %d parts", word, len(out))}
		}
		os.Stdout.WriteString(out[1])
		os.Stderr.WriteString(out[2])
		status, err := strconv.Atoi(out[0])
		if err != nil {
			return exitStatusError{code: 1, message: "ergo " + word + ": status " + out[0]}
		}
		if status != 0 {
			return exitStatusError{code: status, handled: true}
		}
		return nil
	}
}
