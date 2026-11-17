// Command control is the hand Go twin of benchmarks/reffuse: each probe as
// a person would write it in Go, printing what the Ergo probe prints.
// KIND is a library's cell, which tasks may share, so it takes a mutex;
// KINDfloor is the single-task floor, with no lock (FORK-REFFUSE).
package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"sync"
)

// ---- mapput ----

type mapCell struct {
	mu sync.Mutex
	m  map[string]int
}

func (c *mapCell) put(k string, v int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[k] = v
}

func benchMapPut(n int) int {
	c := &mapCell{m: map[string]int{"a": 1}}
	keys := []string{"a", "b", "c", "d"}
	for i := 0; i < n; i++ {
		c.put(keys[i&3], i)
	}
	return len(c.m)
}

func benchMapPutFloor(n int) int {
	m := map[string]int{"a": 1}
	keys := []string{"a", "b", "c", "d"}
	for i := 0; i < n; i++ {
		m[keys[i&3]] = i
	}
	return len(m)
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
	var total uint64
	for range n {
		total ^= s.Uint64()
	}
	return total
}

func benchPCGFloor(n int) uint64 {
	p := rand.NewPCG(7, 0x4572676f52616e64)
	var total uint64
	for range n {
		total ^= p.Uint64()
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
	case "mapput":
		fmt.Println(benchMapPut(n))
	case "mapputfloor":
		fmt.Println(benchMapPutFloor(n))
	case "pcg", "pcgwritten":
		fmt.Println(benchPCG(n))
	case "pcgfloor", "pcgwrittenfloor":
		fmt.Println(benchPCGFloor(n))
	default:
		fmt.Println("?")
	}
}
