package net

import (
	"testing"
	"time"

	"ergo.local/prototype/runtime/rt"
)

// pipePair is a dialed and accepted connection of a new PipeNet: the
// dialer's end and the listener's.
func pipePair(t *testing.T) (*Conn, *Conn) {
	t.Helper()
	p := NetNewPipe()
	l, err := p.Listen("pipe:1")
	if err != nil {
		t.Fatal(err)
	}
	client, err := p.Dial("pipe:1")
	if err != nil {
		t.Fatal(err)
	}
	server, err := l.pipeAccept(rt.Root("accept"))
	if err != nil {
		t.Fatal(err)
	}
	return client, server
}

// TestPipeWaitParksAuto (NET-PARK): a task of an auto clock's domain that
// waits to read a pipe parks, so the clock moves to a sleeper's deadline
// while it waits: the writer sleeps an hour, then writes, and the reader
// gets the bytes at that hour. Before NET-PARK the reader was a member
// that never parked, so the clock stayed still and the run hung (the
// test's timeout names it). Mutant net-pipe-unparked.
func TestPipeWaitParksAuto(t *testing.T) {
	client, server := pipePair(t)
	root := rt.Root("auto")
	start := time.Unix(0, 0)
	v := rt.NewAuto(root, start)
	s := rt.NewScope(root)
	defer s.End(nil)
	reader := rt.Go(&s, "reader", func(ct *rt.Task) (string, error) {
		got, err := server.pipeRead(ct)
		return got + "@" + time.Unix(0, int64(v.Now())).Sub(start).String(), err
	})
	writer := rt.Go(&s, "writer", func(ct *rt.Task) (struct{}, error) {
		if err := rt.Sleep(ct, v, time.Hour); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, client.pipeWrite(ct, "x")
	})
	got, err := reader.Wait()
	if _, werr := writer.Wait(); werr != nil || err != nil || got != "x@1h0m0s" {
		t.Fatalf("read %q (%v; writer %v), want x@1h0m0s", got, err, werr)
	}
}

// TestPipeWaitParksManual (NET-PARK): a manual clock's Advance settles
// while a task of its domain waits to read a pipe, since the wait parks;
// the read then ends on the write that follows. Before NET-PARK the
// Advance waited for the reader forever (runtime-waits-allow.txt's
// follow-up row). Mutant net-pipe-unparked.
func TestPipeWaitParksManual(t *testing.T) {
	client, server := pipePair(t)
	root := rt.Root("manual")
	v := rt.NewManual(root, time.Unix(0, 0))
	s := rt.NewScope(root)
	defer s.End(nil)
	reader := rt.Go(&s, "reader", func(ct *rt.Task) (string, error) { return server.pipeRead(ct) })
	if err := v.AdvanceSettled(root, rt.Span(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := client.pipeWrite(root, "y"); err != nil {
		t.Fatal(err)
	}
	if got, err := reader.Wait(); err != nil || got != "y" {
		t.Fatalf("read %q (%v), want y", got, err)
	}
}
