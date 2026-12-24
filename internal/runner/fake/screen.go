package fake

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"edgerunner/internal/rfb"
	"edgerunner/internal/runner/protocol"
)

// screenTimeout is how long a viewer waits for a screen.
const screenTimeout = 10 * time.Second

// screen is a picture that any number of viewers watch over RFB.
type screen struct {
	// gone is done when the run ends.
	gone context.Context
	mu   sync.Mutex
	// visible is set by the first paint.
	visible bool
	picture *image.RGBA
	// changed is closed and replaced with every change.
	changed chan struct{}
}

// startScreen gives the runner a screen until stop.
func (d *daemon) startScreen(script []Step) (stop func(), err error) {
	gone, leave := context.WithCancel(context.Background())
	s := &screen{gone: gone, picture: image.NewRGBA(image.Rect(0, 0, ScreenWidth, ScreenHeight)), changed: make(chan struct{})}
	if !slices.ContainsFunc(script, func(step Step) bool { return step.Screen != nil }) {
		if err := s.paint(Screen{Color: "#808080"}); err != nil {
			leave()
			return nil, err
		}
	}
	d.setScreen(s)
	return func() {
		d.setScreen(nil)
		leave()
	}, nil
}

func (d *daemon) setScreen(s *screen) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.screen = s
}

func (d *daemon) currentScreen() *screen {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.screen
}

// paint does a Screen step.
func (d *daemon) paint(step Screen) error {
	s := d.currentScreen()
	if s == nil {
		return errors.New("a screen step in a run without a screen")
	}
	return s.paint(step)
}

func (s *screen) paint(step Screen) error {
	var c color.RGBA
	if _, err := fmt.Sscanf(step.Color, "#%02x%02x%02x", &c.R, &c.G, &c.B); err != nil {
		return fmt.Errorf("color %q is not #rrggbb", step.Color)
	}
	c.A = 255
	s.mu.Lock()
	defer s.mu.Unlock()
	area := s.picture.Bounds()
	if step.Width > 0 && step.Height > 0 {
		area = image.Rect(step.X, step.Y, step.X+step.Width, step.Y+step.Height)
	}
	draw.Draw(s.picture, area, image.NewUniform(c), image.Point{}, draw.Src)
	s.visible = true
	close(s.changed)
	s.changed = make(chan struct{})
	return nil
}

// look returns the picture, nil before the first paint, and a channel that is
// closed when it changes.
func (s *screen) look() ([]byte, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.visible {
		return nil, s.changed
	}
	return slices.Clone(s.picture.Pix), s.changed
}

