package platform_test

import (
	"io"
	"net"
	"sync"
	"testing"
)

type linkState string

const (
	linkUp     linkState = "up"
	linkCut    linkState = "cut"    // Connections are closed at once.
	linkFrozen linkState = "frozen" // Connections stay open and carry nothing.
)

// tcpLink is a TCP connection to Redis or PostgreSQL that a test can disturb without
// touching the server other tests use.
type tcpLink struct {
	addr, target string

	mu    sync.Mutex
	state linkState
	conns []net.Conn
}

func newTCPLink(t *testing.T, target string) *tcpLink {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	link := &tcpLink{addr: listener.Addr().String(), target: target, state: linkUp}
	var running sync.WaitGroup
	running.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return // The test is over.
			}
			running.Go(func() { link.carry(conn) })
		}
	})
	t.Cleanup(func() {
		listener.Close()
		link.set(linkCut)
		running.Wait()
	})
	return link
}

// set changes the state of the link. Connections from before never work again.
func (l *tcpLink) set(state linkState) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.state = state
	if state == linkFrozen {
		return // carry drops what it reads from now on.
	}
	for _, conn := range l.conns {
		conn.Close()
	}
	l.conns = nil
}

// open keeps conn until the state changes, or closes it when the link is cut.
func (l *tcpLink) open(conn net.Conn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.state == linkCut {
		conn.Close()
		return
	}
	l.conns = append(l.conns, conn)
}

func (l *tcpLink) frozen() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state == linkFrozen
}

func (l *tcpLink) carry(client net.Conn) {
	defer client.Close()
	l.open(client)
	server, err := net.Dial("tcp", l.target)
	if err != nil {
		return
	}
	defer server.Close()
	l.open(server)
	var other sync.WaitGroup
	other.Go(func() {
		defer client.Close()
		_, _ = io.Copy(linkWriter{l, client}, server) // Either side may end it.
	})
	_, _ = io.Copy(linkWriter{l, server}, client)
	server.Close()
	other.Wait()
}

// linkWriter drops what it gets while the link is frozen.
type linkWriter struct {
	link *tcpLink
	net.Conn
}

func (w linkWriter) Write(p []byte) (int, error) {
	if w.link.frozen() {
		return len(p), nil
	}
	return w.Conn.Write(p)
}
