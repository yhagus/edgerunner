package rfb

import (
	"encoding/binary"
	"maps"
	"slices"
)

// held is what a viewer presses at the moment.
type held struct {
	// keys are X11 keysyms.
	keys map[uint32]bool
	// buttons is a bit mask, and position the last one of the pointer as in
	// its message.
	buttons  byte
	position [4]byte
}

// keysym returns the key of a key event.
func keysym(event []byte) uint32 { return binary.BigEndian.Uint32(event[4:]) }

// lets reports whether event only lets go of something that is held.
func (h *held) lets(event []byte) bool {
	if event[0] == keyEvent {
		return event[1] == 0 && h.keys[keysym(event)]
	}
	return event[1] == 0 && h.buttons != 0
}

// follow keeps track of an event that passes.
func (f *Filter) follow(event []byte) {
	if event[0] == pointerEvent {
		if f.RecordTyping && event[1] != 0 && f.held.buttons == 0 {
			f.typing.finish() // Typing goes on somewhere else.
		}
		f.held.buttons, f.held.position = event[1], [4]byte(event[2:6])
		return
	}
	key := keysym(event)
	if event[1] == 0 {
		delete(f.held.keys, key)
		return
	}
	if f.RecordTyping && !f.held.shortcut() {
		f.typing.press(key)
	}
	if f.held.keys == nil {
		f.held.keys = map[uint32]bool{}
	}
	f.held.keys[key] = true
}

// Release returns the messages that let go of every key and button the viewer
// holds. Send them to the server when the viewer loses control or leaves.
func (f *Filter) Release() []byte {
	var out []byte
	for _, key := range slices.Sorted(maps.Keys(f.held.keys)) { // Characters before modifiers.
		out = binary.BigEndian.AppendUint32(append(out, keyEvent, 0, 0, 0), key)
	}
	if f.held.buttons != 0 {
		out = append(append(out, pointerEvent, 0), f.held.position[:]...)
	}
	f.held = held{}
	return out
}

// X11 keysyms that matter for what is typed.
const (
	keyBackspace = 0xff08
	// The keys from here to keyLastModifier but Shift and Caps Lock make a
	// shortcut of a character: Control, Meta, Alt, Super and Hyper.
	keyShiftLeft, keyShiftRight  = 0xffe1, 0xffe2
	keyControlLeft               = 0xffe3
	keyCapsLock, keyShiftLock    = 0xffe5, 0xffe6
	keyLastModifier              = 0xffee
	keyUnicode, keyUnicodeLimit  = 0x01000000, 0x0110ffff
	keyKeypad0, keyKeypad9       = 0xffb0, 0xffb9
	maxTypedTexts, maxTypedRunes = 1000, 1000
)

// shortcut reports whether a key turns characters into commands.
func (h *held) shortcut() bool {
	for key := range h.keys {
		if key >= keyControlLeft && key <= keyLastModifier && key != keyCapsLock && key != keyShiftLock {
			return true
		}
	}
	return false
}

// character returns what a key types, or 0.
func character(key uint32) rune {
	switch {
	case key >= ' ' && key <= '~', key >= 0xa0 && key <= 0xff: // Latin-1 is as it is.
		return rune(key)
	case key >= keyUnicode && key <= keyUnicodeLimit:
		return rune(key - keyUnicode)
	case key >= keyKeypad0 && key <= keyKeypad9:
		return rune(key-keyKeypad0) + '0'
	}
	return 0
}

// typing puts characters together to texts.
type typing struct {
	texts   []string
	current []rune
}

func (t *typing) press(key uint32) {
	switch char := character(key); {
	case char != 0:
		if len(t.current) < maxTypedRunes {
			t.current = append(t.current, char)
		}
	case key == keyBackspace:
		t.current = t.current[:max(len(t.current)-1, 0)]
	case key == keyShiftLeft, key == keyShiftRight, key == keyCapsLock, key == keyShiftLock:
	default: // Enter, Tab, an arrow.
		t.finish()
	}
}

func (t *typing) finish() {
	if len(t.current) > 0 && len(t.texts) < maxTypedTexts {
		t.texts = append(t.texts, string(t.current))
	}
	t.current = nil
}

// Typed returns the texts that the viewer typed since the last call, each as
// it was before Enter, Tab or a click. A person who takes over a browser types
// passwords into it. It cannot follow a cursor that moves within a text.
func (f *Filter) Typed() []string {
	f.typing.finish()
	texts := f.typing.texts
	f.typing.texts = nil
	return texts
}
