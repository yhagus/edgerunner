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
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

const (
	// Mark takes the place of a secret.
	Mark = "[REDACTED]"
	// MinLength is the length in bytes from which a secret is redacted. It is
	// low enough for a PIN.
	MinLength = 4
	// MinWordLength is that of a secret made of letters only. A shorter one is
	// a word such as "test", "admin" or "true": replacing it everywhere would
	// garble the text, and tell the reader which word it is.
	MinWordLength = 6
	// minEncoded is the shortest piece of Base64 or hexadecimal text to look
	// for. Shorter ones appear by chance in every picture that is embedded in a
	// text.
	minEncoded = 6
	// minCut is how much of a secret at the end of a cut text counts as its
	// start, in characters.
	minCut = 4
)

// Redactor hides a set of secrets. It is safe for concurrent use. The zero
// value hides nothing.
type Redactor struct {
	// starts is nil without secrets, and replaced as a whole. short has those
	// that only a Strict hides, in the same way.
	starts, short atomic.Pointer[starts]
	// extending guards known, the forms that starts and short have.
	extending sync.Mutex
	known     map[string]bool
}

// starts lists patterns by the byte that a match can begin with.
type starts [256][]pattern

// pattern is a text to find, by character.
type pattern []rune

// New returns a Redactor for values. It also finds each line of a value with
// several lines, because logs are read by line. Values that are too short for
// MinLength or MinWordLength are hidden by Strict alone.
func New(values ...string) *Redactor {
	r := &Redactor{}
	r.Extend(values...)
	return r
}

// Extend adds values to what r hides from now on. See New for them.
func (r *Redactor) Extend(values ...string) { r.extend(values, true) }

// ExtendTokens is Extend for values among which many are no secrets, such as
// the cookies of a browser: "en" or "1" are settings. Strict ignores the short
// ones as well.
func (r *Redactor) ExtendTokens(values ...string) { r.extend(values, false) }

func (r *Redactor) extend(values []string, strict bool) {
	r.extending.Lock()
	defer r.extending.Unlock()
	if r.known == nil {
		r.known = map[string]bool{}
	}
	long, short := builderFor(&r.starts, r.known), builderFor(&r.short, r.known)
	for _, value := range values {
		// A line such as "}" is no secret.
		line := !strings.Contains(strings.TrimSpace(value), "\n")
		for _, form := range append(strings.Split(value, "\n"), value) {
			for _, form := range []string{form, strings.TrimSpace(form), nameForm(form)} {
				switch {
				case longEnough(form):
					long.addForm(form)
				case strict && line && strings.TrimSpace(form) != "":
					short.addForm(form)
				}
			}
		}
	}
	long.store(&r.starts)
	short.store(&r.short)
}

// nameForm returns how Playwright writes text in the name of a folder, or
// nothing when little would be left of it.
func nameForm(text string) string {
	name := unsafeInName.ReplaceAllString(text, "-")
	if !longEnough(strings.Trim(name, "-")) {
		return ""
	}
	return name
}

// builder makes the patterns of a Redactor. It appends to lists that others
// read, which only see the elements that they know of.
type builder struct {
	known   map[string]bool
	starts  starts
	changed bool
}

func builderFor(current *atomic.Pointer[starts], known map[string]bool) *builder {
	b := &builder{known: known}
	if starts := current.Load(); starts != nil {
		b.starts = *starts
	}
	return b
}

func (b *builder) store(to *atomic.Pointer[starts]) {
	if b.changed {
		to.Store(&b.starts)
	}
}

// unsafeInName is what Playwright replaces by a dash where it names a folder
// after the title of a test.
var unsafeInName = regexp.MustCompile(`[\x00-,./:-@\[-\x60{-\x7f]+`)

func longEnough(secret string) bool {
	word := !strings.ContainsFunc(secret, func(r rune) bool { return !unicode.IsLetter(r) })
	return len(secret) >= MinWordLength || !word && len(secret) >= MinLength
}

// addForm adds a text with its Base64 and hexadecimal encodings. The matcher
// takes care of the encodings that work character by character.
func (b *builder) addForm(form string) {
	if b.known[form] {
		return
	}
	b.known[form], b.changed = true, true
	b.add(form)
	if encoded := hex.EncodeToString([]byte(form)); len(encoded) >= minEncoded {
		b.add(encoded)
		b.add(strings.ToUpper(encoded))
	}
	for _, encoding := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		// What precedes the secret shifts its encoding by 0, 8 or 16 bits.
		for shift := range 3 {
			encoded := encoding.EncodeToString([]byte(strings.Repeat("\x00", shift) + form))
			// The first and last character can also depend on what is around.
			first, last := (shift*8+5)/6, (shift+len(form))*8/6
			if last-first >= minEncoded {
				b.add(encoded[first:last])
			}
		}
	}
}

