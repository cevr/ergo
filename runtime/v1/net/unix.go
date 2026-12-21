package net

import (
	"io"
	gonet "net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cevr/ergo/runtime/rt"
	v1 "github.com/cevr/ergo/runtime/v1"
)

// NetReceivedFDs is net.ReceivedFDs: data and file descriptors received
// in one RecvFDs call.
type NetReceivedFDs struct {
	Data string
	FDs  []*FD
}

// FD is net.FD: an owned OS file descriptor or in-memory handle that
// may be duplicated, inspected, sent across UnixConn.SendFDs, or
// converted into a listener or connection.
type FD struct {
	mu     sync.Mutex
	closed bool
	file   *os.File

	pipe  *PipeNet
	kind  pipeFDKind
	fdNum int
	plist *pipeListenerState
	pconn *pipeConnEnd
}

// runtimeOnly implements net.FD's private operation (runtime/v1/sealed.go).
func (*FD) runtimeOnly() {}

func (f *FD) pipeHandleLocked(p *PipeNet) (pipeFDHandle, bool) {
	if f == nil {
		return pipeFDHandle{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || f.pipe != p || p == nil {
		return pipeFDHandle{}, false
	}
	return pipeFDHandle{
		pipe:  f.pipe,
		kind:  f.kind,
		fdNum: f.fdNum,
		plist: f.plist,
		pconn: f.pconn,
	}, true
}

// Close releases f. A second Close does nothing.
//
//ergo:host
//ergo:wait none
func (f *FD) Close() {
	if f == nil {
		return
	}
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return
	}
	f.closed = true
	file := f.file
	p := f.pipe
	h := pipeFDHandle{pipe: p, kind: f.kind, fdNum: f.fdNum, plist: f.plist, pconn: f.pconn}
	f.file = nil
	f.pipe = nil
	f.plist = nil
	f.pconn = nil
	f.mu.Unlock()

	if p != nil {
		p.mu.Lock()
		h.releaseLocked()
		p.mu.Unlock()
		return
	}
	if file != nil {
		osCloseFile(file)
	}
}

// Fd returns f's integer descriptor, or -1 if f is closed.
//
//ergo:host
//ergo:wait none
func (f *FD) Fd() int {
	if f == nil {
		return -1
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return -1
	}
	if f.pipe != nil {
		return f.fdNum
	}
	if f.file != nil {
		return osFileFd(f.file)
	}
	return -1
}

// Dup returns an independent duplicate FD referring to the same kernel
// descriptor or in-memory endpoint.
//
//ergo:host
//ergo:wait none
func (f *FD) Dup() (*FD, error) {
	if f == nil {
		return nil, NetFailed{Reason: "use of closed FD"}
	}
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return nil, NetFailed{Reason: "use of closed FD"}
	}
	if f.pipe != nil {
		p := f.pipe
		h := pipeFDHandle{pipe: p, kind: f.kind, fdNum: 0, plist: f.plist, pconn: f.pconn}
		f.mu.Unlock()
		p.mu.Lock()
		h.fdNum = p.nextFDLocked()
		h.retainLocked()
		p.mu.Unlock()
		return &FD{
			pipe:  p,
			kind:  h.kind,
			fdNum: h.fdNum,
			plist: h.plist,
			pconn: h.pconn,
		}, nil
	}
	file := f.file
	dup, err := osDupFile(file)
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return &FD{file: dup}, nil
}

func (f *FD) take() (*os.File, *PipeNet, pipeFDHandle, error) {
	if f == nil {
		return nil, nil, pipeFDHandle{}, NetFailed{Reason: "use of closed FD"}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, nil, pipeFDHandle{}, NetFailed{Reason: "use of closed FD"}
	}
	f.closed = true
	file := f.file
	p := f.pipe
	h := pipeFDHandle{pipe: p, kind: f.kind, fdNum: f.fdNum, plist: f.plist, pconn: f.pconn}
	f.file = nil
	f.pipe = nil
	f.plist = nil
	f.pconn = nil
	return file, p, h, nil
}

// IntoListener converts f into a stream Listener, consuming f.
//
//ergo:host
//ergo:wait none
func (f *FD) IntoListener() (*Listener, error) {
	file, p, h, err := f.take()
	if err != nil {
		return nil, err
	}
	if p != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		if h.kind != fdTCPListener || h.plist == nil || h.plist.closed {
			h.releaseLocked()
			return nil, NetFailed{Reason: "FD is not an open TCP listener"}
		}
		return &Listener{pipe: p, addr: h.plist.addr, state: h.plist}, nil
	}
	return osIntoListener(file)
}

