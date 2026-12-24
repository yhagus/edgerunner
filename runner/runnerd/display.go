//go:build linux

package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"edgerunner/internal/rfb"
	"edgerunner/internal/runner/protocol"
)

const (
	// screenTimeout is how long a viewer waits for the screen of a run that is
	// just starting.
	screenTimeout = 30 * time.Second
	// maxUnsent is how much a viewer may lag behind. It has room for two whole
	// pictures without compression, and a VNC client asks for a picture only
	// after it got the one before.
	maxUnsent = 8 << 20
	// windowTimeout is how long viewers wait for the window of a browser. After
	// that they see an empty screen: a test may do without a page, or open it late.
	windowTimeout = 20 * time.Second
)

// Display implements protocol.RunnerServiceServer.
//
// The VNC server serves everybody in turn and waits for a viewer who does not
// read. So this always reads, and keeps what the viewer has yet to take.
func (d *daemon) Display(stream protocol.RunnerService_DisplayServer) error {
	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()
	if err := d.awaitVisible(ctx); err != nil {
		return err
	}
	conn, err := dialScreen(ctx)
	if err != nil {
		return err
	}
	screen := &viewer{Conn: conn, input: rfb.Filter{Control: func() bool { return true }}}
	defer screen.Close()
	defer context.AfterFunc(ctx, func() { screen.Close() })()
	go func() { // It ends with the stream, right after this function.
		defer cancel()
		for {
			chunk, err := stream.Recv()
			if err != nil {
				return
			}
			if _, err := screen.Write(chunk.GetData()); err != nil {
				return
			}
		}
	}()
	pending := newBacklog()
	go func() { // It ends when screen is closed.
		err := pending.fill(screen)
		// At once, although the viewer has yet to take what is there: from here
		// on the VNC server would wait.
		screen.Close()
		pending.end(err)
	}()
	for {
		data, err := pending.take()
		if err != nil {
			if errors.Is(err, errTooSlow) {
				return status.Error(codes.ResourceExhausted, "the viewer is too slow")
			}
			return nil // The screen or the viewer is gone.
		}
		for part := range slices.Chunk(data, protocol.MaxChunk) {
			if err := stream.Send(&protocol.DisplayChunk{Data: part}); err != nil {
				return err
			}
		}
	}
}

// viewer is a connection to the VNC server that leaves nothing pressed when it
// ends, however that happens. The control plane has decided whose input comes
// here.
type viewer struct {
	net.Conn
	mu     sync.Mutex
	input  rfb.Filter
	closed bool
}

func (v *viewer) Write(data []byte) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return 0, net.ErrClosed
	}
	passed, refused := v.input.Pass(data)
	_ = v.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := v.Conn.Write(passed); err != nil {
		return 0, err
	}
	return len(data), refused
}

func (v *viewer) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return nil
	}
	v.closed = true
	_ = v.SetWriteDeadline(time.Now().Add(writeTimeout))
	_, _ = v.Conn.Write(v.input.Release()) // Otherwise the screen is gone.
	return v.Conn.Close()
}

