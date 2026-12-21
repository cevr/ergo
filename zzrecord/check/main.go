package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	v1 "github.com/cevr/ergo/runtime/v1"
)

func un(s string) string {
	if s == "-" {
		return ""
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func main() {
	b, _ := os.ReadFile("std/config/testdata/go-answers.txt")
	n, bad := map[string]int{}, 0
	for _, l := range strings.Split(string(b), "\n") {
		if l == "" || l[0] == '#' {
			continue
		}
		f := strings.Split(l, "\t")
		in, want, got := un(f[1]), un(f[len(f)-1]), ""
		switch f[0] {
		case "n":
			got = v1.ConfigFlagName(in)
		case "e":
			got = v1.ConfigEnvName(in, un(f[2]))
		case "k":
			got = v1.ConfigFlagKey(in)
		case "v":
			got = v1.ConfigEnvKey(in)
		}
		n[f[0]]++
		if got != want {
			bad++
			fmt.Println("differs", l)
		}
	}
	fmt.Println(n, "differ:", bad)
}
