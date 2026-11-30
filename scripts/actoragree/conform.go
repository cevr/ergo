package main

// The departures the Go route has no counterpart for (NB-5A r6): a crash
// during a restart (the fresh state defects) and a supervisor that ends
// while children start. The native runner logs, for N seeds each, the
// signals of a model in models/supervise where they happen
// (`actor_test_bin --conform-sup SEED`, `--conform-shut SEED`), and
// `ergo conform` checks each trace against its model: supervise.ergo's
// Design (with --stutter, since a crash's State read logs nothing) and
// shutdown.ergo's Shutdown. The expected lines are the model's, not a
// list of invariant lines.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func conform(dir, ergo string, seed uint64, n int) int {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if _, err := run("make", "-s", "-C", "compiler/nativert", "actor_test_bin"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	native := filepath.Join("compiler", "nativert", "actor_test_bin")
	defer os.Remove(native)
	modes := []struct{ flag, machine, name string }{
		{"--conform-sup", "Design", "a crash during a restart"},
		{"--conform-shut", "Shutdown", "a supervisor ending while children start"},
	}
	total := 0
	for _, m := range modes {
		bad, lines, freshFails := 0, 0, 0
		for i := range n {
			sd := strconv.FormatUint(seed+uint64(i), 10)
			out, err := run(native, m.flag, sd)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			lines += strings.Count(string(out), "\n")
			freshFails += strings.Count(string(out), `"Fresh","args":{"ok":false}`)
			trace := filepath.Join(dir, strings.TrimPrefix(m.flag, "--")+"-"+sd+".jsonl")
			if err := os.WriteFile(trace, out, 0o644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			args := []string{"conform", "models/supervise", "--machine", m.machine, "--trace", trace}
			if m.machine == "Design" {
				args = append(args, "--stutter")
			}
			if verdict, err := run(ergo, args...); err != nil {
				fmt.Printf("%s seed %s: %v\n%s%s", m.flag, sd, err, verdict, out)
				bad++
			}
		}
		fmt.Printf("actoragree: %s, %d native traces (%d lines, %d fresh-state defects) against models/supervise %s, %d mismatches\n", m.name, n, lines, freshFails, m.machine, bad)
		total += bad
	}
	if total != 0 {
		return 1
	}
	return 0
}
