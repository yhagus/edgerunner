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
	if f.RecordTyping && !isModifier(key) {
		f.typing.press(key, f.held)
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
	keyBackspace, keyDelete, keyKeypadDelete = 0xff08, 0xffff, 0xff9f
	keyHome, keyKeypadHome                   = 0xff50, 0xff95
	keyLeft, keyKeypadLeft                   = 0xff51, 0xff96
	keyRight, keyKeypadRight                 = 0xff53, 0xff98
	keyEnd, keyKeypadEnd                     = 0xff57, 0xff9c
	// The keys from keyShiftLeft to keyLastModifier but Shift and Caps Lock make
	// a shortcut of a character: Control, Meta, Alt, Super and Hyper.
	keyShiftLeft, keyShiftRight = 0xffe1, 0xffe2
	keyControlLeft              = 0xffe3
	keyCapsLock, keyShiftLock   = 0xffe5, 0xffe6
	keyLastModifier             = 0xffee
	// These select another character of a key, like Shift does. Keyboards have
	// them as AltGr or Option.
	keyLevelShift, keyLastLevelShift  = 0xfe01, 0xfe13
	keyModeSwitch, keyNumLock         = 0xff7e, 0xff7f
	keyUnicode, keyUnicodeLimit       = 0x01000000, 0x0110ffff
	keyKeypadMultiply, keyKeypadEqual = 0xffaa, 0xffbd
	// keypadOffset leads from a character to its key on the keypad.
	keypadOffset                 = 0xff80
	maxTypedTexts, maxTypedRunes = 1000, 1000
)

// isModifier reports whether a key does nothing by itself.
func isModifier(key uint32) bool {
	return key >= keyShiftLeft && key <= keyLastModifier || key >= keyLevelShift && key <= keyLastLevelShift || key == keyModeSwitch || key == keyNumLock
}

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
	case key >= keyKeypadMultiply && key <= keyKeypadEqual:
		return rune(key - keypadOffset)
	}
	return legacyCharacters[key]
}

// typing puts characters together to texts.
type typing struct {
	texts []string
	// current is the text that is being typed, and cursor where in it.
	current []rune
	cursor  int
}

func (t *typing) press(key uint32, held held) {
	if held.shortcut() { // It may replace the text, or leave it.
		t.finish()
		return
	}
	switch char := character(key); {
	case char != 0:
		if len(t.current) < maxTypedRunes {
			t.current = slices.Insert(t.current, t.cursor, char)
			t.cursor++
		}
	case key == keyBackspace:
		if t.cursor > 0 {
			t.cursor--
			t.current = slices.Delete(t.current, t.cursor, t.cursor+1)
		}
	case key == keyDelete, key == keyKeypadDelete:
		if t.cursor < len(t.current) {
			t.current = slices.Delete(t.current, t.cursor, t.cursor+1)
		}
	case held.keys[keyShiftLeft] || held.keys[keyShiftRight]: // It selects what the next key replaces.
		t.finish()
	case key == keyLeft, key == keyKeypadLeft:
		t.move(t.cursor - 1)
	case key == keyRight, key == keyKeypadRight:
		t.move(t.cursor + 1)
	case key == keyHome, key == keyKeypadHome:
		t.move(0)
	case key == keyEnd, key == keyKeypadEnd:
		t.move(len(t.current))
	default: // Enter, Tab, another arrow.
		t.finish()
	}
}

// move puts the cursor elsewhere in the text, whose present form counts too:
// the page may have used it.
func (t *typing) move(cursor int) {
	t.keep()
	t.cursor = min(max(cursor, 0), len(t.current))
}

// keep notes the text as it is.
func (t *typing) keep() {
	text := string(t.current)
	if text != "" && len(t.texts) < maxTypedTexts && (len(t.texts) == 0 || t.texts[len(t.texts)-1] != text) {
		t.texts = append(t.texts, text)
	}
}

func (t *typing) finish() {
	t.keep()
	t.current, t.cursor = nil, 0
}

// Typed returns the texts that the viewer typed since the last call of it or of
// Completed, each as it was before Enter, Tab or a click, and as it was before
// each correction with the arrow keys. A person who takes over a browser types
// passwords into it. It cannot follow a cursor that the pointer moves within a
// text.
func (f *Filter) Typed() []string {
	f.typing.finish()
	return f.Completed()
}

// Completed is Typed without the text that the viewer is still typing.
func (f *Filter) Completed() []string {
	texts := f.typing.texts
	f.typing.texts = nil
	return texts
}
