// Package redact removes known secrets from the text and the files that
// tests produce, whatever common encoding they are in.
//
// It protects against accidents: a test that types a password leaves it in
// titles, logs, reports and traces. It cannot stop a test that hides a secret
// on purpose, for example by reversing it, and it does not look into
// pictures, videos or compressed formats other than ZIP.
package redact

import (
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// Mark takes the place of a secret.
	Mark = "[REDACTED]"
	// MinLength is the length in bytes from which a secret is redacted.
	// Shorter ones cannot be told from ordinary text.
	MinLength = 4
	// minBase64 is the shortest piece of Base64 to look for. Shorter ones
	// appear by chance in every picture that is embedded in a text.
	minBase64 = 6
	// minCut is how much of a secret at the end of a cut text counts as its
	// start, in characters.
	minCut = 4
)

// Redactor hides a set of secrets. It is safe for concurrent use.
type Redactor struct {
	// starts lists the patterns that a match can begin with at each byte.
	starts [256][]pattern
	empty  bool
}

// pattern is a text to find, by character.
type pattern []rune

// New returns a Redactor for values. It also finds each line of a value with
// several lines, because logs are read by line. Values shorter than MinLength
// are ignored.
func New(values ...string) *Redactor {
	r := &Redactor{empty: true}
	known := map[string]bool{}
	for _, value := range values {
		for _, form := range append(strings.Split(value, "\n"), value) {
			r.addForm(known, form)
			r.addForm(known, strings.TrimSpace(form))
			if name := unsafeInName.ReplaceAllString(form, "-"); len(strings.ReplaceAll(name, "-", "")) >= MinLength {
				r.addForm(known, name)
			}
		}
	}
	return r
}

// unsafeInName is what Playwright replaces by a dash where it names a folder
// after the title of a test.
var unsafeInName = regexp.MustCompile(`[\x00-,./:-@\[-\x60{-\x7f]+`)

// addForm adds a text with its Base64 and hexadecimal encodings. The matcher
// takes care of the encodings that work character by character.
func (r *Redactor) addForm(known map[string]bool, form string) {
	if len(form) < MinLength || known[form] {
		return
	}
	known[form] = true
	r.add(form)
	encoded := hex.EncodeToString([]byte(form))
	r.add(encoded)
	r.add(strings.ToUpper(encoded))
	for _, encoding := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		// What precedes the secret shifts its encoding by 0, 8 or 16 bits.
		for shift := range 3 {
			encoded := encoding.EncodeToString([]byte(strings.Repeat("\x00", shift) + form))
			// The first and last character can also depend on what is around.
			first, last := (shift*8+5)/6, (shift+len(form))*8/6
			if last-first >= minBase64 {
				r.add(encoded[first:last])
			}
		}
	}
}

func (r *Redactor) add(text string) {
	r.empty = false
	p := pattern(text)
	starts := map[byte]bool{'%': true, '\\': true, '&': true, text[0]: true}
	if p[0] == ' ' {
		starts['+'] = true
	}
	for b := range starts {
		r.starts[b] = append(r.starts[b], p)
	}
}

// String returns text without the secrets.
func (r *Redactor) String(text string) string { return r.redact(text, false, false) }

// CutString returns text, whose end was cut off, without the secrets. It
// also hides the start of a secret at the end.
func (r *Redactor) CutString(text string) string { return r.redact(text, true, false) }

// redact replaces the secrets in text. With escapes set, text is the inside
// of a JSON string, whose escapes stay whole.
func (r *Redactor) redact(text string, cut, escapes bool) string {
	if r.empty {
		return text
	}
	var out strings.Builder
	copied := 0
	for i := 0; i < len(text); {
		end := r.match(text, i, cut)
		switch {
		case end > i:
			out.WriteString(text[copied:i])
			out.WriteString(Mark)
			i, copied = end, end
		case escapes && text[i] == '\\' && i+1 < len(text) && text[i+1] == 'u':
			i += 6
		case escapes && text[i] == '\\':
			i += 2
		default:
			i++
		}
	}
	if copied == 0 {
		return text
	}
	out.WriteString(text[copied:])
	return out.String()
}

// match returns the end of the longest secret at text[i:], or 0.
func (r *Redactor) match(text string, i int, cut bool) int {
	longest := 0
	for _, p := range r.starts[text[i]] {
		longest = max(longest, p.match(text, i, cut))
	}
	return longest
}

// match returns the end of p at text[i:], or 0. Each character may be encoded
// in its own way, and colour codes may be in between. With cut set, the end of
// the text also ends a match that has begun.
func (p pattern) match(text string, i int, cut bool) int {
	// Some texts can be read in two ways: %25 is an encoded percent sign or
	// three characters. ends holds where each way of reading got to.
	var buffer, spare [8]int
	ends, next := append(buffer[:0], i), spare[:0]
	for n, char := range p {
		next = next[:0]
		for _, at := range ends {
			if n > 0 {
				at = skipColours(text, at)
			}
			if at >= len(text) {
				if cut && n >= minCut {
					return len(text)
				}
				continue
			}
			next = appendCharacter(next, text, at, char)
		}
		if len(next) == 0 {
			return 0
		}
		ends, next = next, ends
	}
	longest := 0
	for _, end := range ends {
		longest = max(longest, end)
	}
	return longest
}