func (b *builder) add(text string) {
	p := pattern(text)
	firsts := map[byte]bool{'%': true, '\\': true, '&': true, text[0]: true}
	if p[0] == ' ' {
		firsts['+'] = true
	}
	for first := range firsts {
		b.starts[first] = append(b.starts[first], p)
	}
}

// String returns text without the secrets.
func (r *Redactor) String(text string) string {
	safe, _ := r.redact(text, whole)
	return safe
}

// Strict hides the secrets of a Redactor whatever their length, also those that
// it learns later. It is for texts that a model reads: other words may lose a
// part, but no secret is too short to matter.
type Strict struct{ r *Redactor }

// Strict returns the strict form of r.
func (r *Redactor) Strict() Strict { return Strict{r} }

// String returns text without the secrets.
func (s Strict) String(text string) string { return s.redact(text, whole) }

// CutString is String for a text whose end was cut off. It also hides the start
// of a secret at the end, even a single character.
func (s Strict) CutString(text string) string { return s.redact(text, cutAnywhere) }

func (s Strict) redact(text string, at ending) string {
	safe, _ := redact(text, at, s.r.starts.Load(), s.r.short.Load())
	return safe
}

// CutString returns text, whose end was cut off, without the secrets. It
// also hides the start of a secret at the end.
func (r *Redactor) CutString(text string) string {
	safe, _ := r.redact(text, cut)
	return safe
}

// Split redacts the start of a text that goes on. It returns the part that is
// safe to show, and a rest that could be the beginning of a secret, to put in
// front of the next piece. At the end of the text, String redacts the rest.
func (r *Redactor) Split(text string) (safe, rest string) { return r.redact(text, goesOn) }

// ending says what the end of a text means.
type ending int

const (
	whole ending = iota
	// cut means that the rest is missing. Little of a secret can be left.
	cut
	// cutAnywhere is cut where nothing of one may be left.
	cutAnywhere
	// goesOn means that the rest is yet to come.
	goesOn
	// inString is the whole inside of a JSON string, whose escapes must not be
	// torn apart.
	inString
)

// redact replaces the secrets in text. rest is what could be the beginning of
// one when the text goes on.
func (r *Redactor) redact(text string, at ending) (safe, rest string) {
	return redact(text, at, r.starts.Load())
}

// redact looks for the patterns of all sets, of which some may be nil.
func redact(text string, at ending, sets ...*starts) (safe, rest string) {
	if !slices.ContainsFunc(sets, func(s *starts) bool { return s != nil }) {
		return text, ""
	}
	var out strings.Builder
	copied := 0
	for i := 0; i < len(text); {
		if strings.HasPrefix(text[i:], Mark) { // It was hidden before.
			i += len(Mark)
			continue
		}
		end, open := 0, false
		for _, s := range sets {
			if s != nil {
				last, unfinished := s.match(text, i, at)
				end, open = max(end, last), open || unfinished
			}
		}
		if open && at == goesOn {
			out.WriteString(text[copied:i])
			return out.String(), text[i:]
		}
		if open {
			end = len(text)
		}
		switch {
		case end > i:
			out.WriteString(text[copied:i])
			out.WriteString(Mark)
			i, copied = end, end
		case at == inString && text[i] == '\\' && i+1 < len(text) && text[i+1] == 'u':
			i += 6
		case at == inString && text[i] == '\\':
			i += 2
		default:
			i++
		}
	}
	if copied == 0 {
		return text, ""
	}
	out.WriteString(text[copied:])
	return out.String(), ""
}

// match returns the end of the longest secret at text[i:], or 0. open tells
// that the text ends within what may be a secret.
func (s *starts) match(text string, i int, at ending) (longest int, open bool) {
	for _, p := range s[text[i]] {
		end, unfinished := p.match(text, i, at)
		longest, open = max(longest, end), open || unfinished
	}
	return longest, open
}

// maxEncoded is the most bytes that one encoded character usually takes.
const maxEncoded = 12

// match returns the end of p at text[i:], or 0. Each character may be encoded
// in its own way, and colour codes may be in between.
func (p pattern) match(text string, i int, end ending) (longest int, open bool) {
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
				open = open || end == goesOn || end == cut && n >= minCut || end == cutAnywhere && n > 0
				continue
			}
			// An encoded character may lack its end.
			if end == goesOn && len(text)-at < maxEncoded && strings.IndexByte("%\\&\x1b", text[at]) >= 0 {
				open = true
			}
			next = appendCharacter(next, text, at, char)
		}
		if len(next) == 0 {
			return 0, open
		}
		ends, next = next, ends
	}
	for _, at := range ends {
		longest = max(longest, at)
	}
	return longest, open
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
