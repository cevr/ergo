// Command gonet is the Go side of the NB-5A reactor receipt
// (docs/receipts/native-io.md): the workload of io_test --echo with Go's
// net package. C loopback TCP clients each write M 64-byte messages and
// read each back from a server that runs a goroutine per connection;
// GOMAXPROCS is the worker count.
//
// Usage: gonet C M
package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
)

const msg = 64

func handle(c net.Conn) {
	defer c.Close()
	buf := make([]byte, 4096)
	for {
		n, err := c.Read(buf)
		if n > 0 {
			if _, werr := c.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func client(addr string, id, msgs int) error {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer c.Close()
	out, in := make([]byte, msg), make([]byte, msg)
	for m := 0; m < msgs; m++ {
		for i := range out {
			out[i] = byte(id*31 + m*7 + i)
		}
		if _, err := c.Write(out); err != nil {
			return err
		}
		if _, err := io.ReadFull(c, in); err != nil {
			return err
		}
		if !bytes.Equal(in, out) {
			return fmt.Errorf("client %d: message %d differs", id, m)
		}
	}
	return nil
}

func main() {
	clients, _ := strconv.Atoi(os.Args[1])
	msgs, _ := strconv.Atoi(os.Args[2])
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	go func() {
		for i := 0; i < clients; i++ {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handle(c)
		}
	}()
	var wg sync.WaitGroup
	errs := make(chan error, clients)
	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			if err := client(ln.Addr().String(), id, msgs); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
