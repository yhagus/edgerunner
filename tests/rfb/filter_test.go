// Package rfb_test checks what the viewers of a live preview can send to its
// screen.
package rfb_test

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"edgerunner/internal/rfb"
)

const greeting = "RFB 003.008\n"

// Messages of a viewer, by the numbers in the RFB specification (rfbproto).
var (
	pixelFormat  = append([]byte{0, 0, 0, 0}, []byte{32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 0, 8, 16, 0, 0, 0}...)
	update       = []byte{3, 1, 0, 0, 0, 0, 5, 0, 2, 208}
	keyDown      = []byte{4, 1, 0, 0, 0, 0, 0, 'a'}
	click        = []byte{5, 1, 0, 100, 0, 50}
	cutText      = append([]byte{6, 0, 0, 0, 0, 0, 0, 5}, "paste"...)
	extendedCut  = append([]byte{6, 0, 0, 0, 0xff, 0xff, 0xff, 0xfc}, 1, 2, 3, 4)
	continuous   = []byte{150, 1, 0, 0, 0, 0, 5, 0, 2, 208}
	fence        = append([]byte{248, 0, 0, 0, 0, 0, 0, 1, 3}, "abc"...)
	shutDown     = []byte{250, 0, 1, 2}
	resize       = append([]byte{251, 0, 5, 0, 2, 208, 1, 0}, make([]byte, 16)...)
	qemuKey      = []byte{255, 0, 0, 1, 0, 0, 0, 'a', 0, 0, 0, 30}
	handshake    = append([]byte(greeting), 1, 1)
	notSharing   = append([]byte(greeting), 1, 0)
	fromTheMouse = [][]byte{keyDown, click}
	forbidden    = [][]byte{cutText, extendedCut, continuous, fence, shutDown, resize, qemuKey}
)

func encodings(numbers ...int32) []byte {
	message := binary.BigEndian.AppendUint16([]byte{2, 0}, uint16(len(numbers)))
	for _, n := range numbers {
		message = binary.BigEndian.AppendUint32(message, uint32(n))
	}
	return message
}

func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// pass sends data through f in pieces of the given size.
func pass(t *testing.T, f *rfb.Filter, data []byte, size int) []byte {
	t.Helper()
	var passed []byte
	for len(data) > 0 {
		n := min(size, len(data))
		out, err := f.Pass(data[:n])
		if err != nil {
			t.Fatalf("Pass: %v", err)
		}
		passed, data = append(passed, out...), data[n:]
	}
	return passed
}

func TestViewerOnlyWatches(t *testing.T) {
	t.Parallel()
	sent := join(notSharing, pixelFormat, encodings(7, -316, 1, -239, -224, -308, 0), update)
	sent = join(sent, join(fromTheMouse...), join(forbidden...), update)
	// The viewer always shares the screen, and does not learn of extensions
	// that would change the messages.
	want := join(handshake, pixelFormat, encodings(7, 1, -224, 0), update, update)
	for size := 1; size <= len(sent); size++ {
		if got := pass(t, &rfb.Filter{}, sent, size); !bytes.Equal(got, want) {
			t.Fatalf("in pieces of %d bytes: passed %v, want %v", size, got, want)
		}
	}
}

// The server answers each part of the handshake before the viewer goes on.
func TestHandshakePassesStepByStep(t *testing.T) {
	t.Parallel()
	f := &rfb.Filter{}
	for i, step := range []struct{ sent, want []byte }{{[]byte(greeting), []byte(greeting)}, {[]byte{1}, []byte{1}}, {[]byte{0}, []byte{1}}} {
		if got := pass(t, f, step.sent, 100); !bytes.Equal(got, step.want) {
			t.Fatalf("step %d: passed %v, want %v", i, got, step.want)
		}
	}
}

func TestControlIsDecidedForEveryMessage(t *testing.T) {
	t.Parallel()
	controls := false
	f := &rfb.Filter{Control: func() bool { return controls }}
	pass(t, f, handshake, 100)
	for _, controls = range []bool{true, false, true} {
		for i, message := range fromTheMouse {
			var want []byte
			if controls {
				want = message
			}
			if got := pass(t, f, message, 100); !bytes.Equal(got, want) {
				t.Errorf("message %d with control %t: passed %v", i, controls, got)
			}
		}
		if got := pass(t, f, join(forbidden...), 100); len(got) > 0 {
			t.Errorf("with control %t: passed %v", controls, got)
		}
	}
}

