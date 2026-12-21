package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/cevr/ergo/internal/stage0/check"
)

type prog struct {
	F, K, U, A int
	Src        string
}

type rec struct {
	F, K, U, A int
	Moved      int
	Diags      []string
}

func main() {
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var ps []prog
	if err := json.Unmarshal(b, &ps); err != nil {
		panic(err)
	}
	var out []rec
	for _, p := range ps {
		pkg, ds := check.CheckSource(p.Src)
		r := rec{F: p.F, K: p.K, U: p.U, A: p.A, Moved: -1}
		if pkg != nil && pkg.Info != nil {
			r.Moved = 0
			for _, po := range pkg.Info.PatternOwners {
				if len(po.Bindings) > 0 {
					r.Moved = 1
				}
			}
		}
		for _, d := range ds {
			r.Diags = append(r.Diags, fmt.Sprintf("%s|%s", d.Code, d.Message))
		}
		out = append(out, r)
	}
	j, _ := json.Marshal(out)
	os.WriteFile(os.Args[2], j, 0o644)
	fmt.Println("RECORDED", len(out))
}
