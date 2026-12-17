//go:build unix

package net

import (
	"context"
	"encoding/binary"
	"io"
	gonet "net"
	"os"
	"syscall"
	"unsafe"

	"github.com/cevr/ergo/runtime/rt"
)

// errnoOf is err's errno, 0 for none.
func errnoOf(err error) int {
	e, _ := err.(syscall.Errno)
	return int(e)
}

// The NetHost* system calls (net.go), one each.
func rawSocket(family, typ int) (int, int) {
	fd, err := syscall.Socket(family, typ, 0)
	return fd, errnoOf(err)
}

func rawSetsockopt(fd, level, opt, value int) int {
	return errnoOf(syscall.SetsockoptInt(fd, level, opt, value))
}

func rawBind(fd int, sa string) int {
	_, _, e := syscall.Syscall(syscall.SYS_BIND, uintptr(fd), uintptr(unsafe.Pointer(unsafe.StringData(sa))), uintptr(len(sa)))
	return int(e)
}

func rawListen(fd, backlog int) int { return errnoOf(syscall.Listen(fd, backlog)) }

func rawAccept(fd int) (int, int) {
	r, _, e := syscall.Syscall(syscall.SYS_ACCEPT, uintptr(fd), 0, 0)
	return int(r), int(e)
}

func rawConnect(fd int, sa string) int {
	_, _, e := syscall.Syscall(syscall.SYS_CONNECT, uintptr(fd), uintptr(unsafe.Pointer(unsafe.StringData(sa))), uintptr(len(sa)))
	return int(e)
}

func rawRead(fd, most int) (string, int) {
	b := make([]byte, most)
	n, err := syscall.Read(fd, b)
	return string(b[:max(n, 0)]), errnoOf(err)
}

func rawWrite(fd int, data string) (int, int) {
	n, err := syscall.Write(fd, []byte(data))
	return n, errnoOf(err)
}

func rawClose(fd int) int { return errnoOf(syscall.Close(fd)) }

// rawDup is fcntl(fd, F_DUPFD_CLOEXEC, 0) as dupCloseOnExec makes it:
// the duplicate's descriptor and the errno.
func rawDup(fd int) (int, int) {
	syscall.ForkLock.RLock()
	n, err := syscall.Dup(fd)
	if err == nil {
		syscall.CloseOnExec(n)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return -1, errnoOf(err)
	}
	return n, 0
}

// rawKind is getsockopt(fd, SOL_SOCKET, SO_TYPE): the socket's type and
// the errno.
func rawKind(fd int) (int, int) {
	t, err := syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_TYPE)
	return t, errnoOf(err)
}

// rawOpenFile opens path read-only and close-on-exec as os.Open does,
// then fstat: the descriptor (-1 when the open failed), the errno of the
// open or else of the fstat, and 1 when the file is a regular one.
func rawOpenFile(path string) (int, int, int) {
	var fd int
	var err error
	for {
		fd, err = syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		return -1, errnoOf(err), 0
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return fd, errnoOf(err), 0
	}
	if st.Mode&syscall.S_IFMT == syscall.S_IFREG {
		return fd, 0, 1
	}
	return fd, 0, 0
}

