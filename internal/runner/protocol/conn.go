package protocol

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Client calls the daemon at the other end of a connection.
type Client struct {
	RunnerServiceClient
	grpc *grpc.ClientConn
	conn *trackedConn
}

// Dial starts a client on conn, the control plane's end of the connection.
// The caller closes the client, which closes conn.
func Dial(conn net.Conn) (*Client, error) {
	tracked := newTrackedConn(conn)
	var dialed atomic.Bool
	cc, err := grpc.NewClient("passthrough:///runner",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			if dialed.Swap(true) {
				return nil, net.ErrClosed
			}
			return tracked, nil
		}),
		grpc.WithIdleTimeout(0), // It would close the only connection there is.
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(MaxMessage), grpc.MaxCallSendMsgSize(MaxMessage)),
	)
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	cc.Connect()
	return &Client{RunnerServiceClient: NewRunnerServiceClient(cc), grpc: cc, conn: tracked}, nil
}

// Closed is closed when the connection ended, from either side.
func (c *Client) Closed() <-chan struct{} { return c.conn.closed }

// Close ends the connection and all calls on it.
func (c *Client) Close() error {
	return errors.Join(c.grpc.Close(), c.conn.Close())
}

// Serve answers calls on conn, the daemon's end of the connection, until it
// closes or ctx ends. Then it cancels the calls, waits for their handlers and
// closes conn.
func Serve(ctx context.Context, conn net.Conn, daemon RunnerServiceServer) error {
	tracked := newTrackedConn(conn)
	server := grpc.NewServer(grpc.WaitForHandlers(true), grpc.MaxRecvMsgSize(MaxMessage), grpc.MaxSendMsgSize(MaxMessage))
	RegisterRunnerServiceServer(server, daemon)
	stop := context.AfterFunc(ctx, func() { tracked.Close() })
	defer stop()
	defer server.Stop()
	err := server.Serve(&singleListener{conn: tracked})
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

// NewConn makes a connection of two streams, such as the standard input and
// output of a process. The streams have no deadlines, so those of the
// connection do nothing: bound calls with a context.
func NewConn(r io.Reader, w io.Writer, closeStreams func() error) net.Conn {
	return &streamConn{Reader: r, Writer: w, closeStreams: closeStreams}
}

type streamConn struct {
	io.Reader
	io.Writer
	closeStreams func() error
}

func (c *streamConn) Close() error                     { return c.closeStreams() }
func (c *streamConn) LocalAddr() net.Addr              { return streamAddr{} }
func (c *streamConn) RemoteAddr() net.Addr             { return streamAddr{} }
func (c *streamConn) SetDeadline(time.Time) error      { return nil }
func (c *streamConn) SetReadDeadline(time.Time) error  { return nil }
func (c *streamConn) SetWriteDeadline(time.Time) error { return nil }

type streamAddr struct{}

func (streamAddr) Network() string { return "stdio" }
func (streamAddr) String() string  { return "stdio" }

// trackedConn reports its end, which gRPC would otherwise hide behind
// attempts to connect again.
type trackedConn struct {
	net.Conn
	// end closes closed, and close the connection, both at most once.
	end    func()
	close  func() error
	closed chan struct{}
}

func newTrackedConn(conn net.Conn) *trackedConn {
	closed := make(chan struct{})
	return &trackedConn{Conn: conn, closed: closed,
		end: sync.OnceFunc(func() { close(closed) }), close: sync.OnceValue(conn.Close)}
}

func (c *trackedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if err != nil {
		c.end()
	}
	return n, err
}

func (c *trackedConn) Close() error {
	c.end()
	return c.close()
}

// singleListener accepts the one connection there is, and ends with it.
type singleListener struct {
	conn     *trackedConn
	accepted bool
}

func (l *singleListener) Accept() (net.Conn, error) {
	if !l.accepted {
		l.accepted = true
		return l.conn, nil
	}
	<-l.conn.closed
	return nil, net.ErrClosed
}

func (l *singleListener) Close() error   { return l.conn.Close() }
func (l *singleListener) Addr() net.Addr { return l.conn.LocalAddr() }