// Display implements protocol.RunnerServiceServer.
func (d *daemon) Display(stream protocol.RunnerService_DisplayServer) error {
	ctx := stream.Context()
	deadline := time.After(screenTimeout)
	var s *screen
	for {
		if s = d.currentScreen(); s != nil {
			if picture, _ := s.look(); picture != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			return status.Error(codes.Unavailable, "no screen")
		case <-time.After(signalInterval):
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.gone, cancel)()
	in, viewer := io.Pipe()
	defer in.Close()
	go func() { // It ends with the stream, right after this function.
		// Like the real daemon, it lets go of what a viewer leaves pressed.
		input := &rfb.Filter{Control: func() bool { return true }}
		for {
			chunk, err := stream.Recv()
			if err != nil {
				_, _ = viewer.Write(input.Release())
				viewer.CloseWithError(err)
				return
			}
			passed, err := input.Pass(chunk.GetData())
			if err != nil {
				viewer.CloseWithError(err)
				return
			}
			if _, err := viewer.Write(passed); err != nil {
				return
			}
		}
	}()
	defer context.AfterFunc(s.gone, func() { in.Close() })()
	send := func(data []byte) error {
		for part := range slices.Chunk(data, protocol.MaxChunk) {
			if err := stream.Send(&protocol.DisplayChunk{Data: part}); err != nil {
				return err
			}
		}
		return nil
	}
	if err := s.serve(ctx, bufio.NewReader(in), send, d.recordInput); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

func (d *daemon) recordInput(input Input) error {
	input.RunnerID = d.spec.ID
	return writeJSON(filepath.Join(d.launcher.Dir, inputDir), d.launcher.nextName(), input)
}

// request is what a viewer waits for.
type request struct {
	// all asks for the picture even if it did not change.
	all bool
	// red, green and blue are the positions of the colors in a pixel.
	red, green, blue uint8
}

// serve is a VNC server that knows 32-bit colors and the Raw encoding.
func (s *screen) serve(ctx context.Context, in io.Reader, send func([]byte) error, input func(Input) error) error {
	if err := send([]byte(rfb.Greeting)); err != nil {
		return err
	}
	if _, err := io.ReadFull(in, make([]byte, len(rfb.Greeting))); err != nil {
		return err
	}
	if err := send([]byte{1, 1}); err != nil { // One security type: none.
		return err
	}
	if _, err := io.ReadFull(in, make([]byte, 1)); err != nil {
		return err
	}
	if err := send([]byte{0, 0, 0, 0}); err != nil { // That is fine.
		return err
	}
	if _, err := io.ReadFull(in, make([]byte, 1)); err != nil {
		return err
	}
	const name = "fake"
	hello := binary.BigEndian.AppendUint16(nil, ScreenWidth)
	hello = binary.BigEndian.AppendUint16(hello, ScreenHeight)
	hello = append(hello, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 0, 8, 16, 0, 0, 0, 0, 0, 0, byte(len(name)))
	if err := send(append(hello, name...)); err != nil {
		return err
	}
	requests := make(chan request, 1)
	painting := make(chan error, 1)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { painting <- s.answer(ctx, requests, send) }()
	err := listen(in, requests, input)
	cancel()
	return errors.Join(err, <-painting)
}

// answer sends the picture for each request, at once or when it changes.
func (s *screen) answer(ctx context.Context, requests <-chan request, send func([]byte) error) error {
	var sent []byte
	for {
		var wanted request
		select {
		case <-ctx.Done():
			return nil
		case wanted = <-requests:
		}
		picture, changed := s.look()
		for !wanted.all && slices.Equal(picture, sent) {
			select {
			case <-ctx.Done():
				return nil
			case wanted = <-requests:
			case <-changed:
			}
			picture, changed = s.look()
		}
		update := []byte{0, 0, 0, 1, 0, 0, 0, 0}
		update = binary.BigEndian.AppendUint16(update, ScreenWidth)
		update = binary.BigEndian.AppendUint16(update, ScreenHeight)
		update = append(update, 0, 0, 0, 0)
		for pixel := range slices.Chunk(picture, 4) {
			value := uint32(pixel[0])<<wanted.red | uint32(pixel[1])<<wanted.green | uint32(pixel[2])<<wanted.blue
			update = binary.LittleEndian.AppendUint32(update, value)
		}
		if err := send(update); err != nil {
			return err
		}
		sent = picture
	}
}

// listen reads the messages of a viewer until it leaves.
func listen(in io.Reader, requests chan request, input func(Input) error) error {
	format := request{red: 0, green: 8, blue: 16}
	read := func(n int) ([]byte, error) {
		data := make([]byte, n)
		_, err := io.ReadFull(in, data)
		return data, err
	}
	for {
		kind, err := read(1)
		if err != nil {
			return nil // The viewer left.
		}
		size, known := map[byte]int{0: 19, 2: 3, 3: 9, 4: 7, 5: 5}[kind[0]]
		if !known {
			return fmt.Errorf("unexpected message %d of a viewer", kind[0])
		}
		m, err := read(size)
		if err != nil {
			return nil
		}
		switch kind[0] {
		case 0:
			if m[3] != 32 || m[5] != 0 {
				return errors.New("the fake screen only has little-endian pixels of 32 bits")
			}
			format.red, format.green, format.blue = m[13], m[14], m[15]
		case 2:
			if _, err := read(4 * int(binary.BigEndian.Uint16(m[1:]))); err != nil {
				return nil
			}
		case 3:
			format.all = m[0] == 0
			select {
			case waiting := <-requests: // The new request replaces it.
				format.all = format.all || waiting.all
			default:
			}
			requests <- format
		case 4:
			err = input(Input{Key: binary.BigEndian.Uint32(m[3:]), Down: m[0] == 1})
		case 5:
			err = input(Input{Buttons: int(m[0]), X: int(binary.BigEndian.Uint16(m[1:])), Y: int(binary.BigEndian.Uint16(m[3:]))})
		}
		if err != nil {
			return err
		}
	}
}