func TestViewerThatBreaksTheProtocolIsCutOff(t *testing.T) {
	t.Parallel()
	for name, sent := range map[string][]byte{
		"no greeting":            []byte("GET / HTTP/1.1\r\n"),
		"old version":            append([]byte("RFB 003.003\n"), 1),
		"authentication":         append([]byte(greeting), 2),
		"unknown message":        join(handshake, []byte{99}),
		"too many encodings":     join(handshake, []byte{2, 0, 0xff, 0xff}),
		"endless clipboard":      join(handshake, []byte{6, 0, 0, 0, 0x7f, 0xff, 0xff, 0xff}),
		"clipboard length -2^31": join(handshake, []byte{6, 0, 0, 0, 0x80, 0, 0, 0}),
		"unknown QEMU message":   join(handshake, []byte{255, 1}),
	} {
		f := &rfb.Filter{}
		if out, err := f.Pass(sent); err == nil {
			t.Errorf("%s: passed %v", name, out)
		}
		if out, err := f.Pass(update); err == nil {
			t.Errorf("%s: goes on with %v", name, out)
		}
	}
}

// FuzzFilter requires that nothing a viewer sends reaches the screen as
// input, however it is cut up.
func FuzzFilter(f *testing.F) {
	f.Add(join(handshake, encodings(7, -316), update, keyDown, click, cutText, update), 3)
	f.Add(join(handshake, extendedCut, fence, resize, qemuKey, pixelFormat), 1)
	f.Fuzz(func(t *testing.T, data []byte, size int) {
		filter, whole := &rfb.Filter{}, &rfb.Filter{}
		var passed []byte
		size = 1 + (size&0xff)%64
		for rest := data; len(rest) > 0; {
			n := min(size, len(rest))
			out, err := filter.Pass(rest[:n])
			passed, rest = append(passed, out...), rest[n:]
			if err != nil {
				break
			}
		}
		if at, _ := whole.Pass(data); !bytes.Equal(at, passed) {
			t.Fatalf("whole: %v, in pieces: %v", at, passed)
		}
		if len(passed) < len(handshake) {
			if !bytes.HasPrefix(handshake, passed) {
				t.Fatalf("passed %v", passed)
			}
			return
		}
		for rest := passed[len(handshake):]; len(rest) > 0; {
			length := map[byte]int{0: 20, 3: 10}[rest[0]]
			if rest[0] == 2 {
				length = 4 + 4*int(binary.BigEndian.Uint16(rest[2:]))
			}
			if length == 0 || length > len(rest) {
				t.Fatalf("passed %v", rest)
			}
			rest = rest[length:]
		}
	})
}

func key(symbol uint32, down bool) []byte {
	message := []byte{4, 0, 0, 0}
	if down {
		message[1] = 1
	}
	return binary.BigEndian.AppendUint32(message, symbol)
}

// Someone who loses control in the middle of a drag or with a key pressed must
// not leave that to the browser.
func TestReleaseLetsGoOfWhatIsHeld(t *testing.T) {
	t.Parallel()
	controls := true
	f := &rfb.Filter{Control: func() bool { return controls }}
	pass(t, f, handshake, 100)
	const shift = 0xffe1
	pass(t, f, join(key(shift, true), key('A', true), key('b', true), key('b', false), click, []byte{5, 5, 0, 101, 0, 51}), 7)
	controls = false
	if got, want := f.Release(), join(key('A', false), key(shift, false), []byte{5, 0, 0, 101, 0, 51}); !bytes.Equal(got, want) {
		t.Errorf("Release = %v, want %v", got, want)
	}
	if got := f.Release(); len(got) > 0 {
		t.Errorf("a second Release = %v", got)
	}
	if got := pass(t, f, join(key('A', false), []byte{5, 0, 0, 101, 0, 51}), 100); len(got) > 0 {
		t.Errorf("passed %v after the release", got)
	}
}

// Letting go is the one thing that needs no control, or a key pressed at the
// very moment of losing it would stay down.
func TestHeldInputCanBeLetGoWithoutControl(t *testing.T) {
	t.Parallel()
	controls := true
	f := &rfb.Filter{Control: func() bool { return controls }}
	pass(t, f, join(handshake, key('a', true), click), 100)
	controls = false
	up, buttonUp := key('a', false), []byte{5, 0, 0, 100, 0, 50}
	sent := join(key('a', true), key('b', false), []byte{5, 1, 0, 120, 0, 50}, up, buttonUp, up, buttonUp)
	if got, want := pass(t, f, sent, 100), join(up, buttonUp); !bytes.Equal(got, want) {
		t.Errorf("passed %v, want %v", got, want)
	}
}

