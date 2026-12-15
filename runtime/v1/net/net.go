// Package net holds the bodies of std net (docs/spec/stdlib.md, net): a
// stream connection (Conn) and a listener that accepts them (Listener),
// over the host's TCP (NetListen, NetDial) or over memory (PipeNet, the
// body of nettest.Pipe). Both kinds keep one contract, which
// TestNetHostAgrees holds: the bytes a side writes reach the other side's
// reads in order, a read after the peer closed gives the bytes left and
// then the end (""), a dial to an address with no listener fails, and a
// listener accepts its connections in the order they were dialed.
//
// A blocked Accept, Read, Write or Dial is an interruption point: a stop
// of the caller's task ends the wait with the interruption (I1). On the
// host the wait is a system call, so a stop moves the call's deadline into
// the past (Go's net/http stops a blocked read the same way); inside a
// mask (Done is nil) nothing is armed and the wait is uninterruptible (I2).
//
// It is a leaf of runtime/v1 (binsize BS1): only a program that names one
// of its bodies links Go's net.
//
// Prior art: Go's net.Conn and net.Pipe; Effect platform's Socket and
// SocketServer; Erlang's gen_tcp, whose recv(Socket, 0) gives the bytes
// available, as Read does.
package net

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	gonet "net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cevr/ergo/runtime/rt"
)

// readMax is the most bytes one Read gives, and the bytes a pipe holds in
// each direction before a Write waits for the reader (a socket buffer's
// order of size).
const readMax = 64 << 10

// MaxControlFDs is the maximum number of file descriptors sent or
// received in a single SendFDs / RecvFDs call.
const MaxControlFDs = 64

// unixFrameMax bounds a framed SendFDs / RecvFDs data payload.
const unixFrameMax = 4 << 20

// NetListenFailed is net.ListenFailed: Addr could not be bound.
type NetListenFailed struct{ Addr, Reason string }

// Error is the failure's text: its Ergo name and fields, as the lowering
// writes a record's.
func (e NetListenFailed) Error() string {
	return "net.ListenFailed{Addr:" + e.Addr + " Reason:" + e.Reason + "}"
}

// NetDialFailed is net.DialFailed: no connection to Addr was made.
type NetDialFailed struct{ Addr, Reason string }

func (e NetDialFailed) Error() string {
	return "net.DialFailed{Addr:" + e.Addr + " Reason:" + e.Reason + "}"
}

// NetFailed is net.Failed: a read, write or accept of an open connection
// or listener failed, such as a connection the peer reset.
type NetFailed struct{ Reason string }

func (e NetFailed) Error() string { return "net.Failed{Reason:" + e.Reason + "}" }

// NetUnsupported reports an operation not supported on the host OS.
type NetUnsupported struct{ Reason string }

func (e NetUnsupported) Error() string { return "net.Unsupported{Reason:" + e.Reason + "}" }

// NetDenied is net.Denied: Addr is outside the provider's grant.
type NetDenied struct{ Addr string }

func (e NetDenied) Error() string { return "net.Denied{Addr:" + e.Addr + "}" }

// Conn is net.Conn: one end of a stream connection, on the host (host) or
// in memory (pipe).
type Conn struct {
	host gonet.Conn
	buf  []byte // host's read buffer, made at the first Read

	pipe          *PipeNet
	end           *pipeConnEnd
	in, out       *half
	local, remote string
	shut          bool // this end closed, under pipe.mu
}

// runtimeOnly implements net.Conn's private operation (runtime/v1/sealed.go).
func (*Conn) runtimeOnly() {}

// Read is c.Read(): the next bytes the peer wrote, at most 64 KiB, waiting
// on the caller's task t until one is there; "" once the peer closed and
// every byte it wrote was read. A stop of t ends the wait with the
// interruption; bytes a read took are never dropped by a stop.
//
//ergo:wait caller
func (c *Conn) Read(t *rt.Task) (string, error) {
	t.Check()
	if c.host == nil {
		return c.pipeRead(t)
	}
	if c.buf == nil {
		c.buf = make([]byte, readMax)
	}
	disarm := onStop(t, c.host.SetReadDeadline)
	n, err := c.host.Read(c.buf)
	fired := disarm()
	if n > 0 {
		return string(c.buf[:n]), nil
	}
	if err == io.EOF {
		return "", nil
	}
	if fired {
		t.Check()
	}
	return "", NetFailed{Reason: err.Error()}
}

// Write is c.Write(data): it writes every byte of data, waiting on t
// while the peer has not read enough. A stop of t ends the wait with the
// interruption, after a part of data may have been written. A write to a
// peer that closed fails, at once in memory and, on the host, at the
// latest at the next write after the peer's reset arrived.
//
//ergo:wait caller
func (c *Conn) Write(t *rt.Task, data string) error {
	t.Check()
	if c.host == nil {
		return c.pipeWrite(t, data)
	}
	disarm := onStop(t, c.host.SetWriteDeadline)
	_, err := io.WriteString(c.host, data)
	fired := disarm()
	if err == nil {
		return nil
	}
	if fired {
		t.Check()
	}
	return NetFailed{Reason: err.Error()}
}

