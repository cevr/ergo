package http

import (
	"io"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cevr/ergo/runtime/rt"
)

// TestHTTPHandlerRunsOnTheConnection: std http Serve runs a request's task
// on the net/http goroutine that read the request, with no goroutine
// between the connection and its handler (GX4). The handler reads its own
// stack: the connection's serve loop is below it. Each request of a few
// over one keep-alive connection checks it.
//
// Mutant it kills (testdata/mutants.json): gx4-member-on-own-goroutine
// (rt.RunIn runs the member on a goroutine of its own and waits for it,
// which no other test sees: the exits and the stops are the same).
func TestHTTPHandlerRunsOnTheConnection(t *testing.T) {
	l, _ := startHTTP(t, func(_ *rt.Task, _ *Exchange, _, _, _ string, _, _ []HTTPField, _ string, _ bool, _ string) HTTPResponse {
		buf := make([]byte, 64<<10)
		stack := string(buf[:runtime.Stack(buf, false)])
		reader := "net/http.(*conn).serve"
		if *engineFlag {
			reader = "(*httpServer).serveConn"
		}
		if !strings.Contains(stack, reader) {
			return HTTPResponse{Status: 500, Body: stack}
		}
		return HTTPResponse{Status: 200}
	})
	client := httpClient(t)
	for range 3 {
		resp := httpRequest(t, client, "GET", "http://"+l.Addr()+"/", "")
		if body := httpText(t, resp); resp.StatusCode != 200 {
			t.Fatalf("the handler runs off the connection's goroutine:\n%s", body)
		}
	}
}

// TestHTTPReadDeadlineIsNoDisconnect: only a peer that left stops a
// request (GX4). A read deadline's error names no leave: net/http ends a
// pending read after every request by moving its deadline into the past,
// and the request in flight runs on; a read at the peer that closed does
// stop it, then and for the request that runs next on the connection.
//
// A concrete test, and no case of TestHTTPServerMatchesModel: the model's
// connections are sockets that the peer watcher reads, with no deadline
// at all, and the deadline only Serve's net/http path sets is wall-clock,
// worth no test wait. Here the test moves the deadline into the past and
// the read meets it at once: no sleep, no bound.
//
// Mutant it kills (testdata/mutants.json): gx4-deadline-is-disconnect
// (isTimeout answers false always, so the deadline read is taken for the
// peer's leave, and the request in flight is stopped).
func TestHTTPReadDeadlineIsNoDisconnect(t *testing.T) {
	srv, peer := net.Pipe()
	defer peer.Close()
	c := (&httpServer{}).newConn(srv)
	scope := rt.NewScope(rt.Root(t.Name()))
	var buf [8]byte
	// inFlight starts the request task and registers it as callHandler
	// does. A stop reaches the task only at an interruption point, so it
	// reports the request's stop after its release.
	inFlight := func() (release chan struct{}, stopped chan bool) {
		release, stopped = make(chan struct{}), make(chan bool, 1)
		h := rt.Go(&scope, "request", func(ct *rt.Task) (struct{}, error) {
			<-release
			stopped <- ct.StopRequested()
			return struct{}{}, nil
		})
		c.running(h.Task())
		return release, stopped
	}
	// The deadline net/http sets to end a read it no longer wants.
	if err := c.SetReadDeadline(aLongTimeAgo); err != nil {
		t.Fatal(err)
	}
	release, stopped := inFlight()
	if n, err := c.Read(buf[:]); n != 0 || err == nil {
		t.Fatalf("the deadline read: %d bytes, %v", n, err)
	}
	close(release)
	if <-stopped {
		t.Fatalf("the read deadline stopped the request in flight")
	}
	// The peer really leaving: the connection is gone, and the request
	// that runs next stops at once.
	if err := c.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	peer.Close()
	if n, err := c.Read(buf[:]); n != 0 || err != io.EOF {
		t.Fatalf("the read at the closed peer: %d bytes, %v", n, err)
	}
	release, stopped = inFlight()
	close(release)
	if !<-stopped {
		t.Fatalf("the peer's leave did not stop the next request")
	}
}