// awaitVisible waits until viewers may see the screen of the live run.
func (d *daemon) awaitVisible(ctx context.Context) error {
	deadline := time.After(screenTimeout)
	for {
		if t := d.takeover.Load(); t != nil {
			select {
			case <-t.visible:
				return nil
			case <-t.closed.Done():
				return status.Error(codes.Unavailable, "the run has ended")
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			return status.Error(codes.Unavailable, "there is no live run")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// awaitWindow waits until something covers the black screen, or for
// windowTimeout.
func awaitWindow(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, windowTimeout)
	defer cancel()
	for ctx.Err() == nil {
		if screen, err := dialScreen(ctx); err == nil {
			hangUp := context.AfterFunc(ctx, func() { screen.Close() })
			err = watchForWindow(screen)
			hangUp()
			screen.Close()
			if err == nil {
				return
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// watchForWindow is a VNC client that looks at a piece of the bars that every
// window has, in the corner where the browser opens it.
func watchForWindow(screen io.ReadWriter) error {
	const x, y, width, height = 200, 20, 64, 32
	// No password, others may connect, then the size, the format and the name.
	hello := make([]byte, len(rfb.Greeting)+2+4+24)
	if _, err := screen.Write(append([]byte(rfb.Greeting), 1, 1)); err != nil {
		return err
	}
	if _, err := io.ReadFull(screen, hello); err != nil {
		return err
	}
	if _, err := io.CopyN(io.Discard, screen, int64(binary.BigEndian.Uint32(hello[len(hello)-4:]))); err != nil {
		return err
	}
	// Red, green, blue and an unused byte for each pixel, without compression.
	format := []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 0, 8, 16, 0, 0, 0}
	if _, err := screen.Write(append(format, 2, 0, 0, 1, 0, 0, 0, 0)); err != nil {
		return err
	}
	for {
		if _, err := screen.Write([]byte{3, 0, 0, x, 0, y, 0, width, 0, height}); err != nil {
			return err
		}
		pixels, err := readPicture(screen)
		if err != nil {
			return err
		}
		for pixel := range slices.Chunk(pixels, 4) {
			if pixel[0]|pixel[1]|pixel[2] != 0 {
				return nil
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// readPicture returns the pixels of the next picture that a VNC server sends.
func readPicture(screen io.Reader) ([]byte, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(screen, header); err != nil {
		return nil, err
	}
	if header[0] != 0 {
		return nil, fmt.Errorf("unexpected message %d of the VNC server", header[0])
	}
	var pixels []byte
	for range binary.BigEndian.Uint16(header[2:]) {
		area := make([]byte, 12)
		if _, err := io.ReadFull(screen, area); err != nil {
			return nil, err
		}
		size := 4 * int(binary.BigEndian.Uint16(area[4:])) * int(binary.BigEndian.Uint16(area[6:]))
		if size > 4*screenWidth*screenHeight {
			return nil, errors.New("a picture larger than the screen")
		}
		part := make([]byte, size)
		if _, err := io.ReadFull(screen, part); err != nil {
			return nil, err
		}
		pixels = append(pixels, part...)
	}
	return pixels, nil
}

// dialScreen connects to the VNC server and waits for it if need be.
func dialScreen(ctx context.Context) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, screenTimeout)
	defer cancel()
	var dialer net.Dialer
	for {
		conn, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", vncPort))
		if err == nil {
			return conn, nil
		}
		select {
		case <-ctx.Done():
			return nil, status.Error(codes.Unavailable, "there is no screen")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// parkPointer moves the pointer, which starts in the middle of the screen, to
// the corner. Playwright does not use it, so it would only be in the way until
// somebody takes over the browser.
func parkPointer(ctx context.Context) {
	screen, err := dialScreen(ctx)
	if err != nil {
		return // The viewers find out.
	}
	defer screen.Close()
	_ = screen.SetDeadline(time.Now().Add(screenTimeout)) // It is a new connection.
	hello := append([]byte(rfb.Greeting), 1, 1)           // No password, and others may connect.
	move := binary.BigEndian.AppendUint16(append(hello, 5, 0), screenWidth-1)
	if _, err := screen.Write(binary.BigEndian.AppendUint16(move, screenHeight-1)); err != nil {
		return
	}
	_ = screen.(*net.TCPConn).CloseWrite() // The server hangs up once it did all this.
	_, _ = io.Copy(io.Discard, screen)
}

// errTooSlow ends the connection of a viewer with more than maxUnsent to read.
var errTooSlow = errors.New("too much unsent")

// backlog is a queue of bytes between one writer and one reader.
type backlog struct {
	mu     sync.Mutex
	arrive *sync.Cond
	data   []byte
	err    error
}

func newBacklog() *backlog {
	b := &backlog{}
	b.arrive = sync.NewCond(&b.mu)
	return b
}

// fill adds what it reads from r until that fails or the queue is full.
func (b *backlog) fill(r io.Reader) error {
	buffer := make([]byte, protocol.MaxChunk)
	for {
		n, err := r.Read(buffer)
		b.mu.Lock()
		b.data = append(b.data, buffer[:n]...)
		full := len(b.data) > maxUnsent
		b.mu.Unlock()
		b.arrive.Signal()
		if err != nil {
			return err
		}
		if full {
			return errTooSlow
		}
	}
}

// end makes take fail with err once the queue is empty, or at once when the
// queue is full.
func (b *backlog) end(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.err = err
	b.arrive.Signal()
}

// take waits for the next bytes and returns all there are.
func (b *backlog) take() ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.data) == 0 && b.err == nil {
		b.arrive.Wait()
	}
	if len(b.data) == 0 || errors.Is(b.err, errTooSlow) {
		return nil, b.err
	}
	data := b.data
	b.data = nil
	return data, nil
}