// LocalAddr is the address of c's own end.
//
//ergo:wait none
func (c *Conn) LocalAddr() string {
	if c.host != nil {
		return c.host.LocalAddr().String()
	}
	return c.local
}

// RemoteAddr is the address of the peer's end.
//
//ergo:wait none
func (c *Conn) RemoteAddr() string {
	if c.host != nil {
		return c.host.RemoteAddr().String()
	}
	return c.remote
}

// Close is the release of c (resources.md R5): the peer's reads give the
// bytes left and then the end, and its writes fail. As a TCP socket does,
// a close that leaves bytes unread resets the peer. It never waits, so it
// needs no mask.
//
//ergo:wait none
func (c *Conn) Close() {
	if c.host != nil {
		_ = c.host.Close()
		return
	}
	c.pipeClose()
}

// Listener is net.Listener: an address that accepts connections.
type Listener struct {
	host gonet.Listener

	pipe   *PipeNet
	addr   string
	state  *pipeListenerState
	closed bool
}

// runtimeOnly implements net.Listener's private operation.
func (*Listener) runtimeOnly() {}

// Addr is the address l is bound to, with the port the host chose for a
// port 0.
//
//ergo:wait none
func (l *Listener) Addr() string {
	if l.host != nil {
		return l.host.Addr().String()
	}
	return l.addr
}

// Accept is l.Accept(): the next connection dialed to l, in the order of
// the dials, waiting on t until there is one. A stop of t ends the wait.
//
//ergo:wait caller
func (l *Listener) Accept(t *rt.Task) (*Conn, error) {
	t.Check()
	if l.host == nil {
		return l.pipeAccept(t)
	}
	d, _ := l.host.(interface{ SetDeadline(time.Time) error })
	set := func(time.Time) error { return nil }
	if d != nil {
		set = d.SetDeadline
	}
	disarm := onStop(t, set)
	conn, err := l.host.Accept()
	fired := disarm()
	if err == nil {
		return &Conn{host: conn}, nil
	}
	if fired {
		t.Check()
	}
	return nil, NetFailed{Reason: err.Error()}
}

// Close is the release of l: the address is free again, a dial to it
// fails, and each connection dialed and not accepted is reset. It never
// waits, so it needs no mask. A second Close does nothing.
//
//ergo:wait none
func (l *Listener) Close() {
	if l.host != nil {
		_ = l.host.Close()
		return
	}
	l.pipeClose()
}

// ListenerOn is a Listener over ln, which Go code makes: http's Listen,
// and an in-process transport for a benchmark of http's Serve.
func ListenerOn(ln gonet.Listener) *Listener { return &Listener{host: ln} }

// GoListener is l as a Go net.Listener, which http's Serve serves: the
// host listener l holds, or for a pipe's an adapter whose connections are
// Go net.Conns over the pipe, with deadlines (pipeConn).
func (l *Listener) GoListener() gonet.Listener {
	if l.host != nil {
		return l.host
	}
	return pipeListener{l}
}

// NetListen binds the host's TCP address addr ("host:port"); port 0 has
// the host choose one, which Addr gives.
//
//ergo:host
//ergo:wait none
func NetListen(addr string) (*Listener, error) {
	ln, err := gonet.Listen("tcp", addr)
	if err != nil {
		return nil, NetListenFailed{Addr: addr, Reason: reason(err)}
	}
	return &Listener{host: ln}, nil
}

// NetDial connects to the host's TCP address addr, waiting on t. A stop of
// t ends the wait with the interruption.
//
//ergo:host
//ergo:wait caller
func NetDial(t *rt.Task, addr string) (*Conn, error) {
	t.Check()
	ctx := context.Background()
	if t.Done() != nil {
		ctx = rt.GoContext(t)
	}
	conn, err := (&gonet.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		t.Check()
		return nil, NetDialFailed{Addr: addr, Reason: reason(err)}
	}
	return &Conn{host: conn}, nil
}

// The NetHost* functions are the system calls of std net's native TCP
// bodies (std/net/native.ergo), one call each: the result and the errno, 0
// on success; an address is the kernel's sockaddr bytes. They are the Go
// route's twins of compiler/nativert's ergo_net_* (std/native.externs), so
// the law TCPBodiesCarryBytesAsGo runs the native bodies on stage 0's
// route; they go with the Go at the cut-over. Every decision (the parse,
// the options, the failures' texts) is the Ergo body's. A call that waits
// blocks its thread: no stop ends it (the native route's reactor does).

// NetHostSocket is socket(family, typ, 0): the descriptor and the errno.
//
//ergo:host
//ergo:wait none
func NetHostSocket(family, typ int) (int, int) { return rawSocket(family, typ) }

// NetHostSetsockopt sets the int option opt of level on fd to value.
//
//ergo:host
//ergo:wait none
func NetHostSetsockopt(fd, level, opt, value int) int { return rawSetsockopt(fd, level, opt, value) }

// NetHostBind binds fd to the sockaddr bytes sa.
//
//ergo:host
//ergo:wait none
func NetHostBind(fd int, sa string) int { return rawBind(fd, sa) }