// rawName is getsockname or getpeername (nr) of fd as the kernel's bytes.
func rawName(nr uintptr, fd int) (string, int) {
	var b [128]byte
	n := uint32(len(b))
	_, _, e := syscall.Syscall(nr, uintptr(fd), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	return string(b[:min(int(n), len(b))]), int(e)
}

func rawSockname(fd int) (string, int) { return rawName(syscall.SYS_GETSOCKNAME, fd) }

func rawPeername(fd int) (string, int) { return rawName(syscall.SYS_GETPEERNAME, fd) }

// rawSendFDs is one sendmsg of data with the descriptors fds names (4
// bytes each, little-endian) as one SCM_RIGHTS message.
func rawSendFDs(fd int, data, fds string) (int, int) {
	if len(fds)%4 != 0 || len(fds)/4 > MaxControlFDs {
		return 0, int(syscall.EINVAL)
	}
	var oob []byte
	if len(fds) > 0 {
		raw := make([]int, len(fds)/4)
		for i := range raw {
			raw[i] = int(int32(binary.LittleEndian.Uint32([]byte(fds[4*i : 4*i+4]))))
		}
		oob = syscall.UnixRights(raw...)
	}
	n, err := syscall.SendmsgN(fd, []byte(data), oob, nil, 0)
	return n, errnoOf(err)
}

// rawRecvFDs is one recvmsg of at most most bytes with room for maxFDs
// descriptors (at least one), each received set close-on-exec.
func rawRecvFDs(fd, most, maxFDs int) (string, string, int, int) {
	if most <= 0 || most > readMax || maxFDs < 0 || maxFDs > MaxControlFDs {
		return "", "", 0, int(syscall.EINVAL)
	}
	b := make([]byte, most)
	oob := make([]byte, syscall.CmsgSpace(max(maxFDs, 1)*4))
	n, oobn, flags, _, err := syscall.Recvmsg(fd, b, oob, 0)
	if err != nil {
		return "", "", 0, errnoOf(err)
	}
	var got []byte
	scms, _ := syscall.ParseSocketControlMessage(oob[:oobn])
	for i := range scms {
		raw, _ := syscall.ParseUnixRights(&scms[i])
		for _, r := range raw {
			syscall.CloseOnExec(r)
			got = binary.LittleEndian.AppendUint32(got, uint32(int32(r)))
		}
	}
	return string(b[:n]), string(got), flags, 0
}

type osUnixListener struct {
	*gonet.UnixListener
}

type osUnixConn struct {
	*gonet.UnixConn
}

func dupCloseOnExec(rawFD int) (*os.File, error) {
	if rawFD < 0 {
		return nil, NetFailed{Reason: "invalid file descriptor"}
	}
	syscall.ForkLock.RLock()
	newFD, err := syscall.Dup(rawFD)
	if err == nil {
		syscall.CloseOnExec(newFD)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	return os.NewFile(uintptr(newFD), "fd"), nil
}

func osCloseFile(f *os.File) {
	_ = f.Close()
}

func osFileFd(f *os.File) int {
	sc, err := f.SyscallConn()
	if err != nil {
		return -1
	}
	out := -1
	if err := sc.Control(func(u uintptr) {
		out = int(u)
	}); err != nil {
		return -1
	}
	return out
}

func osDupFile(f *os.File) (*os.File, error) {
	sc, err := f.SyscallConn()
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	var dup *os.File
	var dupErr error
	if err := sc.Control(func(u uintptr) {
		dup, dupErr = dupCloseOnExec(int(u))
	}); err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	if dupErr != nil {
		return nil, dupErr
	}
	return dup, nil
}

func osAdoptFD(fd int) (*FD, error) {
	f, err := dupCloseOnExec(fd)
	if err != nil {
		return nil, err
	}
	return &FD{file: f}, nil
}

func osOpenFileFD(path string) (*FD, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, NetFailed{Reason: err.Error()}
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, NetFailed{Reason: path + " is not a regular file"}
	}
	return &FD{file: f}, nil
}

func osDupListenerFD(ln gonet.Listener) (*FD, error) {
	type filer interface {
		File() (*os.File, error)
	}
	fl, ok := ln.(filer)
	if !ok {
		return nil, NetFailed{Reason: "listener does not expose a file descriptor"}
	}
	f, err := fl.File()
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	return &FD{file: f}, nil
}

func osDupConnFD(c gonet.Conn) (*FD, error) {
	type filer interface {
		File() (*os.File, error)
	}
	fc, ok := c.(filer)
	if !ok {
		return nil, NetFailed{Reason: "connection does not expose a file descriptor"}
	}
	f, err := fc.File()
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	return &FD{file: f}, nil
}

func osDupUnixListenerFD(l *osUnixListener) (*FD, error) {
	f, err := l.File()
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	return &FD{file: f}, nil
}

func osDupUnixConnFD(c *osUnixConn) (*FD, error) {
	f, err := c.File()
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	return &FD{file: f}, nil
}

func osIntoListener(f *os.File) (*Listener, error) {
	defer func() { _ = f.Close() }()
	ln, err := gonet.FileListener(f)
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	if _, isUnix := ln.(*gonet.UnixListener); isUnix {
		_ = ln.Close()
		return nil, NetFailed{Reason: "FD is a unix listener, use UnixListenFromFD"}
	}
	return &Listener{host: ln}, nil
}

func osIntoUnixListener(f *os.File) (*UnixListener, error) {
	defer func() { _ = f.Close() }()
	ln, err := gonet.FileListener(f)
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	ul, ok := ln.(*gonet.UnixListener)
	if !ok {
		_ = ln.Close()
		return nil, NetFailed{Reason: "FD is not a unix listener"}
	}
	ul.SetUnlinkOnClose(false)
	return &UnixListener{host: &osUnixListener{ul}}, nil
}

func osIntoConn(f *os.File) (*Conn, error) {
	defer func() { _ = f.Close() }()
	c, err := gonet.FileConn(f)
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	if _, isUnix := c.(*gonet.UnixConn); isUnix {
		_ = c.Close()
		return nil, NetFailed{Reason: "FD is a unix connection, use UnixConnFromFD"}
	}
	return &Conn{host: c}, nil
}

func osIntoUnixConn(f *os.File) (*UnixConn, error) {
	defer func() { _ = f.Close() }()
	c, err := gonet.FileConn(f)
	if err != nil {
		return nil, NetFailed{Reason: err.Error()}
	}
	uc, ok := c.(*gonet.UnixConn)
	if !ok {
		_ = c.Close()
		return nil, NetFailed{Reason: "FD is not a unix connection"}
	}
	return &UnixConn{host: &osUnixConn{uc}}, nil
}

func osListenUnix(path string) (*UnixListener, error) {
	if path == "" {
		return nil, NetListenFailed{Addr: path, Reason: "missing address"}
	}
	ln, err := gonet.ListenUnix("unix", &gonet.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, NetListenFailed{Addr: path, Reason: reason(err)}
	}
	return &UnixListener{host: &osUnixListener{ln}}, nil
}

func osDialUnix(t *rt.Task, path string) (*UnixConn, error) {
	if path == "" {
		return nil, NetDialFailed{Addr: path, Reason: "missing address"}
	}
	ctx := context.Background()
	if t.Done() != nil {
		ctx = rt.GoContext(t)
	}
	c, err := (&gonet.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		t.Check()
		return nil, NetDialFailed{Addr: path, Reason: reason(err)}
	}
	uc, ok := c.(*gonet.UnixConn)
	if !ok {
		_ = c.Close()
		return nil, NetDialFailed{Addr: path, Reason: "unexpected connection type"}
	}
	return &UnixConn{host: &osUnixConn{uc}}, nil
}

func osUnixListenerAddr(l *osUnixListener) string {
	if a := l.Addr(); a != nil {
		return a.String()
	}
	return ""
}

func osUnixListenerSetUnlink(l *osUnixListener, unlink bool) {
	l.SetUnlinkOnClose(unlink)
}

func osUnixListenerClose(l *osUnixListener) {
	_ = l.Close()
}

func osUnixListenerAccept(t *rt.Task, l *osUnixListener) (*UnixConn, error) {
	disarm := onStop(t, l.SetDeadline)
	conn, err := l.AcceptUnix()
	fired := disarm()
	if err == nil {
		return &UnixConn{host: &osUnixConn{conn}}, nil
	}
	if fired {
		t.Check()
	}
	return nil, NetFailed{Reason: err.Error()}
}

func osUnixConnLocalAddr(c *osUnixConn) string {
	if a := c.LocalAddr(); a != nil {
		return a.String()
	}
	return ""
}

func osUnixConnRemoteAddr(c *osUnixConn) string {
	if a := c.RemoteAddr(); a != nil {
		return a.String()
	}
	return ""
}

func osUnixConnClose(c *osUnixConn) {
	_ = c.Close()
}

func osUnixConnRead(t *rt.Task, c *osUnixConn, buf []byte) (string, error) {
	disarm := onStop(t, c.SetReadDeadline)
	n, err := c.Read(buf)
	fired := disarm()
	if n > 0 {
		return string(buf[:n]), nil
	}
	if err == io.EOF {
		return "", nil
	}
	if fired {
		t.Check()
	}
	return "", NetFailed{Reason: err.Error()}
}

func osUnixConnWrite(t *rt.Task, c *osUnixConn, data string) error {
	disarm := onStop(t, c.SetWriteDeadline)
	_, err := io.WriteString(c.UnixConn, data)
	fired := disarm()
	if err == nil {
		return nil
	}
	if fired {
		t.Check()
	}
	return NetFailed{Reason: err.Error()}
}

func osUnixConnSendFDs(t *rt.Task, c *osUnixConn, data string, fds []*FD) error {
	if len(fds) > MaxControlFDs {
		return NetFailed{Reason: "too many FDs"}
	}
	if len(data) > unixFrameMax {
		return NetFailed{Reason: "FD message data too large"}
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
			return NetFailed{Reason: "use of closed FD"}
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
			return NetFailed{Reason: "use of closed FD"}
		}
		if pipe != nil {
			return NetFailed{Reason: "cannot send in-memory FD over host socket"}
		}
		if err != nil {
			return err
		}
		tempFiles = append(tempFiles, tf)
		raw := osFileFd(tf)
		if raw < 0 {
			return NetFailed{Reason: "use of closed FD"}
		}
		rawFDs[i] = raw
	}

	msg := make([]byte, 4+len(data))
	binary.BigEndian.PutUint32(msg[:4], uint32(len(data)))
	copy(msg[4:], data)

	var oob []byte
	if len(rawFDs) > 0 {
		oob = syscall.UnixRights(rawFDs...)
	}

	disarm := onStop(t, c.SetWriteDeadline)
	n, _, err := c.WriteMsgUnix(msg, oob, nil)
	if err == nil && n < len(msg) {
		for off := n; off < len(msg); {
			nw, werr := c.Write(msg[off:])
			off += nw
			if werr != nil {
				err = werr
				break
			}
		}
	}
	fired := disarm()
	if err == nil {
		return nil
	}
	if fired {
		t.Check()
	}
	return NetFailed{Reason: err.Error()}
}

