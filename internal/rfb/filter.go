// Package rfb understands as much of the Remote Framebuffer protocol, which
// VNC speaks, as it takes to let several people watch a screen of which at
// most one has the controls.
package rfb

import (
	"encoding/binary"
	"errors"
	"slices"
)

// Greeting is what both sides start with in the only version that a Filter
// admits. RFC 6143 describes the protocol.
const Greeting = "RFB 003.008\n"

// Messages of a viewer. The last four are extensions.
const (
	setPixelFormat           = 0
	setEncodings             = 2
	framebufferUpdateRequest = 3
	keyEvent                 = 4
	pointerEvent             = 5
	clientCutText            = 6
	enableContinuousUpdates  = 150
	clientFence              = 248
	xvp                      = 250
	setDesktopSize           = 251
	qemu                     = 255
)

const (
	// securityNone needs no password: whoever gets to a Filter is known.
	securityNone = 1
	// maxEncodings is far above what viewers offer.
	maxEncodings = 256
	// maxCutText is the largest clipboard that is skipped rather than refused.
	maxCutText = 1 << 20
)

// ErrProtocol ends the connection of a viewer who sends something else than
// the messages of a VNC client.
var ErrProtocol = errors.New("not a message of a VNC viewer")

// encodings are what a viewer may ask for. Others would change the messages
// that follow, such as larger pointer events, or show the pointer of the
// screen where the viewer's own is.
var encodings = []int32{
	0, 1, 2, 5, 6, 7, 16, // Raw, CopyRect, RRE, Hextile, zlib, Tight, ZRLE
	-223, -224, // DesktopSize, LastRect
	-260, // TightPNG
}

// allowed reports whether a viewer may ask for encoding. The ranges are the
// levels of JPEG quality and of compression.
func allowed(encoding int32) bool {
	return slices.Contains(encodings, encoding) || encoding >= -32 && encoding <= -23 || encoding >= -256 && encoding <= -247
}

// Filter decides what the VNC server gets of the messages of one viewer. The
// zero value lets the viewer watch and nothing else. It is not safe for
// concurrent use.
type Filter struct {
	// Control reports whether the keyboard and the pointer of the viewer count
	// right now. It is asked for every single event, so taking control away
	// works at once. Nil stands for never. Letting go of a key or button that
	// the viewer holds is always possible.
	Control func() bool
	// RecordTyping makes Typed work.
	RecordTyping bool

	held   held
	typing typing

	// greeted counts the parts of the handshake that are done.
	greeted int
	// pending is the start of a message whose rest has not arrived.
	pending []byte
	// skip is how much of a dropped message has not arrived.
	skip int
	err  error
}

// Pass takes the next bytes from the viewer, cut anywhere, and returns what
// goes on to the server. After an error, which comes with what the viewer
// sent before it, the connection must end.
func (f *Filter) Pass(data []byte) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.pending = append(f.pending, data...)
	var passed []byte
	for {
		n := min(f.skip, len(f.pending))
		f.pending, f.skip = f.pending[n:], f.skip-n
		message, size, err := f.next()
		if err != nil {
			f.err, f.pending = err, nil
			return passed, err
		}
		if size == 0 {
			f.pending = slices.Clone(f.pending) // Let go of what is done.
			return passed, nil
		}
		passed = append(passed, message...)
		f.skip = max(size-len(f.pending), 0)
		f.pending = f.pending[min(size, len(f.pending)):]
	}
}

// next looks at the message that pending starts with. It returns its size, or
// 0 when more must arrive first, and what to pass on of it. The size of a
// dropped message can be more than has arrived.
func (f *Filter) next() (message []byte, size int, err error) {
	if len(f.pending) == 0 {
		return nil, 0, nil
	}
	if f.greeted < handshakeParts {
		return f.handshake()
	}
	size, err = f.size()
	if err != nil || size == 0 {
		return nil, 0, err
	}
	pass := false
	switch f.pending[0] {
	case setPixelFormat, setEncodings, framebufferUpdateRequest:
		pass = true
	case keyEvent, pointerEvent:
		if len(f.pending) < size { // Decide when all of it is there.
			return nil, 0, nil
		}
		pass = f.held.lets(f.pending[:size]) || f.Control != nil && f.Control()
		if pass {
			f.follow(f.pending[:size])
		}
	}
	if !pass {
		return nil, size, nil
	}
	if len(f.pending) < size {
		return nil, 0, nil
	}
	if message = f.pending[:size]; message[0] == setEncodings {
		message = withoutExtensions(message)
	}
	return message, size, nil
}

// handshakeParts are the greeting, the choice of the security type and the
// first message, which says whether others may stay connected. The server
// answers each of them before the viewer sends the next.
const handshakeParts = 3

func (f *Filter) handshake() (message []byte, size int, err error) {
	switch f.greeted {
	case 0:
		if start := min(len(f.pending), len(Greeting)); string(f.pending[:start]) != Greeting[:start] {
			return nil, 0, ErrProtocol
		} else if start < len(Greeting) {
			return nil, 0, nil
		}
		message = []byte(Greeting)
	case 1:
		if f.pending[0] != securityNone {
			return nil, 0, ErrProtocol
		}
		message = []byte{securityNone}
	default:
		message = []byte{1} // The others always may.
	}
	f.greeted++
	return message, len(message), nil
}

// size returns the size of the message that pending starts with, or 0 when it
// is not known yet.
func (f *Filter) size() (int, error) {
	fixed := map[byte]int{setPixelFormat: 20, framebufferUpdateRequest: 10, keyEvent: 8, pointerEvent: 6,
		enableContinuousUpdates: 10, xvp: 4}
	kind := f.pending[0]
	if size := fixed[kind]; size > 0 {
		return size, nil
	}
	// The others say how long they are after this many bytes.
	header := map[byte]int{setEncodings: 4, clientCutText: 8, clientFence: 9, setDesktopSize: 8, qemu: 2}[kind]
	if header == 0 {
		return 0, ErrProtocol
	}
	if len(f.pending) < header {
		return 0, nil
	}
	switch kind {
	case setEncodings:
		if n := int(binary.BigEndian.Uint16(f.pending[2:])); n <= maxEncodings {
			return header + 4*n, nil
		}
	case clientCutText:
		n := int64(int32(binary.BigEndian.Uint32(f.pending[4:])))
		if n = max(n, -n); n <= maxCutText { // Negative for the extended clipboard.
			return header + int(n), nil
		}
	case clientFence:
		return header + int(f.pending[8]), nil
	case setDesktopSize:
		return header + 16*int(f.pending[6]), nil
	case qemu:
		if f.pending[1] == 0 { // The extended key event.
			return 12, nil
		}
	}
	return 0, ErrProtocol
}

// withoutExtensions returns a setEncodings message with the allowed ones.
func withoutExtensions(message []byte) []byte {
	out := []byte{setEncodings, 0, 0, 0}
	for encoding := range slices.Chunk(message[4:], 4) {
		if allowed(int32(binary.BigEndian.Uint32(encoding))) {
			out = append(out, encoding...)
		}
	}
	binary.BigEndian.PutUint16(out[2:], uint16((len(out)-4)/4))
	return out
}
