// Command zzapply is a scratch tool (not committed): it applies (or, with
// -undo, reverts) one row of a mutant ledger by its exact from/to text.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type row struct {
	Name string `json:"name"`
	File string `json:"file"`
	From string `json:"from"`
	To   string `json:"to"`
}

func main() {
	undo := len(os.Args) > 3 && os.Args[3] == "-undo"
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var l struct{ Mutants []row `json:"mutants"` }
	if err := json.Unmarshal(b, &l); err != nil {
		panic(err)
	}
	for _, r := range l.Mutants {
		if r.Name != os.Args[2] {
			continue
		}
		src, err := os.ReadFile(r.File)
		if err != nil {
			panic(err)
		}
		from, to := r.From, r.To
		if undo {
			from, to = to, from
		}
		if strings.Count(string(src), from) != 1 {
			fmt.Println("zzapply: from text occurs", strings.Count(string(src), from), "times")
			os.Exit(2)
		}
		if err := os.WriteFile(r.File, []byte(strings.Replace(string(src), from, to, 1)), 0o644); err != nil {
			panic(err)
		}
		fmt.Println("zzapply: ok", r.Name, undo)
		return
	}
	fmt.Println("zzapply: no row", os.Args[2])
	os.Exit(2)
}