func osUnixConnRecvFDs(t *rt.Task, c *osUnixConn, maxFDs int) (NetReceivedFDs, error) {
	if maxFDs < 0 || maxFDs > MaxControlFDs {
		return NetReceivedFDs{}, NetFailed{Reason: "invalid maxFDs"}
	}
	oob := make([]byte, syscall.CmsgSpace(max(maxFDs, 1)*4))
	var hdr [4]byte
	hdrOff := 0
	var files []*os.File
	closeFiles := func() {
		for _, f := range files {
			_ = f.Close()
		}
		files = nil
	}

	disarm := onStop(t, c.SetReadDeadline)
	for hdrOff < 4 {
		if hdrOff == 0 {
			n, oobn, flags, _, err := c.ReadMsgUnix(hdr[:], oob)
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
					disarm()
					closeFiles()
					return NetReceivedFDs{}, NetFailed{Reason: "received FDs exceeded maxFDs"}
				}
				if perr != nil {
					disarm()
					closeFiles()
					return NetReceivedFDs{}, NetFailed{Reason: perr.Error()}
				}
			}
			hdrOff += n
			if err != nil {
				if err == io.EOF && hdrOff == 4 {
					break
				}
				fired := disarm()
				closeFiles()
				if fired {
					t.Check()
				}
				return NetReceivedFDs{}, NetFailed{Reason: err.Error()}
			}
			continue
		}
		n, err := c.Read(hdr[hdrOff:])
		hdrOff += n
		if err != nil {
			if err == io.EOF && hdrOff == 4 {
				break
			}
			fired := disarm()
			closeFiles()
			if fired {
				t.Check()
			}
			return NetReceivedFDs{}, NetFailed{Reason: err.Error()}
		}
	}

	dataLen := int(binary.BigEndian.Uint32(hdr[:]))
	if dataLen > unixFrameMax {
		disarm()
		closeFiles()
		return NetReceivedFDs{}, NetFailed{Reason: "FD message frame too large"}
	}

	buf := make([]byte, dataLen)
	for pos := 0; pos < dataLen; {
		n, err := c.Read(buf[pos:])
		pos += n
		if err != nil {
			if err == io.EOF && pos == dataLen {
				break
			}
			fired := disarm()
			closeFiles()
			if fired {
				t.Check()
			}
			if err == io.EOF {
				return NetReceivedFDs{}, NetFailed{Reason: io.ErrUnexpectedEOF.Error()}
			}
			return NetReceivedFDs{}, NetFailed{Reason: err.Error()}
		}
	}
	disarm()

	outFDs := make([]*FD, len(files))
	for i, f := range files {
		outFDs[i] = &FD{file: f}
	}
	return NetReceivedFDs{Data: string(buf), FDs: outFDs}, nil
}