// appendCharacter appends the possible ends of char at text[at:] to ends.
func appendCharacter(ends []int, text string, at int, char rune) []int {
	add := func(end int) {
		for _, known := range ends {
			if known == end {
				return
			}
		}
		ends = append(ends, end)
	}
	if size := literal(text[at:], char); size > 0 {
		add(at + size)
	}
	switch text[at] {
	case '+':
		if char == ' ' {
			add(at + 1)
		}
	case '%':
		if char == '%' {
			for end := at + 1; strings.HasPrefix(text[end:], "25"); {
				end += 2
				add(end)
			}
			break
		}
		if size := percent(text[at:], char); size > 0 {
			add(at + size)
		}
		if char == ' ' { // A plus sign that was encoded again.
			if size := percent(text[at:], '+'); size > 0 {
				add(at + size)
			}
		}
	case '&':
		if size := entity(text[at:], char); size > 0 {
			add(at + size)
		}
	case '\\':
		// Every level of quoting doubles the backslashes.
		run := at
		for run < len(text) && text[run] == '\\' {
			run++
		}
		if char == '\\' {
			add(run)
		}
		if size := escape(text[run:], char); size > 0 {
			add(run + size)
		}
	}
	return ends
}

func literal(text string, char rune) int {
	if char < utf8.RuneSelf {
		if text[0] == byte(char) {
			return 1
		}
		return 0
	}
	if found, size := utf8.DecodeRuneInString(text); found == char && size > 1 {
		return size
	}
	return 0
}

// percent matches the bytes of char, which is not a percent sign, as in a URL,
// encoded once or repeatedly.
func percent(text string, char rune) int {
	var encoded [utf8.UTFMax]byte
	at := 0
	for _, b := range encoded[:utf8.EncodeRune(encoded[:], char)] {
		if at >= len(text) || text[at] != '%' {
			return 0
		}
		at++
		for strings.HasPrefix(text[at:], "25") {
			at += 2
		}
		if value, ok := hexadecimal(text[at:], 2); !ok || value != rune(b) {
			return 0
		}
		at += 2
	}
	return at
}

// shortEscapes are the characters that a letter stands for.
var shortEscapes = map[byte]rune{'n': '\n', 'r': '\r', 't': '\t', 'b': '\b', 'f': '\f', 'v': '\v', '0': 0}

// escape matches what follows the backslashes of an escaped char in JSON or
// JavaScript.
func escape(text string, char rune) int {
	if text == "" {
		return 0
	}
	if meant, ok := shortEscapes[text[0]]; ok && meant == char {
		return 1
	}
	switch {
	case text[0] == 'x':
		if value, ok := hexadecimal(text[1:], 2); ok && value == char {
			return 3
		}
	case text[0] == 'u':
		value, ok := hexadecimal(text[1:], 4)
		if !ok {
			return 0
		}
		if value == char {
			return 5
		}
		// A character outside the first plane takes two escapes.
		rest := text[5:]
		second := strings.TrimLeft(rest, `\`)
		if char > 0xFFFF && len(second) < len(rest) && strings.HasPrefix(second, "u") {
			low, ok := hexadecimal(second[1:], 4)
			if ok && value == 0xD800+(char-0x10000)>>10 && low == 0xDC00+(char-0x10000)&0x3FF {
				return len(text) - len(second) + 5
			}
		}
	case strings.IndexByte(`"'/`+"`", text[0]) >= 0 && rune(text[0]) == char:
		return 1
	}
	return 0
}

var entities = map[string]rune{"amp": '&', "lt": '<', "gt": '>', "quot": '"', "apos": '\'', "nbsp": '\u00a0'}

// maxEntity is the longest entity to consider.
const maxEntity = 12

// entity matches char as written in HTML.
func entity(text string, char rune) int {
	name, _, ok := strings.Cut(text[1:min(len(text), maxEntity)], ";")
	if !ok || name == "" {
		return 0
	}
	size := len(name) + 2
	if meant, ok := entities[name]; ok {
		if meant == char {
			return size
		}
		return 0
	}
	digits, ok := strings.CutPrefix(name, "#")
	if !ok || digits == "" {
		return 0
	}
	value := rune(0)
	if digits[0] == 'x' || digits[0] == 'X' {
		if value, ok = hexadecimal(digits[1:], len(digits)-1); !ok {
			return 0
		}
	} else {
		for _, digit := range digits {
			if digit < '0' || digit > '9' {
				return 0
			}
			value = value*10 + digit - '0'
		}
	}
	if value == char {
		return size
	}
	return 0
}

// hexadecimal reads a number of exactly size digits.
func hexadecimal(text string, size int) (rune, bool) {
	if size == 0 || len(text) < size {
		return 0, false
	}
	value := rune(0)
	for _, c := range []byte(text[:size]) {
		switch {
		case c >= '0' && c <= '9':
			value = value<<4 | rune(c-'0')
		case c|0x20 >= 'a' && c|0x20 <= 'f':
			value = value<<4 | rune(c|0x20-'a'+10)
		default:
			return 0, false
		}
	}
	return value, true
}

// colourStarts begin a colour code, also inside JSON and JavaScript strings.
var colourStarts = []string{"\x1b[", `\u001b[`, `\x1b[`}

// skipColours returns the position after the colour codes at text[at:].
// Failed assertions colour the part of a value that differs.
func skipColours(text string, at int) int {
	for at < len(text) && (text[at] == '\x1b' || text[at] == '\\') {
		code := ""
		for _, start := range colourStarts {
			if rest, ok := strings.CutPrefix(text[at:], start); ok {
				code = rest
			}
		}
		parameters := strings.TrimLeft(code, "0123456789;")
		if !strings.HasPrefix(parameters, "m") {
			return at
		}
		at = len(text) - len(parameters) + 1
	}
	return at
}
