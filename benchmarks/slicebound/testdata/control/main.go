// Command control is the hand Go twin of benchmarks/slicebound: the window
// as a person writes it in Go, xs[i:i+3], with Go's own bounds check
// (SLICE-LEN; opcount builds it as the control).
package main

import (
	"fmt"
	"os"
	"strconv"
)

func window(xs []int, i int) int {
	w := xs[i : i+3]
	return w[0] + len(w)
}

func benchWindow(n int) int {
	xs := []int{1, 2, 3, 4, 5, 6, 7, 8}
	s := 0
	for i := 0; i < n; i++ {
		s += window(xs, i&3)
	}
	return s
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: control bench KIND N")
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[3])
	if err != nil {
		os.Exit(2)
	}
	out := -1
	switch os.Args[2] {
	case "window":
		out = benchWindow(n)
	}
	fmt.Println(out)
}
