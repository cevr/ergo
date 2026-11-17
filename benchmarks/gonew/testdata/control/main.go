// Command control is the hand Go twin of benchmarks/gonew: N atomic
// counters made with new, each added to and loaded (counter), and the
// floor, a plain int64 with no atomic (counterfloor).
package main

import (
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
)

func counter() *atomic.Int64 { return new(atomic.Int64) }

func sum(n int) int64 {
	var total int64
	for i := 0; i < n; i++ {
		c := counter()
		c.Add(int64(i))
		total += c.Load()
	}
	return total
}

func sumFloor(n int) int64 {
	var total int64
	for i := 0; i < n; i++ {
		var c int64
		c += int64(i)
		total += c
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
	case "counter":
		fmt.Println(sum(n))
	case "counterfloor":
		fmt.Println(sumFloor(n))
	default:
		fmt.Println("?")
	}
}