func TestTypedTextsAreRemembered(t *testing.T) {
	t.Parallel()
	const backspace, enter, tab, control, shift = 0xff08, 0xff0d, 0xff09, 0xffe3, 0xffe1
	press := func(symbols ...uint32) (sent []byte) {
		for _, symbol := range symbols {
			sent = join(sent, key(symbol, true), key(symbol, false))
		}
		return sent
	}
	f := &rfb.Filter{Control: func() bool { return true }, RecordTyping: true}
	pass(t, f, join(handshake,
		press('a', 'n', 'a', '@', 'q', 'a'), press(tab),
		key(shift, true), press('S'), key(shift, false), press('3', 'c', 'x', backspace, 'r', 0x01000142 /* ł */, 0xe9 /* é */), press(enter),
		key(control, true), press('a', 'c'), key(control, false),
		press('4', '7'), click, press('1', '1')), 100)
	if got, want := f.Typed(), []string{"ana@qa", "S3crłé", "47", "11"}; !slices.Equal(got, want) {
		t.Errorf("Typed = %q, want %q", got, want)
	}
	if got := f.Typed(); len(got) > 0 {
		t.Errorf("Typed again = %q", got)
	}

	// Keys that only change the next one do not end a text, and a text that was
	// corrected counts as it became, besides what it was before.
	const altGr, option, numLock, left, home, end, del = 0xfe03, 0xff7e, 0xff7f, 0xff51, 0xff50, 0xff57, 0xffff
	const keypadDot = 0xffae
	for name, c := range map[string]struct {
		typed []byte
		want  []string
	}{
		"AltGr":        {join(press('p', 'a'), key(altGr, true), press('@'), key(altGr, false), press('w', 'o')), []string{"pa@wo"}},
		"Option":       {join(press('p', 'a'), key(option, true), press('@'), key(option, false), press('w', 'o')), []string{"pa@wo"}},
		"keypad":       {press('1', numLock, keypadDot, '5'), []string{"1.5"}},
		"arrows":       {press('p', 'w', left, 'a', 's', end, 'd'), []string{"pw", "pasw", "paswd"}},
		"deletion":     {press('x', 'p', 'a', home, del, end, 's'), []string{"xpa", "pa", "pas"}},
		"selection":    {join(press('o', 'l', 'd'), key(shift, true), press(home), key(shift, false), press('n', 'e', 'w')), []string{"old", "new"}},
		"select all":   {join(press('o', 'l', 'd'), key(control, true), press('a'), key(control, false), press('n', 'e', 'w')), []string{"old", "new"}},
		"before start": {press(left, 'a', backspace, backspace, 'b'), []string{"b"}},
	} {
		f := &rfb.Filter{Control: func() bool { return true }, RecordTyping: true}
		pass(t, f, join(handshake, c.typed), 100)
		if got := f.Typed(); !slices.Equal(got, c.want) {
			t.Errorf("%s: Typed = %q, want %q", name, got, c.want)
		}
	}

	// A text is known as soon as it is complete.
	f = &rfb.Filter{Control: func() bool { return true }, RecordTyping: true}
	pass(t, f, join(handshake, press('a', 'b', enter, 'c')), 100)
	if got, want := f.Completed(), []string{"ab"}; !slices.Equal(got, want) {
		t.Errorf("Completed = %q, want %q", got, want)
	}
	pass(t, f, press('d'), 100)
	if got, want := f.Typed(), []string{"cd"}; !slices.Equal(got, want) {
		t.Errorf("Typed after Completed = %q, want %q", got, want)
	}

	f = &rfb.Filter{Control: func() bool { return false }, RecordTyping: true}
	pass(t, f, join(handshake, press('s', 'e', 'c')), 100)
	if got := f.Typed(); len(got) > 0 {
		t.Errorf("Typed without control = %q", got)
	}
}

// noVNC sends the characters that X11 numbered before Unicode under those old
// numbers. These are the codes of noVNC 1.7.0 for each text.
func TestTypedTextsOfKeyboardsInOtherScripts(t *testing.T) {
	t.Parallel()
	for want, symbols := range map[string][]uint32{
		"Zażółć":                         {'Z', 'a', 0x1bf, 0xf3, 0x1b3, 0x1e6},
		"Příliš":                         {'P', 0x1f8, 0xed, 'l', 'i', 0x1b9},
		"ığŞ":                            {0x2b9, 0x2bb, 0x1aa},
		"Đặt":                            {0x1d0, 0x1001eb7, 't'},
		"œuf€":                           {0x13bd, 'u', 'f', 0x20ac},
		"Пароль-7":                       {0x6f0, 0x6c1, 0x6d2, 0x6cf, 0x6cc, 0x6d8, '-', '7'},
		"κωδικός":                        {0x7ea, 0x7f9, 0x7e4, 0x7e9, 0x7ea, 0x7b7, 0x7f3},
		"\u05e1\u05d9\u05e1\u05de\u05d4": {0xcf1, 0xce9, 0xcf1, 0xcee, 0xce4}, // Hebrew.
		"\u0643\u0644\u0645\u0629":       {0x5e3, 0x5e4, 0x5e5, 0x5c9},        // Arabic.
		"\u0e23\u0e2b\u0e31\u0e2a":       {0xdc3, 0xdcb, 0xdd1, 0xdca},        // Thai.
		"パスワード":                          {0x10030d1, 0x4bd, 0x4dc, 0x4b0, 0x10030c9},
	} {
		f := &rfb.Filter{Control: func() bool { return true }, RecordTyping: true}
		sent := handshake
		for _, symbol := range symbols {
			sent = join(sent, key(symbol, true), key(symbol, false))
		}
		pass(t, f, sent, 100)
		if got := f.Typed(); !slices.Equal(got, []string{want}) {
			t.Errorf("Typed = %q, want %q", got, want)
		}
	}
}
