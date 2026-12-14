//go:build !unix

package net

import (
	gonet "net"
	"os"

	"github.com/cevr/ergo/runtime/rt"
)

type osUnixListener struct{}

type osUnixConn struct{}

var errUnixUnsupported = NetUnsupported{Reason: "unix domain sockets and FD passing are not supported on this OS"}

func osCloseFile(f *os.File) {
	if f != nil {
		_ = f.Close()
	}
}

func osFileFd(f *os.File) int {
	if f == nil {
		return -1
	}
	return int(f.Fd())
}

func osDupFile(*os.File) (*os.File, error) {
	return nil, errUnixUnsupported
}

// The NetHost* calls off unix: ENOSYS's number (Linux's), as no socket
// system call is made.
const rawNoSys = 38

func rawSocket(int, int) (int, int)                       { return -1, rawNoSys }
func rawSetsockopt(int, int, int, int) int                { return rawNoSys }
func rawBind(int, string) int                             { return rawNoSys }
func rawListen(int, int) int                              { return rawNoSys }
func rawAccept(int) (int, int)                            { return -1, rawNoSys }
func rawConnect(int, string) int                          { return rawNoSys }
func rawRead(int, int) (string, int)                      { return "", rawNoSys }
func rawWrite(int, string) (int, int)                     { return 0, rawNoSys }
func rawClose(int) int                                    { return rawNoSys }
func rawSockname(int) (string, int)                       { return "", rawNoSys }
func rawPeername(int) (string, int)                       { return "", rawNoSys }
func rawSendFDs(int, string, string) (int, int)           { return 0, rawNoSys }
func rawRecvFDs(int, int, int) (string, string, int, int) { return "", "", 0, rawNoSys }
func rawDup(int) (int, int)                               { return -1, rawNoSys }
func rawKind(int) (int, int)                              { return 0, rawNoSys }
func rawOpenFile(string) (int, int, int)                  { return -1, rawNoSys, 0 }

func osAdoptFD(int) (*FD, error) {
	return nil, errUnixUnsupported
}

func osOpenFileFD(string) (*FD, error) {
	return nil, errUnixUnsupported
}

func osDupListenerFD(gonet.Listener) (*FD, error) {
	return nil, errUnixUnsupported
}

func osDupConnFD(gonet.Conn) (*FD, error) {
	return nil, errUnixUnsupported
}

func osDupUnixListenerFD(*osUnixListener) (*FD, error) {
	return nil, errUnixUnsupported
}

func osDupUnixConnFD(*osUnixConn) (*FD, error) {
	return nil, errUnixUnsupported
}

func osIntoListener(f *os.File) (*Listener, error) {
	osCloseFile(f)
	return nil, errUnixUnsupported
}

func osIntoUnixListener(f *os.File) (*UnixListener, error) {
	osCloseFile(f)
	return nil, errUnixUnsupported
}

func osIntoConn(f *os.File) (*Conn, error) {
	osCloseFile(f)
	return nil, errUnixUnsupported
}

func osIntoUnixConn(f *os.File) (*UnixConn, error) {
	osCloseFile(f)
	return nil, errUnixUnsupported
}

func osListenUnix(string) (*UnixListener, error) {
	return nil, errUnixUnsupported
}

func osDialUnix(*rt.Task, string) (*UnixConn, error) {
	return nil, errUnixUnsupported
}

func osUnixListenerAddr(*osUnixListener) string     { return "" }
func osUnixListenerSetUnlink(*osUnixListener, bool) {}
func osUnixListenerClose(*osUnixListener)           {}
func osUnixListenerAccept(*rt.Task, *osUnixListener) (*UnixConn, error) {
	return nil, errUnixUnsupported
}

func osUnixConnLocalAddr(*osUnixConn) string  { return "" }
func osUnixConnRemoteAddr(*osUnixConn) string { return "" }
func osUnixConnClose(*osUnixConn)             {}

func osUnixConnRead(*rt.Task, *osUnixConn, []byte) (string, error) {
	return "", errUnixUnsupported
}

func osUnixConnWrite(*rt.Task, *osUnixConn, string) error {
	return errUnixUnsupported
}

func osUnixConnSendFDs(*rt.Task, *osUnixConn, string, []*FD) error {
	return errUnixUnsupported
}

func osUnixConnRecvFDs(*rt.Task, *osUnixConn, int) (NetReceivedFDs, error) {
	return NetReceivedFDs{}, errUnixUnsupported
}
