// Command gobench is the Go side of the NB-5A scheduler receipt
// (docs/receipts/nb-5a-sched.md): the same workloads as
// sched_test --bench, with goroutines and channels.
package main

import (
	"os"
	"strconv"
)

func spawn(n int) {
	for i := 0; i < n; i++ {
		done := make(chan struct{})
		go func() { close(done) }()
		<-done
	}
}

func pingpong(n int) {
	a, b := make(chan struct{}), make(chan struct{})
	end := make(chan struct{})
	go func() {
		for i := 0; i < n; i++ {
			<-a
			b <- struct{}{}
		}
		close(end)
	}()
	for i := 0; i < n; i++ {
		a <- struct{}{}
		<-b
	}
	<-end
}

func main() {
	n, err := strconv.Atoi(os.Args[2])
	if err != nil {
		os.Exit(2)
	}
	switch os.Args[1] {
	case "spawn":
		spawn(n)
	case "pingpong":
		pingpong(n)
	default:
		os.Exit(2)
	}
}