// NetHostListen is listen(fd, backlog).
//
//ergo:host
//ergo:wait none
func NetHostListen(fd, backlog int) int { return rawListen(fd, backlog) }

// NetHostAccept is accept(fd, NULL, NULL): the connection's descriptor.
//
//ergo:host
//ergo:wait caller
func NetHostAccept(t *rt.Task, fd int) (int, int) {
	t.Check()
	return rawAccept(fd)
}

// NetHostConnect connects fd to the sockaddr bytes sa.
//
//ergo:host
//ergo:wait caller
func NetHostConnect(t *rt.Task, fd int, sa string) int {
	t.Check()
	return rawConnect(fd, sa)
}

// NetHostRead is one read of at most max bytes of fd: "" at the end.
//
//ergo:host
//ergo:wait caller
func NetHostRead(t *rt.Task, fd, max int) (string, int) {
	t.Check()
	return rawRead(fd, max)
}

// NetHostWrite is one write of data on fd: the bytes written.
//
//ergo:host
//ergo:wait caller
func NetHostWrite(t *rt.Task, fd int, data string) (int, int) {
	t.Check()
	return rawWrite(fd, data)
}

// NetHostClose is close(fd).
//
//ergo:host
//ergo:wait none
func NetHostClose(fd int) int { return rawClose(fd) }

// NetHostSockname is getsockname(fd): the sockaddr bytes.
//
//ergo:host
//ergo:wait none
func NetHostSockname(fd int) (string, int) { return rawSockname(fd) }

// NetHostPeername is getpeername(fd): the sockaddr bytes.
//
//ergo:host
//ergo:wait none
func NetHostPeername(fd int) (string, int) { return rawPeername(fd) }

// NetHostSendFDs is one sendmsg of data on fd carrying the descriptors
// fds names (4 bytes each, little-endian; "" for none) in one SCM_RIGHTS
// message: the bytes written.
//
//ergo:host
//ergo:wait caller
func NetHostSendFDs(t *rt.Task, fd int, data string, fds string) (int, int) {
	t.Check()
	return rawSendFDs(fd, data, fds)
}

// NetHostRecvFDs is one recvmsg of at most max bytes of fd with room for
// maxFDs descriptors, each received close-on-exec: the bytes ("" at the
// end), the descriptors (4 bytes each, little-endian), the message's
// flags and the errno.
//
//ergo:host
//ergo:wait caller
func NetHostRecvFDs(t *rt.Task, fd, max, maxFDs int) (string, string, int, int) {
	t.Check()
	return rawRecvFDs(fd, max, maxFDs)
}

// NetHostDup is fcntl(fd, F_DUPFD_CLOEXEC, 0): the duplicate's descriptor.
//
//ergo:host
//ergo:wait none
func NetHostDup(fd int) (int, int) { return rawDup(fd) }

// NetHostKind is getsockopt(fd, SOL_SOCKET, SO_TYPE): the socket's type.
//
//ergo:host
//ergo:wait none
func NetHostKind(fd int) (int, int) { return rawKind(fd) }

// NetHostOpenFile opens path read-only, close-on-exec, and fstats it: the
// descriptor (-1 when the open failed), the errno of the open or else of
// the fstat, and 1 when the file is a regular one.
//
//ergo:host
//ergo:wait none
func NetHostOpenFile(path string) (int, int, int) { return rawOpenFile(path) }

// reason is the host's cause of err without Go's operation and address
// prefix ("dial tcp 127.0.0.1:1: connect: "), which the failure names in
// its own fields.
func reason(err error) string {
	var op *gonet.OpError
	if errors.As(err, &op) && op.Err != nil {
		return op.Err.Error()
	}
	return err.Error()
}

// past is a deadline that has passed: setting it ends a blocked call.
var past = time.Unix(1, 0)

// stopWatch is the state of one onStop: whether the stop moved the
// deadline (fired) and whether the call is over, under mu, so a stop that
// comes after the call never moves the deadline of the next one.
type stopWatch struct {
	mu          sync.Mutex
	fired, over bool
}

// onStop arms a move of the deadline set into the past for when a stop of
// t is requested during a host call, and returns the disarm, which reports
// whether the stop fired; a fired stop's deadline is cleared again, so the
// connection stays usable to whoever releases it. Inside a mask nothing is
// armed. The move is an rt OnStop hook, run by the stop request itself: a
// blocking call starts no goroutine to watch for the stop.
func onStop(t *rt.Task, set func(time.Time) error) (disarm func() bool) {
	t.Waits()
	if t.Masked() {
		return func() bool { return false }
	}
	w := &stopWatch{}
	release := t.OnStop(func() {
		w.mu.Lock()
		if !w.over {
			w.fired = true
			_ = set(past)
		}
		w.mu.Unlock()
	})
	return func() bool {
		release()
		w.mu.Lock()
		w.over = true
		fired := w.fired
		w.mu.Unlock()
		if fired {
			_ = set(time.Time{})
		}
		return fired
	}
}

