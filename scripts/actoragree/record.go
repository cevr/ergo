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

func canon(out []byte) string {
	var ds, rest []string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.HasPrefix(l, "d ") {
			ds = append(ds, l)
		} else if l != "" {
			rest = append(rest, l)
		}
	}
	key := func(l string) int {
		f := strings.Fields(l)
		a, _ := strconv.Atoi(f[1])
		b, _ := strconv.Atoi(f[2])
		return a*1000 + b
	}
	sort.SliceStable(ds, func(i, j int) bool { return key(ds[i]) < key(ds[j]) })
	sort.Strings(rest)
	s := ""
	for _, l := range append(ds, rest...) {
		s += l + "\n"
	}
	return s
}

func record(dir, ergo, to string, seed uint64, n int) {
	must(os.MkdirAll(to, 0o755))
	must(os.MkdirAll(filepath.Join(dir, "two"), 0o755))
	p1, err := build(dir, ergo, "actoragree", player, "player")
	must(err)
	p2, err := build(filepath.Join(dir, "two"), ergo, "actoragree2", player2, "player2")
	must(err)
	var scripts, want strings.Builder
	for i := range n {
		s := gen(rand.New(rand.NewPCG(seed+uint64(i), 0xac70)))
		out, err := run(p1, s.ints()...)
		must(err)
		fmt.Fprintf(&scripts, "script %s\n", s.text())
		fmt.Fprintf(&want, "== script %s\n%s", s.text(), canon(out))
	}
	for i := range n {
		x := strings.Join(words(gen2(rand.New(rand.NewPCG(seed+uint64(i), 0xac71)))), " ")
		out, err := run(p2, strings.Fields(x)...)
		must(err)
		fmt.Fprintf(&scripts, "play2 %s\n", x)
		fmt.Fprintf(&want, "== play2 %s\n%s", x, out)
	}
	must(os.WriteFile(filepath.Join(to, "scripts"), []byte(scripts.String()), 0o644))
	must(os.WriteFile(filepath.Join(to, "want"), []byte(want.String()), 0o644))
}