// IntoUnixListener converts f into a UnixListener, consuming f.
//
//ergo:host
//ergo:wait none
func (f *FD) IntoUnixListener() (*UnixListener, error) {
	file, p, h, err := f.take()
	if err != nil {
		return nil, err
	}
	if p != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		if h.kind != fdUnixListener || h.plist == nil || h.plist.closed {
			h.releaseLocked()
			return nil, NetFailed{Reason: "FD is not an open Unix listener"}
		}
		return &UnixListener{pipe: p, addr: h.plist.addr, state: h.plist, unlinkOnClose: false}, nil
	}
	return osIntoUnixListener(file)
}

// IntoConn converts f into a stream Conn, consuming f.
//
//ergo:host
//ergo:wait none
func (f *FD) IntoConn() (*Conn, error) {
	file, p, h, err := f.take()
	if err != nil {
		return nil, err
	}
	if p != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		if h.kind != fdTCPConn || h.pconn == nil || h.pconn.shut {
			h.releaseLocked()
			return nil, NetFailed{Reason: "FD is not an open TCP connection"}
		}
		end := h.pconn
		return &Conn{pipe: p, end: end, in: end.in, out: end.out, local: end.local, remote: end.remote}, nil
	}
	return osIntoConn(file)
}

// IntoUnixConn converts f into a UnixConn, consuming f.
//
//ergo:host
//ergo:wait none
func (f *FD) IntoUnixConn() (*UnixConn, error) {
	file, p, h, err := f.take()
	if err != nil {
		return nil, err
	}
	if p != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		if h.kind != fdUnixConn || h.pconn == nil || h.pconn.shut {
			h.releaseLocked()
			return nil, NetFailed{Reason: "FD is not an open Unix connection"}
		}
		return &UnixConn{pipe: p, end: h.pconn}, nil
	}
	return osIntoUnixConn(file)
}

