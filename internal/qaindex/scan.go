package qaindex

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// tokenKind is what a token of JavaScript is, as far as it matters here.
type tokenKind int

const (
	// start is the kind of the zero token, before the first one.
	start tokenKind = iota
	// word is an identifier or a keyword.
	word
	// text is a string or a template.
	text
	// mark is a single character of punctuation.
	mark
	// other is a number or a regular expression.
	other
)

type token struct {
	kind tokenKind
	// text is the value of a string without its quotes.
	text string
	line int
	// computed marks a template with a part that only running it could tell.
	computed bool
}

func (t token) is(kind tokenKind, text string) bool { return t.kind == kind && t.text == text }

// scanner splits JavaScript or TypeScript into tokens. It knows no grammar, so
// it never fails: at worst, code that it misunderstands hides some tokens.
type scanner struct {
	source   string
	at, line int
	tokens   []token
	// comments collects the text of all comments.
	comments strings.Builder
	// previous is the latest token, also one inside a template.
	previous token
	// templates are the templates around the current position. Tokens in their
	// expressions are left out.
	templates []*template
	// depth counts the open braces.
	depth int
}

// template is a template that an expression interrupts.
type template struct {
	value strings.Builder
	line  int
	// depth is that of the expression in it, or 0 before the first one.
	depth    int
	computed bool
}

// scan returns the tokens of source and the text of its comments.
func scan(source string) (tokens []token, comments string) {
	s := &scanner{source: source, line: 1}
	for s.at < len(s.source) {
		s.next()
	}
	return s.tokens, s.comments.String()
}

func (s *scanner) emit(t token) {
	s.previous = t
	if len(s.templates) == 0 {
		s.tokens = append(s.tokens, t)
	}
}

func (s *scanner) next() {
	rest := s.source[s.at:]
	r, size := utf8.DecodeRuneInString(rest)
	switch {
	case r == '\n':
		s.line++
		s.at++
	case unicode.IsSpace(r):
		s.at += size
	case strings.HasPrefix(rest, "//"):
		s.comment(rest, strings.IndexByte(rest, '\n'))
	case strings.HasPrefix(rest, "/*"):
		end := strings.Index(rest[2:], "*/")
		if end >= 0 {
			end += len("/**/")
		}
		s.comment(rest, end)
	case r == '\'' || r == '"':
		s.quoted(byte(r))
	case r == '`':
		s.at++
		s.templates = append(s.templates, &template{line: s.line})
		s.template()
	case r == '/' && s.regexpAllowed() && s.regexp(rest):
	case r == '_' || r == '$' || unicode.IsLetter(r):
		s.word(rest, word)
	case unicode.IsDigit(r):
		s.word(rest, other)
	default:
		s.punctuation(r, size)
	}
}

