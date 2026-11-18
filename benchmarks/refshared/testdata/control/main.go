// Command control is the hand Go twin of benchmarks/refshared: each probe
// as a person would write it in Go, a cell another goroutine has touched,
// behind a sync.Mutex locked and unlocked around the step (no defer), and
// printing what the Ergo probe prints. This is also the Go runtime floor of
// a shared cell: one uncontended Lock and Unlock around the step.
package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"sync"
)

// ---- counter ----

type counter struct {
	mu sync.Mutex
	v  int
}

func (c *counter) next() int {
	c.mu.Lock()
	v := c.v
	c.v = v + 1
	c.mu.Unlock()
	return v
}

func benchCounter(n int) int {
	c := &counter{}
	var wg sync.WaitGroup
	wg.Go(func() { c.next() })
	wg.Wait()
	total := 0
	for range n {
		total += c.next()
	}
	return total
}

// ---- xorshift ----

type xsCell struct {
	mu sync.Mutex
	s  uint64
}

func (c *xsCell) draw() uint64 {
	c.mu.Lock()
	x := c.s
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	c.s = x
	c.mu.Unlock()
	return x * 0x2545F4914F6CDD1D
}

func benchXS(n int) uint64 {
	c := &xsCell{s: 0x4572676f52616e64}
	var wg sync.WaitGroup
	wg.Go(func() { c.draw() })
	wg.Wait()
	var total uint64
	for range n {
		total ^= c.draw()
	}
	return total
}

// ---- pcg ----

type stream struct {
	mu  sync.Mutex
	pcg rand.PCG
}

func (s *stream) Uint64() uint64 {
	s.mu.Lock()
	v := s.pcg.Uint64()
	s.mu.Unlock()
	return v
}

func benchPCG(n int) uint64 {
	s := &stream{}
	s.pcg.Seed(7, 0x4572676f52616e64)
	var wg sync.WaitGroup
	wg.Go(func() { s.Uint64() })
	wg.Wait()
	var total uint64
	for range n {
		total ^= s.Uint64()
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
		fmt.Println(benchCounter(n))
	case "xorshift":
		fmt.Println(benchXS(n))
	case "pcg":
		fmt.Println(benchPCG(n))
	default:
		fmt.Println("?")
	}
}
