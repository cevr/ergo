// Hand Go control of storedbench (STORED-MEASURE spike): one call through
// a stored reference, with the guarantee each design gives.
//
//	a: a closure over the provider and the scope it was made in; each call
//	   checks the scope has not ended (a defect, panic) and calls.
//	b, direct: a closure over the provider (B's check is static).
//	c: a handle with a shared open flag (atomic); each call checks it and
//	   returns a typed failure.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
)

type store interface{ Get() int }

type mem struct{ n int }

func (m *mem) Get() int { return m.n }

type scope struct{ ended bool }

var errUnavailable = errors.New("unavailable")

type handle struct {
	n    int
	open *atomic.Bool
}

func (h handle) Get() (int, error) {
	if !h.open.Load() {
		return 0, errUnavailable
	}
	return h.n, nil
}

//go:noinline
func loop(v func() int, n int) int {
	s := 0
	for i := 0; i < n; i++ {
		s += v()
	}
	return s
}

//go:noinline
func loopC(v func() (int, error), n int) int {
	s := 0
	for i := 0; i < n; i++ {
		x, err := v()
		if err != nil {
			x = 0
		}
		s += x
	}
	return s
}

func benchA(n int) int {
	var s store = &mem{3}
	sc := &scope{}
	v := func() int {
		if sc.ended {
			panic("a held context was used after its with ended")
		}
		return s.Get()
	}
	r := loop(v, n)
	sc.ended = true
	return r
}

func benchB(n int) int {
	var s store = &mem{3}
	return loop(func() int { return s.Get() }, n)
}

func benchC(n int) int {
	open := &atomic.Bool{}
	open.Store(true)
	h := handle{3, open}
	return loopC(func() (int, error) { return h.Get() }, n)
}

func main() {
	if len(os.Args) != 3 {
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[2])
	if err != nil {
		os.Exit(2)
	}
	out := -1
	switch os.Args[1] {
	case "a":
		out = benchA(n)
	case "b", "direct":
		out = benchB(n)
	case "c":
		out = benchC(n)
	}
	fmt.Println(out)
}