// DupFD returns an independent duplicate FD referring to l's socket.
//
//ergo:host
//ergo:wait none
func (l *Listener) DupFD() (*FD, error) {
	if l == nil {
		return nil, errListenerClosed
	}
	if l.host != nil {
		return osDupListenerFD(l.host)
	}
	p := l.pipe
	if p == nil {
		return nil, errListenerClosed
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if l.closed || l.state == nil || l.state.closed {
		return nil, errListenerClosed
	}
	l.state.refs++
	return &FD{
		pipe:  p,
		kind:  fdTCPListener,
		fdNum: p.nextFDLocked(),
		plist: l.state,
	}, nil
}

// DupFD returns an independent duplicate FD referring to c's socket.
//
//ergo:host
//ergo:wait none
func (c *Conn) DupFD() (*FD, error) {
	if c == nil {
		return nil, errClosed
	}
	if c.host != nil {
		return osDupConnFD(c.host)
	}
	p := c.pipe
	if p == nil {
		return nil, errClosed
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.shut || c.end == nil || c.end.shut {
		return nil, errClosed
	}
	c.end.refs++
	return &FD{
		pipe:  p,
		kind:  fdTCPConn,
		fdNum: p.nextFDLocked(),
		pconn: c.end,
	}, nil
}

// UnixListener is net.UnixListener: a bound Unix domain socket accepting
// UnixConn connections.
type UnixListener struct {
	host *osUnixListener

	pipe          *PipeNet
	addr          string
	state         *pipeListenerState
	unlinkOnClose bool
	closed        bool
}

// runtimeOnly implements net.UnixListener's private operation.
func (*UnixListener) runtimeOnly() {}

// Addr returns the filesystem path l is bound to.
//
//ergo:host
//ergo:wait none
func (l *UnixListener) Addr() string {
	if l == nil {
		return ""
	}
	if l.host != nil {
		return osUnixListenerAddr(l.host)
	}
	return l.addr
}

// SetUnlinkOnClose controls whether Close unlinks the socket path.
//
//ergo:host
//ergo:wait none
func (l *UnixListener) SetUnlinkOnClose(unlink bool) {
	if l == nil {
		return
	}
	if l.host != nil {
		osUnixListenerSetUnlink(l.host, unlink)
		return
	}
	if l.pipe == nil {
		return
	}
	l.pipe.mu.Lock()
	l.unlinkOnClose = unlink
	l.pipe.mu.Unlock()
}

// Accept waits on t for the next connection dialed to l.
//
//ergo:host
//ergo:wait caller
func (l *UnixListener) Accept(t *rt.Task) (*UnixConn, error) {
	t.Check()
	if l == nil {
		return nil, errListenerClosed
	}
	if l.host != nil {
		return osUnixListenerAccept(t, l.host)
	}
	p := l.pipe
	if p == nil {
		return nil, errListenerClosed
	}
	p.mu.Lock()
	closed := l.closed
	st := l.state
	p.mu.Unlock()
	if closed || st == nil {
		return nil, errListenerClosed
	}
	end, err := st.acceptOn(t.Done())
	if err == errStopped {
		t.Check()
	}
	if err != nil {
		return nil, err
	}
	return &UnixConn{pipe: p, end: end}, nil
}

// DupFD returns an independent duplicate FD referring to l's socket.
//
//ergo:host
//ergo:wait none
func (l *UnixListener) DupFD() (*FD, error) {
	if l == nil {
		return nil, errListenerClosed
	}
	if l.host != nil {
		return osDupUnixListenerFD(l.host)
	}
	p := l.pipe
	if p == nil {
		return nil, errListenerClosed
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if l.closed || l.state == nil || l.state.closed {
		return nil, errListenerClosed
	}
	l.state.refs++
	return &FD{
		pipe:  p,
		kind:  fdUnixListener,
		fdNum: p.nextFDLocked(),
		plist: l.state,
	}, nil
}

// Close releases l. A second Close does nothing.
//
//ergo:host
//ergo:wait none
func (l *UnixListener) Close() {
	if l == nil {
		return
	}
	if l.host != nil {
		osUnixListenerClose(l.host)
		return
	}
	p := l.pipe
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if l.closed {
		return
	}
	l.closed = true
	if l.unlinkOnClose && p.unixListeners[l.addr] == l.state {
		delete(p.unixListeners, l.addr)
		p.signal()
	}
	if l.state != nil {
		l.state.refs--
		if l.state.refs == 0 && !l.state.closed {
			l.state.closed = true
			for _, c := range l.state.backlog {
				c.reset()
			}
			l.state.backlog = nil
			p.signal()
		}
	}
}

// UnixConn is net.UnixConn: one end of a Unix domain socket stream
// supporting both byte streams and SCM_RIGHTS FD passing.
type UnixConn struct {
	host *osUnixConn
	buf  []byte

	pipe   *PipeNet
	end    *pipeConnEnd
	closed bool
}

// runtimeOnly implements net.UnixConn's private operation.
func (*UnixConn) runtimeOnly() {}

// Read returns the next chunk written by the peer, or "" at EOF.
//
//ergo:host
//ergo:wait caller
func (c *UnixConn) Read(t *rt.Task) (string, error) {
	t.Check()
	if c == nil {
		return "", errClosed
	}
	if c.host != nil {
		if c.buf == nil {
			c.buf = make([]byte, readMax)
		}
		return osUnixConnRead(t, c.host, c.buf)
	}
	if c.pipe == nil || c.end == nil {
		return "", errClosed
	}
	return c.end.read(t, &c.closed)
}

// Write writes all bytes of data to the peer.
//
//ergo:host
//ergo:wait caller
func (c *UnixConn) Write(t *rt.Task, data string) error {
	t.Check()
	if c == nil {
		return errClosed
	}
	if c.host != nil {
		return osUnixConnWrite(t, c.host, data)
	}
	if c.pipe == nil || c.end == nil {
		return errClosed
	}
	return c.end.write(t, &c.closed, data)
}

// SendFDs sends a framed data message with attached file descriptors.
//
//ergo:host
//ergo:wait caller
func (c *UnixConn) SendFDs(t *rt.Task, data string, fds []*FD) error {
	t.Check()
	if c == nil {
		return errClosed
	}
	if c.host != nil {
		return osUnixConnSendFDs(t, c.host, data, fds)
	}
	if c.pipe == nil || c.end == nil {
		return errClosed
	}
	return c.end.sendFDs(t, &c.closed, data, fds)
}

// SendMsg sends unframed stream bytes with fds attached in one sendmsg.
//
//ergo:host
//ergo:wait caller
func (c *UnixConn) SendMsg(t *rt.Task, data string, fds []*FD) (int, error) {
	t.Check()
	if c == nil {
		return 0, errClosed
	}
	if c.host != nil {
		h, ok := any(c.host).(unixMsgHost)
		if !ok {
			return 0, NetFailed{Reason: "unix domain sockets are not supported on this OS"}
		}
		if len(fds) > MaxControlFDs {
			return 0, NetFailed{Reason: "too many FDs"}
		}
		tempFiles := make([]*os.File, 0, len(fds))
		defer func() {
			for _, tf := range tempFiles {
				_ = tf.Close()
			}
		}()
		rawFDs := make([]int, len(fds))
		for i, fd := range fds {
			if fd == nil {
				return 0, NetFailed{Reason: "use of closed FD"}
			}
			fd.mu.Lock()
			closed := fd.closed
			pipe := fd.pipe
			file := fd.file
			var tf *os.File
			var err error
			if !closed && pipe == nil && file != nil {
				tf, err = osDupFile(file)
			}
			fd.mu.Unlock()
			if closed || file == nil {
				return 0, NetFailed{Reason: "use of closed FD"}
			}
			if pipe != nil {
				return 0, NetFailed{Reason: "cannot send in-memory FD over host socket"}
			}
			if err != nil {
				return 0, err
			}
			tempFiles = append(tempFiles, tf)
			raw := osFileFd(tf)
			if raw < 0 {
				return 0, NetFailed{Reason: "use of closed FD"}
			}
			rawFDs[i] = raw
		}
		var oob []byte
		if len(rawFDs) > 0 {
			oob = syscall.UnixRights(rawFDs...)
		}
		msg := []byte(data)
		disarm := onStop(t, h.SetWriteDeadline)
		n, _, err := h.WriteMsgUnix(msg, oob, nil)
		if err == nil && n < len(msg) {
			for off := n; off < len(msg); {
				nw, werr := h.Write(msg[off:])
				off += nw
				if werr != nil {
					err = werr
					break
				}
			}
		}
		fired := disarm()
		if err == nil {
			return len(msg), nil
		}
		if fired {
			t.Check()
		}
		return n, NetFailed{Reason: err.Error()}
	}
	if c.pipe == nil || c.end == nil {
		return 0, errClosed
	}
	return c.end.sendMsg(t, &c.closed, data, fds)
}

type unixMsgHost interface {
	WriteMsgUnix(b, oob []byte, addr *gonet.UnixAddr) (int, int, error)
	ReadMsgUnix(b, oob []byte) (int, int, int, *gonet.UnixAddr, error)
	SetWriteDeadline(t time.Time) error
	SetReadDeadline(t time.Time) error
	Write(b []byte) (int, error)
	Read(b []byte) (int, error)
}

// RecvMsg receives unframed stream bytes and up to maxFDs descriptors in
// one recvmsg.
//
//ergo:host
//ergo:wait caller
func (c *UnixConn) RecvMsg(t *rt.Task, maxBytes int, maxFDs int) (NetReceivedFDs, error) {
	t.Check()
	if c == nil {
		return NetReceivedFDs{}, errClosed
	}
	if maxBytes <= 0 || maxBytes > readMax {
		return NetReceivedFDs{}, NetFailed{Reason: "invalid maxBytes"}
	}
	if maxFDs < 0 || maxFDs > MaxControlFDs {
		return NetReceivedFDs{}, NetFailed{Reason: "invalid maxFDs"}
	}
	if c.host != nil {
		h, ok := any(c.host).(unixMsgHost)
		if !ok {
			return NetReceivedFDs{}, NetFailed{Reason: "unix domain sockets are not supported on this OS"}
		}
		oob := make([]byte, syscall.CmsgSpace(max(maxFDs, 1)*4))
		buf := make([]byte, maxBytes)
		var files []*os.File
		closeFiles := func() {
			for _, f := range files {
				_ = f.Close()
			}
			files = nil
		}
		disarm := onStop(t, h.SetReadDeadline)
		n, oobn, flags, _, err := h.ReadMsgUnix(buf, oob)
		fired := disarm()
		if oobn > 0 {
			scms, perr := syscall.ParseSocketControlMessage(oob[:oobn])
			for _, scm := range scms {
				got, rerr := syscall.ParseUnixRights(&scm)
				for _, raw := range got {
					syscall.CloseOnExec(raw)
					files = append(files, os.NewFile(uintptr(raw), "fd"))
				}
				if rerr != nil && perr == nil {
					perr = rerr
				}
			}
			if flags&syscall.MSG_CTRUNC != 0 || len(files) > maxFDs {
				closeFiles()
				return NetReceivedFDs{}, NetFailed{Reason: "received FDs exceeded maxFDs"}
			}
			if perr != nil {
				closeFiles()
				return NetReceivedFDs{}, NetFailed{Reason: perr.Error()}
			}
		}
		if err != nil {
			closeFiles()
			if err == io.EOF {
				return NetReceivedFDs{}, NetFailed{Reason: "EOF"}
			}
			if fired {
				t.Check()
			}
			return NetReceivedFDs{}, NetFailed{Reason: err.Error()}
		}
		if n == 0 && len(files) == 0 {
			closeFiles()
			return NetReceivedFDs{}, NetFailed{Reason: "EOF"}
		}
		outFDs := make([]*FD, len(files))
		for i, f := range files {
			outFDs[i] = &FD{file: f}
		}
		return NetReceivedFDs{Data: string(buf[:n]), FDs: outFDs}, nil
	}
	if c.pipe == nil || c.end == nil {
		return NetReceivedFDs{}, errClosed
	}
	return c.end.recvMsg(t, &c.closed, maxBytes, maxFDs)
}

// sendMsg queues unframed stream bytes with fds attached at their start.
func (e *pipeConnEnd) sendMsg(t *rt.Task, closed *bool, data string, fds []*FD) (int, error) {
	if len(fds) > MaxControlFDs {
		return 0, NetFailed{Reason: "too many FDs"}
	}
	p := e.pipe
	p.mu.Lock()
	if *closed {
		p.mu.Unlock()
		return 0, errClosed
	}
	handles := make([]pipeFDHandle, len(fds))
	for i, fd := range fds {
		h, ok := fd.pipeHandleLocked(p)
		if !ok {
			p.mu.Unlock()
			return 0, NetFailed{Reason: "invalid or closed FD"}
		}
		handles[i] = h
	}
	for _, h := range handles {
		h.retainLocked()
	}
	msg := []byte(data)
	cmsgQueued := false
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
	if len(msg) == 0 {
		if len(handles) > 0 {
			p.mu.Lock()
			if *closed {
				p.mu.Unlock()
				releaseQueued = true
				return 0, errClosed
			}
			out := e.out
			if out.gone {
				p.mu.Unlock()
				releaseQueued = true
				return 0, NetFailed{Reason: "broken pipe"}
			}
			out.cmsgs = append(out.cmsgs, pipeCmsg{pos: out.written, fds: handles})
			p.signal()
			p.mu.Unlock()
			return 0, nil
		}
		return 0, nil
	}
	for len(msg) > 0 {
		p.mu.Lock()
		out := e.out
		if *closed {
			p.mu.Unlock()
			if !cmsgQueued {
				releaseQueued = true
			}
			return 0, errClosed
		}
		if out.gone {
			p.mu.Unlock()
			if !cmsgQueued {
				releaseQueued = true
			}
			return 0, NetFailed{Reason: "broken pipe"}
		}
		if n := min(readMax-len(out.buf), len(msg)); n > 0 {
			if !cmsgQueued && len(handles) > 0 {
				out.cmsgs = append(out.cmsgs, pipeCmsg{pos: out.written, fds: handles})
				cmsgQueued = true
			}
			out.appendLocked(msg[:n])
			msg = msg[n:]
			p.signal()
		}
		if len(msg) == 0 {
			p.mu.Unlock()
			return len(data), nil
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			if !cmsgQueued {
				releaseQueued = true
			}
			t.Check()
			return 0, err
		}
	}
	if !cmsgQueued {
		releaseQueued = true
	}
	return len(data), nil
}

// recvMsg takes unframed stream bytes and the descriptors queued at their
// start from the in-memory pipe.
func (e *pipeConnEnd) recvMsg(t *rt.Task, closed *bool, maxBytes int, maxFDs int) (NetReceivedFDs, error) {
	p := e.pipe
	stop := t.Done()
	var handles []pipeFDHandle
	cleanup := func() {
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
	for {
		p.mu.Lock()
		in := e.in
		if *closed {
			p.mu.Unlock()
			cleanup()
			return NetReceivedFDs{}, errClosed
		}
		if len(in.buf) > 0 {
			if len(handles) == 0 {
				handles = in.popCmsgsAtLocked(in.readPos)
			}
			n := min(maxBytes, len(in.buf))
			buf := append([]byte(nil), in.buf[:n]...)
			in.takeLocked(n)
			p.signal()
			p.mu.Unlock()
			if len(handles) > maxFDs {
				cleanup()
				return NetReceivedFDs{}, NetFailed{Reason: "received FDs exceeded maxFDs"}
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
		if in.reset {
			p.mu.Unlock()
			cleanup()
			return NetReceivedFDs{}, NetFailed{Reason: "connection reset by peer"}
		}
		if in.closed {
			p.mu.Unlock()
			cleanup()
			return NetReceivedFDs{}, NetFailed{Reason: "EOF"}
		}
		ch := p.changed
		p.mu.Unlock()
		if err := waitOn(ch, stop); err != nil {
			cleanup()
			t.Check()
			return NetReceivedFDs{}, err
		}
	}
}

// RecvFDs receives one framed message and up to maxFDs attached file
// descriptors.
//
//ergo:host
//ergo:wait caller
func (c *UnixConn) RecvFDs(t *rt.Task, maxFDs int) (NetReceivedFDs, error) {
	t.Check()
	if c == nil {
		return NetReceivedFDs{}, errClosed
	}
	if c.host != nil {
		return osUnixConnRecvFDs(t, c.host, maxFDs)
	}
	if c.pipe == nil || c.end == nil {
		return NetReceivedFDs{}, errClosed
	}
	return c.end.recvFDs(t, &c.closed, maxFDs)
}

// DupFD returns an independent duplicate FD referring to c's socket.
//
//ergo:host
//ergo:wait none
func (c *UnixConn) DupFD() (*FD, error) {
	if c == nil {
		return nil, errClosed
	}
	if c.host != nil {
		return osDupUnixConnFD(c.host)
	}
	p := c.pipe
	if p == nil {
		return nil, errClosed
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.closed || c.end == nil || c.end.shut {
		return nil, errClosed
	}
	c.end.refs++
	return &FD{
		pipe:  p,
		kind:  fdUnixConn,
		fdNum: p.nextFDLocked(),
		pconn: c.end,
	}, nil
}

// LocalAddr returns the local address string of c.
//
//ergo:host
//ergo:wait none
func (c *UnixConn) LocalAddr() string {
	if c == nil {
		return ""
	}
	if c.host != nil {
		return osUnixConnLocalAddr(c.host)
	}
	if c.end == nil {
		return ""
	}
	return c.end.local
}

// RemoteAddr returns the remote address string of c.
//
//ergo:host
//ergo:wait none
func (c *UnixConn) RemoteAddr() string {
	if c == nil {
		return ""
	}
	if c.host != nil {
		return osUnixConnRemoteAddr(c.host)
	}
	if c.end == nil {
		return ""
	}
	return c.end.remote
}

// Close releases c. A second Close does nothing.
//
//ergo:host
//ergo:wait none
func (c *UnixConn) Close() {
	if c == nil {
		return
	}
	if c.host != nil {
		osUnixConnClose(c.host)
		return
	}
	p := c.pipe
	if p == nil || c.end == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	c.end.refs--
	if c.end.refs == 0 {
		c.end.closeZeroLocked()
	}
	p.signal()
}

// NetListenUnix binds the host's Unix domain socket path.
//
//ergo:host
//ergo:wait none
func NetListenUnix(path string) (*UnixListener, error) {
	return osListenUnix(path)
}

// NetDialUnix connects to the host's Unix domain socket path, waiting on t.
//
//ergo:host
//ergo:wait caller
func NetDialUnix(t *rt.Task, path string) (*UnixConn, error) {
	t.Check()
	return osDialUnix(t, path)
}

// NetAdoptFD duplicates an open OS descriptor fd as an owned FD.
//
//ergo:host
//ergo:wait none
func NetAdoptFD(fd int) (*FD, error) {
	return osAdoptFD(fd)
}

// NetOpenFileFD opens the regular file at path read-only as an owned FD.
//
//ergo:host
//ergo:wait none
func NetOpenFileFD(path string) (*FD, error) {
	return osOpenFileFD(path)
}

// NetConfineUnix resolves a Unix domain socket path inside root for
// NewTestUnixHost, rejecting paths escaping root, abstract names, or NUL bytes.
//
//ergo:host
//ergo:wait none
func NetConfineUnix(root, path string) (string, error) {
	if strings.HasPrefix(path, "@") || strings.IndexByte(path, 0) >= 0 {
		return "", NetDenied{Addr: path}
	}
	if path == "" {
		return "", nil
	}
	resolved, err := v1.FSConfineLast(root, path)
	if err != nil {
		return "", NetDenied{Addr: path}
	}
	return resolved, nil
}
