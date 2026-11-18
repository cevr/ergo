// Command control is the hand Go twin of benchmarks/gomethod: Go's
// sync/atomic as a person writes it, printing what the Ergo program
// prints. It is the floor too: the Ergo bodies wrap these calls and
// nothing else (IR-GOMETHOD).
package main

import (
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
)

func adds(n int) int64 {
	c := new(atomic.Int64)
	for range n {
		c.Add(3)
	}
	return c.Load()
}

func swaps(n int) int {
	f := new(atomic.Bool)
	seen := 0
	for range n {
		if f.Swap(seen%2 == 0) {
			seen++
		}
	}
	return seen
}

func news(n int) int64 {
	var total int64
	for range n {
		c := new(atomic.Int64)
		c.Store(total)
		total = c.Add(1)
	}
	return total
}

func main() {
	if len(os.Args) != 4 || os.Args[1] != "bench" {
		fmt.Fprintln(os.Stderr, "usage: control bench KIND N")
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Fprintln(os.Stderr, "control: N is not a count")
		os.Exit(2)
	}
	switch os.Args[2] {
	case "add":
		fmt.Println(adds(n))
	case "swap":
		fmt.Println(swaps(n))
	case "new":
		fmt.Println(news(n))
	default:
		fmt.Println("?")
	}
}
