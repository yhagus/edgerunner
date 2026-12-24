package support

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/rfb"
)

// Screen is what a VNC client sees at the other end of a connection.
type Screen struct {
	conn io.ReadWriteCloser

	mu      sync.Mutex
	picture *image.RGBA
	updates int
	// ended is closed after err is set.
	ended chan struct{}
	err   error
}

// WatchScreen connects a VNC client like noVNC to conn, which it closes when t
// ends.
func WatchScreen(t *testing.T, conn io.ReadWriteCloser) *Screen {
	t.Helper()
	s := &Screen{conn: conn, ended: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		defer close(s.ended)
		err := s.greet()
		ready <- err
		for err == nil {
			err = s.follow()
		}
		s.err = err
	}()
	t.Cleanup(func() {
		conn.Close()
		<-s.ended
	})
	select {
	case err := <-ready:
		if err != nil {
			t.Fatalf("connect to the screen: %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the screen does not answer")
	}
	return s
}

// greet does the handshake and asks for the first picture.
func (s *Screen) greet() error {
	if err := s.expect([]byte(rfb.Greeting)); err != nil {
		return err
	}
	if err := s.Send([]byte(rfb.Greeting)); err != nil {
		return err
	}
	if err := s.expect([]byte{1, 1}); err != nil {
		return err
	}
	if err := s.Send([]byte{1}); err != nil {
		return err
	}
	if err := s.expect([]byte{0, 0, 0, 0}); err != nil {
		return err
	}
	if err := s.Send([]byte{1}); err != nil {
		return err
	}
	hello, err := s.read(24)
	if err != nil {
		return err
	}
	width, height := int(binary.BigEndian.Uint16(hello)), int(binary.BigEndian.Uint16(hello[2:]))
	if _, err := s.read(int(binary.BigEndian.Uint32(hello[20:]))); err != nil {
		return err
	}
	s.picture = image.NewRGBA(image.Rect(0, 0, width, height))
	format := []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 0, 8, 16, 0, 0, 0}
	raw := []byte{2, 0, 0, 1, 0, 0, 0, 0}
	return s.Send(slices.Concat(format, raw, s.request(false)))
}

func (s *Screen) request(incremental bool) []byte {
	m := make([]byte, 10)
	m[0] = 3
	if incremental {
		m[1] = 1
	}
	size := s.picture.Bounds().Size()
	binary.BigEndian.PutUint16(m[6:], uint16(size.X))
	binary.BigEndian.PutUint16(m[8:], uint16(size.Y))
	return m
}

// follow reads one message and, after a picture, asks for the next.
func (s *Screen) follow() error {
	kind, err := s.read(1)
	if err != nil {
		return err
	}
	switch kind[0] {
	case 0:
	case 2: // The bell.
		return nil
	case 3:
		length, err := s.read(7)
		if err == nil {
			_, err = s.read(int(binary.BigEndian.Uint32(length[3:])))
		}
		return err
	default:
		return fmt.Errorf("unexpected message %d of the server", kind[0])
	}
	header, err := s.read(3)
	if err != nil {
		return err
	}
	for range binary.BigEndian.Uint16(header[1:]) {
		if err := s.rectangle(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.updates++
	s.mu.Unlock()
	return s.Send(s.request(true))
}

func (s *Screen) rectangle() error {
	header, err := s.read(12)
	if err != nil {
		return err
	}
	at := func(i int) int { return int(binary.BigEndian.Uint16(header[i:])) }
	area := image.Rect(at(0), at(2), at(0)+at(4), at(2)+at(6))
	if encoding := binary.BigEndian.Uint32(header[8:]); encoding != 0 || !area.In(s.picture.Bounds()) {
		return fmt.Errorf("unexpected rectangle %v in encoding %d", area, encoding)
	}
	pixels, err := s.read(4 * area.Dx() * area.Dy())
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range area.Dx() * area.Dy() {
		s.picture.SetRGBA(area.Min.X+i%area.Dx(), area.Min.Y+i/area.Dx(), color.RGBA{pixels[4*i], pixels[4*i+1], pixels[4*i+2], 255})
	}
	return nil
}

func (s *Screen) read(n int) ([]byte, error) {
	data := make([]byte, n)
	_, err := io.ReadFull(s.conn, data)
	return data, err
}

func (s *Screen) expect(want []byte) error {
	got, err := s.read(len(want))
	if err == nil && string(got) != string(want) {
		err = fmt.Errorf("the server said %q, want %q", got, want)
	}
	return err
}

// Send sends raw messages, such as a key event.
func (s *Screen) Send(message []byte) error {
	_, err := s.conn.Write(message)
	return err
}

// Picture returns what the screen shows now.
func (s *Screen) Picture() *image.RGBA {
	s.mu.Lock()
	defer s.mu.Unlock()
	picture := *s.picture
	picture.Pix = slices.Clone(picture.Pix)
	return &picture
}

// Updates counts the pictures so far.
func (s *Screen) Updates() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updates
}

// Await waits until the picture is as wanted and returns it.
func (s *Screen) Await(t *testing.T, what string, wanted func(*image.RGBA) bool) *image.RGBA {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		picture := s.Picture()
		if wanted(picture) {
			return picture
		}
		select {
		case <-s.ended:
			t.Fatalf("the screen ended before it showed %s: %v", what, s.err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the screen never showed %s", what)
		}
	}
}

// AwaitEnd waits until the connection ends and returns why; nil when the
// other end closed it in good order.
func (s *Screen) AwaitEnd(t *testing.T) error {
	t.Helper()
	select {
	case <-s.ended:
	case <-time.After(30 * time.Second):
		t.Fatal("the screen does not end")
	}
	if errors.Is(s.err, io.EOF) {
		return nil
	}
	return s.err
}

// Shows returns a condition for Await: the pixel has the color.
func Shows(x, y int, c color.RGBA) func(*image.RGBA) bool {
	return func(picture *image.RGBA) bool { return picture.RGBAAt(x, y) == c }
}