// PipeNet is the memory network of nettest.Pipe: listeners by address and
// connections whose bytes stay in this process. One lock guards all of
// it; a wait takes the changed channel under it, and every change closes
// that channel and makes a new one.
type PipeNet struct {
	mu            sync.Mutex
	listeners     map[string]*pipeListenerState
	unixListeners map[string]*pipeListenerState
	ports         int // the last port given for a port 0
	fdSeq         int // monotonic synthetic FD number
	changed       chan struct{}
}

type pipeFDKind uint8

const (
	fdTCPListener pipeFDKind = iota + 1
	fdUnixListener
	fdTCPConn
	fdUnixConn
)

type pipeFDHandle struct {
	pipe  *PipeNet
	kind  pipeFDKind
	fdNum int
	plist *pipeListenerState
	pconn *pipeConnEnd
}

type pipeCmsg struct {
	pos int64
	fds []pipeFDHandle
}

type pipeListenerState struct {
	pipe    *PipeNet
	unix    bool
	addr    string
	backlog []*pipeConnEnd // dialed, not accepted yet
	refs    int
	closed  bool
}

type pipeConnEnd struct {
	pipe          *PipeNet
	unix          bool
	in, out       *half
	local, remote string
	refs          int
	shut          bool
}

// half is one direction of a pipe connection: the bytes written and not
// read, whether the writer closed (the reader ends after the bytes),
// whether the writer reset it (the reader fails) and whether the reader
// closed (a write fails).
type half struct {
	buf                 []byte
	written, readPos    int64
	cmsgs               []pipeCmsg
	closed, reset, gone bool
}

// runtimeOnly implements nettest.PipeNet's private operation.
func (*PipeNet) runtimeOnly() {}

// NetNewPipe is an empty memory network.
//
//ergo:wait none
func NetNewPipe() *PipeNet {
	return &PipeNet{
		listeners:     map[string]*pipeListenerState{},
		unixListeners: map[string]*pipeListenerState{},
		fdSeq:         1000,
		changed:       make(chan struct{}),
	}
}

func (p *PipeNet) nextFDLocked() int {
	p.fdSeq++
	return p.fdSeq
}

// signal wakes every wait on p. Call it with p.mu held.
func (p *PipeNet) signal() {
	close(p.changed)
	p.changed = make(chan struct{})
}

func (h pipeFDHandle) retainLocked() {
	switch h.kind {
	case fdTCPListener, fdUnixListener:
		if h.plist != nil {
			h.plist.refs++
		}
	case fdTCPConn, fdUnixConn:
		if h.pconn != nil {
			h.pconn.refs++
		}
	}
}

func (h pipeFDHandle) releaseLocked() {
	switch h.kind {
	case fdTCPListener, fdUnixListener:
		if h.plist != nil {
			h.plist.refs--
			if h.plist.refs == 0 {
				h.plist.closeLocked()
			}
		}
	case fdTCPConn, fdUnixConn:
		if h.pconn != nil {
			h.pconn.refs--
			if h.pconn.refs == 0 {
				h.pconn.closeZeroLocked()
			}
		}
	}
}

func (h *half) appendLocked(data []byte) {
	h.buf = append(h.buf, data...)
	h.written += int64(len(data))
}

func (h *half) takeLocked(n int) {
	h.buf = h.buf[n:]
	h.readPos += int64(n)
	for len(h.cmsgs) > 0 && h.cmsgs[0].pos < h.readPos {
		for _, fd := range h.cmsgs[0].fds {
			fd.releaseLocked()
		}
		h.cmsgs = h.cmsgs[1:]
	}
}

func (h *half) popCmsgsAtLocked(pos int64) []pipeFDHandle {
	var out []pipeFDHandle
	for len(h.cmsgs) > 0 && h.cmsgs[0].pos <= pos {
		out = append(out, h.cmsgs[0].fds...)
		h.cmsgs = h.cmsgs[1:]
	}
	return out
}

func (h *half) clearLocked() {
	h.buf = nil
	for _, m := range h.cmsgs {
		for _, fd := range m.fds {
			fd.releaseLocked()
		}
	}
	h.cmsgs = nil
}

// Listen binds addr in p ("host:port"); port 0 gives the next free port
// from 1. An address in use fails, as on the host.
//
//ergo:wait none
func (p *PipeNet) Listen(addr string) (*Listener, error) {
	i := strings.LastIndexByte(addr, ':') // the port follows the last colon, also after an IPv6 host
	if i < 0 {
		return nil, NetListenFailed{Addr: addr, Reason: "missing port in address"}
	}
	host, port := addr[:i], addr[i+1:]
	p.mu.Lock()
	defer p.mu.Unlock()
	if port == "0" {
		for {
			p.ports++
			addr = host + ":" + strconv.Itoa(p.ports)
			if p.listeners[addr] == nil {
				break
			}
		}
	}
	if p.listeners[addr] != nil {
		return nil, NetListenFailed{Addr: addr, Reason: "address already in use"}
	}
	st := &pipeListenerState{pipe: p, addr: addr, refs: 1}
	p.listeners[addr] = st
	return &Listener{pipe: p, addr: addr, state: st}, nil
}

