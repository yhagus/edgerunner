package runner

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// maxLine is the longest line of output that is read. A line holds at most
// one tool call or tool result.
const maxLine = 8 << 20

// lines cuts a stream into lines and drops those over maxLine.
type lines struct {
	// line gets each line without its line feed. It must not keep the slice.
	line func([]byte)
	// dropped counts the lines that were too long.
	dropped int

	partial []byte
	// skipping is set in the rest of a line that is too long.
	skipping bool
}

func (l *lines) write(data []byte) {
	for len(data) > 0 {
		part, rest, complete := bytes.Cut(data, []byte("\n"))
		data = rest
		if !l.skipping && len(l.partial)+len(part) > maxLine {
			l.skipping, l.partial = true, nil
			l.dropped++
		}
		if !l.skipping {
			l.partial = append(l.partial, part...)
		}
		if complete {
			l.end()
		}
	}
}

// end finishes the last line, which may lack its line feed.
func (l *lines) end() {
	if len(l.partial) > 0 {
		l.line(l.partial)
	}
	l.partial, l.skipping = l.partial[:0], false
}

// clean makes a text from a runner safe to store and pass on: valid UTF-8 of
// at most limit bytes, without NUL, which PostgreSQL refuses. It reports
// whether it cut the text.
func clean(text string, limit int) (string, bool) {
	cut := len(text) > limit
	if cut {
		text = text[:limit]
		// Drop the start of a character that was cut off.
		for i := 1; i < utf8.UTFMax && i <= len(text); i++ {
			if c := text[len(text)-i]; utf8.RuneStart(c) {
				if !utf8.FullRuneInString(text[len(text)-i:]) {
					text = text[:len(text)-i]
				}
				break
			}
		}
	}
	return strings.ReplaceAll(strings.ToValidUTF8(text, "\uFFFD"), "\x00", ""), cut
}

// tail keeps the end of a stream.
type tail struct{ data []byte }

// maxTail is how much of a stream a tail keeps.
const maxTail = 4 << 10

func (t *tail) write(data []byte) {
	t.data = append(t.data, data[max(0, len(data)-maxTail):]...)
	t.data = t.data[max(0, len(t.data)-maxTail):]
}

func (t *tail) String() string {
	text, _ := clean(strings.TrimSpace(string(t.data)), maxTail*utf8.UTFMax)
	return text
}
