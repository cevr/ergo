package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func record(dir, ergo, to string, seed uint64, n int) {
	must(os.MkdirAll(to, 0o755))
	var ss []script
	for i := range n {
		ss = append(ss, gen(rand.New(rand.NewPCG(seed+uint64(i), 0x5c09e))))
	}
	must(os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module scopeagree\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "main.ergo"), []byte(program(ss)), 0o644))
	prog := filepath.Join(dir, "player")
	_, err := run(ergo, "build", "-o", prog, dir)
	must(err)
	var scripts, want strings.Builder
	for i, s := range ss {
		out, err := run(prog, strconv.Itoa(i))
		must(err)
		es, err := parse(out)
		must(err)
		if why := scopeOrders(s, es); why != "" {
			must(fmt.Errorf("the Go route: %s", why))
		}
		sort.SliceStable(es, func(a, b int) bool { return es[a].task < es[b].task })
		fmt.Fprintf(&scripts, "%s\n", s.text())
		fmt.Fprintf(&want, "== %s\n", s.text())
		for _, e := range es {
			fmt.Fprintf(&want, "%d %d %d %d\n", e.at, e.task, e.code, e.arg)
		}
	}
	must(os.WriteFile(filepath.Join(to, "scripts"), []byte(scripts.String()), 0o644))
	must(os.WriteFile(filepath.Join(to, "want"), []byte(want.String()), 0o644))
}