// Dial connects to the listener at addr in p: the connection waits in its
// backlog until an Accept takes it, and the dialer may write at once, as
// the host's backlog allows. No listener at addr fails.
//
//ergo:wait none
func (p *PipeNet) Dial(addr string) (*Conn, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.listeners[addr]
	if st == nil || st.closed {
		return nil, NetDialFailed{Addr: addr, Reason: "connection refused"}
	}
	p.ports++
	local := addr[:strings.LastIndexByte(addr, ':')+1] + strconv.Itoa(p.ports)
	up, down := &half{}, &half{}
	clientEnd := &pipeConnEnd{pipe: p, in: down, out: up, local: local, remote: addr, refs: 1}
	serverEnd := &pipeConnEnd{pipe: p, in: up, out: down, local: addr, remote: local, refs: 1}
	client := &Conn{pipe: p, end: clientEnd, in: down, out: up, local: local, remote: addr}
	st.backlog = append(st.backlog, serverEnd)
	p.signal()
	return client, nil
}

// ListenUnix binds the Unix domain socket path in p.
//
//ergo:wait none
func (p *PipeNet) ListenUnix(path string) (*UnixListener, error) {
	if path == "" {
		return nil, NetListenFailed{Addr: path, Reason: "missing address"}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.unixListeners[path] != nil {
		return nil, NetListenFailed{Addr: path, Reason: "address already in use"}
	}
	st := &pipeListenerState{pipe: p, unix: true, addr: path, refs: 1}
	p.unixListeners[path] = st
	return &UnixListener{pipe: p, addr: path, state: st, unlinkOnClose: true}, nil
}

// DialUnix connects to the Unix domain socket path in p.
//
//ergo:wait none
func (p *PipeNet) DialUnix(path string) (*UnixConn, error) {
	if path == "" {
		return nil, NetDialFailed{Addr: path, Reason: "missing address"}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.unixListeners[path]
	if st == nil || st.closed {
		return nil, NetDialFailed{Addr: path, Reason: "connection refused"}
	}
	up, down := &half{}, &half{}
	clientEnd := &pipeConnEnd{pipe: p, unix: true, in: down, out: up, local: "", remote: path, refs: 1}
	serverEnd := &pipeConnEnd{pipe: p, unix: true, in: up, out: down, local: path, remote: "", refs: 1}
	client := &UnixConn{pipe: p, end: clientEnd}
	st.backlog = append(st.backlog, serverEnd)
	p.signal()
	return client, nil
}

// errStopped is what a pipe wait returns when its stop channel closed: the
// task's stop for an Ergo call, the deadline for a Go one (pipeConn).
var errStopped = errors.New("stopped")

// errClosed is a pipe call on a listener or a connection its own side
// closed.
var errClosed = NetFailed{Reason: "use of closed network connection"}

// errListenerClosed is an Accept on a closed pipe listener.
var errListenerClosed = NetFailed{Reason: "use of closed listener"}

// waitOn waits for the next change of the pipe after ch was taken, or for
// stop to close (errStopped).
func waitOn(ch, stop <-chan struct{}) error {
	select {
	case <-ch:
		return nil
	case <-stop:
		return errStopped
	}
}

func (l *Listener) pipeAccept(t *rt.Task) (*Conn, error) {
	end, err := l.pipeAcceptEnd(t.Done())
	if err == errStopped {
		t.Check()
	}
	if err != nil {
		return nil, err
	}
	return &Conn{pipe: l.pipe, end: end, in: end.in, out: end.out, local: end.local, remote: end.remote}, nil
}

func (l *Listener) pipeAcceptEnd(stop <-chan struct{}) (*pipeConnEnd, error) {
	p := l.pipe
	p.mu.Lock()
	closed := l.closed
	st := l.state
	p.mu.Unlock()
	if closed || st == nil {
		return nil, errListenerClosed
	}
	return st.acceptOn(stop)
}

// acceptOn takes the oldest dialed connection, waiting until there is
// one, l closes, or stop closes.
func (l *pipeListenerState) acceptOn(stop <-chan struct{}) (*pipeConnEnd, error) {
	p := l.pipe
	for {
		p.mu.Lock()
		if len(l.backlog) > 0 {
			c := l.backlog[0]
			l.backlog = l.backlog[1:]
			p.mu.Unlock()
			return c, nil
		}
		if l.closed {
			p.mu.Unlock()
			return nil, errListenerClosed
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			return nil, err
		}
	}
}

func (l *pipeListenerState) closeLocked() {
	p := l.pipe
	if l.closed {
		return
	}
	l.closed = true
	delete(p.listeners, l.addr)
	for _, c := range l.backlog {
		c.reset()
	}
	l.backlog = nil
	p.signal()
}

func (l *Listener) pipeClose() {
	p := l.pipe
	p.mu.Lock()
	defer p.mu.Unlock()
	if l.closed {
		return
	}
	l.closed = true
	l.state.refs--
	if l.state.refs == 0 {
		l.state.closeLocked()
	}
}

func (c *Conn) pipeRead(t *rt.Task) (string, error) {
	var s string
	_, err := c.pipeReadOn(t.Done(), func(b []byte) int {
		n := min(len(b), readMax)
		s = string(b[:n])
		return n
	})
	switch err {
	case io.EOF:
		return "", nil
	case errStopped:
		t.Check()
	}
	return s, err
}

// pipeReadOn waits until c has bytes to read, then gives them to take,
// which returns how many it took; or until the peer's end (io.EOF), a
// reset, c's own close, or a close of stop.
func (c *Conn) pipeReadOn(stop <-chan struct{}, take func([]byte) int) (int, error) {
	p := c.pipe
	for {
		p.mu.Lock()
		in := c.in
		if c.shut {
			p.mu.Unlock()
			return 0, errClosed
		}
		if len(in.buf) > 0 {
			n := take(in.buf)
			in.takeLocked(n)
			p.signal()
			p.mu.Unlock()
			return n, nil
		}
		if in.reset {
			p.mu.Unlock()
			return 0, NetFailed{Reason: "connection reset by peer"}
		}
		if in.closed {
			p.mu.Unlock()
			return 0, io.EOF
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			return 0, err
		}
	}
}

func (c *Conn) pipeWrite(t *rt.Task, data string) error {
	_, err := c.pipeWriteOn(t.Done(), data)
	if err == errStopped {
		t.Check()
	}
	return err
}

// pipeWriteOn writes data, waiting while the peer's buffer is full, and
// returns how many bytes it wrote: all of data, or fewer with the failure
// (the peer gone, c's own close) or errStopped.
func (c *Conn) pipeWriteOn(stop <-chan struct{}, data string) (int, error) {
	p := c.pipe
	wrote := 0
	for {
		p.mu.Lock()
		out := c.out
		if c.shut {
			p.mu.Unlock()
			return wrote, errClosed
		}
		if out.gone {
			p.mu.Unlock()
			return wrote, NetFailed{Reason: "broken pipe"}
		}
		if n := min(readMax-len(out.buf), len(data)); n > 0 {
			out.appendLocked([]byte(data[:n]))
			data = data[n:]
			wrote += n
			p.signal()
		}
		if data == "" {
			p.mu.Unlock()
			return wrote, nil
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			return wrote, err
		}
	}
}

// pipeClose closes both directions of c: the peer reads to the end, or
// fails when c left bytes unread (a TCP close with unread bytes resets).
// c's own waits end with errClosed. A second close does nothing.
func (c *Conn) pipeClose() {
	p := c.pipe
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.shut {
		return
	}
	c.shut = true
	c.end.refs--
	if c.end.refs > 0 {
		p.signal()
		return
	}
	if len(c.in.buf) > 0 {
		c.reset()
	} else {
		c.end.closeCleanLocked()
	}
	p.signal()
}

// reset ends c with a reset: its peer's reads fail and its writes too.
// Call it with the pipe's lock held.
func (c *Conn) reset() {
	c.end.reset()
}

func (e *pipeConnEnd) closeZeroLocked() {
	if e.shut {
		return
	}
	if len(e.in.buf) > 0 {
		e.reset()
	} else {
		e.closeCleanLocked()
	}
	e.pipe.signal()
}

func (e *pipeConnEnd) closeCleanLocked() {
	e.shut = true
	e.out.closed = true
	e.in.gone = true
	e.in.clearLocked()
}

func (e *pipeConnEnd) reset() {
	e.shut = true
	e.out.reset = true
	e.in.gone = true
	e.in.clearLocked()
}

func (e *pipeConnEnd) read(t *rt.Task, closed *bool) (string, error) {
	var s string
	_, err := e.readOn(t.Done(), closed, func(b []byte) int {
		n := min(len(b), readMax)
		s = string(b[:n])
		return n
	})
	switch err {
	case io.EOF:
		return "", nil
	case errStopped:
		t.Check()
	}
	return s, err
}

func (e *pipeConnEnd) readOn(stop <-chan struct{}, closed *bool, take func([]byte) int) (int, error) {
	p := e.pipe
	for {
		p.mu.Lock()
		in := e.in
		if *closed {
			p.mu.Unlock()
			return 0, errClosed
		}
		if len(in.buf) > 0 {
			n := take(in.buf)
			in.takeLocked(n)
			p.signal()
			p.mu.Unlock()
			return n, nil
		}
		if in.reset {
			p.mu.Unlock()
			return 0, NetFailed{Reason: "connection reset by peer"}
		}
		if in.closed {
			p.mu.Unlock()
			return 0, io.EOF
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			return 0, err
		}
	}
}

func (e *pipeConnEnd) write(t *rt.Task, closed *bool, data string) error {
	p := e.pipe
	stop := t.Done()
	for {
		p.mu.Lock()
		out := e.out
		if *closed {
			p.mu.Unlock()
			return errClosed
		}
		if out.gone {
			p.mu.Unlock()
			return NetFailed{Reason: "broken pipe"}
		}
		if n := min(readMax-len(out.buf), len(data)); n > 0 {
			out.appendLocked([]byte(data[:n]))
			data = data[n:]
			p.signal()
		}
		if data == "" {
			p.mu.Unlock()
			return nil
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			t.Check()
			return err
		}
	}
}

func (e *pipeConnEnd) sendFDs(t *rt.Task, closed *bool, data string, fds []*FD) error {
	if len(fds) > MaxControlFDs {
		return NetFailed{Reason: "too many FDs"}
	}
	if len(data) > unixFrameMax {
		return NetFailed{Reason: "FD message data too large"}
	}
	p := e.pipe
	p.mu.Lock()
	if *closed {
		p.mu.Unlock()
		return errClosed
	}
	handles := make([]pipeFDHandle, len(fds))
	for i, fd := range fds {
		h, ok := fd.pipeHandleLocked(p)
		if !ok {
			p.mu.Unlock()
			return NetFailed{Reason: "invalid or closed FD"}
		}
		handles[i] = h
	}
	for _, h := range handles {
		h.retainLocked()
	}
	var payload [4]byte
	binary.BigEndian.PutUint32(payload[:], uint32(len(data)))
	msg := append(payload[:], data...)
	cmsgQueued := false
	startPos := e.out.written
	p.mu.Unlock()

	releaseQueued := false
	defer func() {
		if releaseQueued {
			p.mu.Lock()
			for _, h := range handles {
				h.releaseLocked()
			}
			p.mu.Unlock()
		}
	}()

	stop := t.Done()
	for len(msg) > 0 {
		p.mu.Lock()
		out := e.out
		if *closed {
			p.mu.Unlock()
			if !cmsgQueued {
				releaseQueued = true
			}
			return errClosed
		}
		if out.gone {
			p.mu.Unlock()
			if !cmsgQueued {
				releaseQueued = true
			}
			return NetFailed{Reason: "broken pipe"}
		}
		if n := min(readMax-len(out.buf), len(msg)); n > 0 {
			if !cmsgQueued && len(handles) > 0 {
				startPos = out.written
				out.cmsgs = append(out.cmsgs, pipeCmsg{pos: startPos, fds: handles})
				cmsgQueued = true
			}
			out.appendLocked(msg[:n])
			msg = msg[n:]
			p.signal()
		}
		if len(msg) == 0 {
			p.mu.Unlock()
			return nil
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			if !cmsgQueued {
				releaseQueued = true
			}
			t.Check()
			return err
		}
	}
	if !cmsgQueued && len(handles) > 0 {
		releaseQueued = true
	}
	return nil
}

func (e *pipeConnEnd) recvFDs(t *rt.Task, closed *bool, maxFDs int) (NetReceivedFDs, error) {
	if maxFDs < 0 || maxFDs > MaxControlFDs {
		return NetReceivedFDs{}, NetFailed{Reason: "invalid maxFDs"}
	}
	p := e.pipe
	stop := t.Done()
	var hdr [4]byte
	hdrRead := 0
	var handles []pipeFDHandle
	cleanupHandles := func() {
		if len(handles) == 0 {
			return
		}
		p.mu.Lock()
		for _, h := range handles {
			h.releaseLocked()
		}
		p.mu.Unlock()
		handles = nil
	}

	for hdrRead < 4 {
		p.mu.Lock()
		in := e.in
		if *closed {
			p.mu.Unlock()
			cleanupHandles()
			return NetReceivedFDs{}, errClosed
		}
		if len(in.buf) > 0 {
			if hdrRead == 0 {
				handles = in.popCmsgsAtLocked(in.readPos)
			}
			n := copy(hdr[hdrRead:], in.buf)
			in.takeLocked(n)
			hdrRead += n
			p.signal()
			p.mu.Unlock()
			continue
		}
		if in.reset {
			p.mu.Unlock()
			cleanupHandles()
			return NetReceivedFDs{}, NetFailed{Reason: "connection reset by peer"}
		}
		if in.closed {
			p.mu.Unlock()
			cleanupHandles()
			if hdrRead > 0 {
				return NetReceivedFDs{}, NetFailed{Reason: io.ErrUnexpectedEOF.Error()}
			}
			return NetReceivedFDs{}, NetFailed{Reason: io.EOF.Error()}
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			cleanupHandles()
			t.Check()
			return NetReceivedFDs{}, err
		}
	}

	if len(handles) > maxFDs {
		cleanupHandles()
		return NetReceivedFDs{}, NetFailed{Reason: "received FDs exceeded maxFDs"}
	}

	dataLen := int(binary.BigEndian.Uint32(hdr[:]))
	if dataLen > unixFrameMax {
		cleanupHandles()
		return NetReceivedFDs{}, NetFailed{Reason: "FD message frame too large"}
	}

	buf := make([]byte, dataLen)
	pos := 0
	for pos < dataLen {
		p.mu.Lock()
		in := e.in
		if *closed {
			p.mu.Unlock()
			cleanupHandles()
			return NetReceivedFDs{}, errClosed
		}
		if len(in.buf) > 0 {
			n := copy(buf[pos:], in.buf)
			in.takeLocked(n)
			pos += n
			p.signal()
			p.mu.Unlock()
			continue
		}
		if in.reset {
			p.mu.Unlock()
			cleanupHandles()
			return NetReceivedFDs{}, NetFailed{Reason: "connection reset by peer"}
		}
		if in.closed {
			p.mu.Unlock()
			cleanupHandles()
			return NetReceivedFDs{}, NetFailed{Reason: io.ErrUnexpectedEOF.Error()}
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			cleanupHandles()
			t.Check()
			return NetReceivedFDs{}, err
		}
	}

	outFDs := make([]*FD, len(handles))
	for i, h := range handles {
		outFDs[i] = &FD{
			pipe:  p,
			kind:  h.kind,
			fdNum: h.fdNum,
			plist: h.plist,
			pconn: h.pconn,
		}
	}
	return NetReceivedFDs{Data: string(buf), FDs: outFDs}, nil
}

// pipeListener is a pipe's Listener as a Go net.Listener (GoListener), so
// net/http serves it as it serves a socket.
type pipeListener struct{ l *Listener }

func (pl pipeListener) Accept() (gonet.Conn, error) {
	end, err := pl.l.pipeAcceptEnd(nil) // Close ends the wait
	if err != nil {
		return nil, goErr(err)
	}
	c := &Conn{pipe: pl.l.pipe, end: end, in: end.in, out: end.out, local: end.local, remote: end.remote}
	return &pipeConn{c: c, rd: makeDeadline(), wd: makeDeadline()}, nil
}

// GoDial is p.Dial(addr) as a Go net.Conn, for a Go client of a server
// that serves a pipe listener (http's benchmark).
func (p *PipeNet) GoDial(addr string) (gonet.Conn, error) {
	c, err := p.Dial(addr)
	if err != nil {
		return nil, err
	}
	return &pipeConn{c: c, rd: makeDeadline(), wd: makeDeadline()}, nil
}

func (pl pipeListener) Close() error     { pl.l.pipeClose(); return nil }
func (pl pipeListener) Addr() gonet.Addr { return pipeAddr(pl.l.addr) }

// pipeConn is one end of a pipe connection as a Go net.Conn. Its reads
// and writes wait on the pipe as the Ergo ones do, and a deadline ends a
// wait as a stop does, with os.ErrDeadlineExceeded (net/http moves a read
// deadline into the past to end a read it no longer wants).
type pipeConn struct {
	c      *Conn
	rd, wd deadline
}

func (pc *pipeConn) Read(b []byte) (int, error) {
	stop := pc.rd.wait()
	if closed(stop) {
		return 0, os.ErrDeadlineExceeded
	}
	n, err := pc.c.pipeReadOn(stop, func(in []byte) int { return copy(b, in) })
	return n, goErr(err)
}

func (pc *pipeConn) Write(b []byte) (int, error) {
	stop := pc.wd.wait()
	if closed(stop) {
		return 0, os.ErrDeadlineExceeded
	}
	n, err := pc.c.pipeWriteOn(stop, string(b))
	return n, goErr(err)
}

func (pc *pipeConn) Close() error                       { pc.c.pipeClose(); return nil }
func (pc *pipeConn) LocalAddr() gonet.Addr              { return pipeAddr(pc.c.local) }
func (pc *pipeConn) RemoteAddr() gonet.Addr             { return pipeAddr(pc.c.remote) }
func (pc *pipeConn) SetReadDeadline(t time.Time) error  { pc.rd.set(t); return nil }
func (pc *pipeConn) SetWriteDeadline(t time.Time) error { pc.wd.set(t); return nil }
func (pc *pipeConn) SetDeadline(t time.Time) error {
	pc.rd.set(t)
	pc.wd.set(t)
	return nil
}

// goErr is a pipe failure as Go's net gives it: the end of the stream
// io.EOF, a call after the own close net.ErrClosed, a deadline
// os.ErrDeadlineExceeded, and any other the NetFailed itself.
func goErr(err error) error {
	switch err {
	case errStopped:
		return os.ErrDeadlineExceeded
	case errClosed, errListenerClosed:
		return gonet.ErrClosed
	}
	return err
}

// pipeAddr is a pipe address as a Go net.Addr.
type pipeAddr string

func (pipeAddr) Network() string  { return "pipe" }
func (a pipeAddr) String() string { return string(a) }

// deadline is a read or write deadline of a pipeConn, as Go's net.Pipe
// keeps one (net/pipe.go pipeDeadline): wait's channel closes once the
// deadline passes, and a later set to a time ahead, or to zero, gives a new
// open one.
type deadline struct {
	mu     sync.Mutex // guards timer and cancel
	timer  *time.Timer
	cancel chan struct{}
}

func makeDeadline() deadline { return deadline{cancel: make(chan struct{})} }

func (d *deadline) set(t time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer != nil && !d.timer.Stop() {
		<-d.cancel // the timer fired: wait for its close of cancel
	}
	d.timer = nil
	was := closed(d.cancel)
	if t.IsZero() {
		if was {
			d.cancel = make(chan struct{})
		}
		return
	}
	if dur := time.Until(t); dur > 0 {
		if was {
			d.cancel = make(chan struct{})
		}
		cancel := d.cancel
		d.timer = time.AfterFunc(dur, func() { close(cancel) })
		return
	}
	if !was {
		close(d.cancel)
	}
}

func (d *deadline) wait() chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cancel
}

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