// word reads an identifier, a keyword or a number.
func (s *scanner) word(rest string, kind tokenKind) {
	end := strings.IndexFunc(rest, func(r rune) bool { return r != '_' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if end < 0 {
		end = len(rest)
	}
	s.at += end
	s.emit(token{kind: kind, text: rest[:end], line: s.line})
}

func (s *scanner) punctuation(r rune, size int) {
	s.at += size
	switch r {
	case '{':
		s.depth++
	case '}':
		s.depth--
		if n := len(s.templates); n > 0 && s.templates[n-1].depth == s.depth+1 {
			s.template()
			return
		}
	}
	s.emit(token{kind: mark, text: string(r), line: s.line})
}

// comment takes the first end bytes of rest, or all of it when end is
// negative.
func (s *scanner) comment(rest string, end int) {
	if end < 0 {
		end = len(rest)
	}
	s.comments.WriteString(rest[:end])
	s.comments.WriteByte('\n')
	s.line += strings.Count(rest[:end], "\n")
	s.at += end
}

// quoted reads a string. It never goes past its line, so that a stray quote
// does little harm.
func (s *scanner) quoted(quote byte) {
	line := s.line
	var value strings.Builder
	for s.at++; s.at < len(s.source) && s.source[s.at] != quote && s.source[s.at] != '\n'; {
		if s.source[s.at] == '\\' {
			s.escape(&value)
			continue
		}
		value.WriteByte(s.source[s.at])
		s.at++
	}
	if s.at < len(s.source) && s.source[s.at] == quote {
		s.at++
	}
	s.emit(token{kind: text, text: value.String(), line: line})
}

// template reads on in the innermost template, up to its end or to its next
// expression.
func (s *scanner) template() {
	t := s.templates[len(s.templates)-1]
	for s.at < len(s.source) && s.source[s.at] != '`' {
		switch c := s.source[s.at]; {
		case strings.HasPrefix(s.source[s.at:], "${"):
			s.at += len("${")
			s.depth++
			t.depth, t.computed = s.depth, true
			t.value.WriteString("…")
			s.previous = token{kind: mark, text: "{"}
			return
		case c == '\\':
			s.escape(&t.value)
		default:
			if c == '\n' {
				s.line++
			}
			t.value.WriteByte(c)
			s.at++
		}
	}
	s.at = min(s.at+1, len(s.source))
	s.templates = s.templates[:len(s.templates)-1]
	s.emit(token{kind: text, text: t.value.String(), line: t.line, computed: t.computed})
}

// escape reads an escape sequence, which starts with a backslash.
func (s *scanner) escape(value *strings.Builder) {
	s.at++
	if s.at >= len(s.source) {
		return
	}
	r, size := utf8.DecodeRuneInString(s.source[s.at:])
	s.at += size
	digits := ""
	switch r {
	case '\n':
		s.line++
		return
	case 'n', 'r', 't', 'v', 'f', 'b', '0':
		value.WriteByte(' ')
		return
	case 'x':
		digits = s.take(2)
	case 'u':
		digits = s.take(4)
		if strings.HasPrefix(digits, "{") {
			for next := "0"; next != "" && len(digits) < len("{10FFFF}") && !strings.HasSuffix(digits, "}"); digits += next {
				next = s.take(1)
			}
			digits = strings.Trim(digits, "{}")
		}
	default:
		value.WriteRune(r)
		return
	}
	code, err := strconv.ParseUint(digits, 16, 31)
	if err != nil {
		code = utf8.RuneError
	}
	value.WriteRune(rune(code)) // Writes U+FFFD for what is no character.
}

// take returns up to n characters that can be part of an escape sequence, and
// moves on.
func (s *scanner) take(n int) string {
	begin := s.at
	for s.at < min(begin+n, len(s.source)) && strings.IndexByte("0123456789abcdefABCDEF{}", s.source[s.at]) >= 0 {
		s.at++
	}
	return s.source[begin:max(s.at, begin)]
}

// beforeRegexp are keywords after which a slash starts a regular expression.
var beforeRegexp = []string{"return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do", "await", "yield"}

// regexpAllowed reports whether a slash starts a regular expression here. After
// a value it divides.
func (s *scanner) regexpAllowed() bool {
	switch s.previous.kind {
	case start:
		return true
	case word:
		return slices.Contains(beforeRegexp, s.previous.text)
	case mark:
		return !slices.Contains([]string{")", "]", "}"}, s.previous.text)
	default:
		return false
	}
}

// maxRegexp bounds how far the end of a regular expression is looked for.
const maxRegexp = 1000

// regexp reads a regular expression, or returns false when it has no end in
// its line.
func (s *scanner) regexp(rest string) bool {
	class := false
	for i := 1; i < min(len(rest), maxRegexp) && rest[i] != '\n'; i++ {
		switch rest[i] {
		case '\\':
			i++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				s.at += i + 1
				s.emit(token{kind: other, line: s.line})
				return true
			}
		}
	}
	return false
}

// pairs returns the index of the closing bracket by that of the opening one.
// A bracket without a counterpart is skipped.
func pairs(tokens []token) map[int]int {
	opener := map[string]string{")": "(", "]": "[", "}": "{"}
	closing := map[int]int{}
	var open []int
	for i, t := range tokens {
		if t.kind != mark {
			continue
		}
		switch t.text {
		case "(", "[", "{":
			open = append(open, i)
		case ")", "]", "}":
			if n := len(open); n > 0 && tokens[open[n-1]].text == opener[t.text] {
				closing[open[n-1]] = i
				open = open[:n-1]
			}
		}
	}
	return closing
}
