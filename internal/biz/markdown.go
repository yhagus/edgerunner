package biz

import (
	"regexp"
	"strings"
)

// The functions below put untrusted text into Markdown for issue trackers that
// follow GitHub Flavored Markdown. The text went through cleanText, so it has
// no line breaks other than line feeds.

// markdownSpecial escapes what is markup in the middle of a line: code, bold,
// links, images, HTML, entities, tables and formulas. "://" would make a link
// without brackets.
var markdownSpecial = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", `*`, `\*`, `_`, `\_`, `~`, `\~`, `[`, `\[`, `]`, `\]`, `<`, `\<`, `>`, `\>`, `&`, `\&`, `|`, `\|`, `$`, `\$`,
	`://`, `\://`,
)

var (
	// markdownHost is another start of a link without brackets.
	markdownHost = regexp.MustCompile(`(?i)\bwww\.`)
	// markdownMark starts a list or a heading, or underlines one. The other
	// marks of blocks are escaped everywhere.
	markdownMark = regexp.MustCompile(`^(?:(\d{1,9})([.)])|([#+=-]))`)
	// markdownMention would notify a user of the issue tracker. The character
	// before it tells it from an email address.
	markdownMention = regexp.MustCompile(`(^|[^\w@])(@[A-Za-z0-9][\w/-]*)`)
)

// markdownLine returns a line that shows as the text it is given. Mentions
// become code, because escaping does not stop them. Many are no mentions but
// tags of tests, such as @smoke, which look right as code.
func markdownLine(text string) string {
	text = strings.TrimSpace(text)
	escape := func(s string) string {
		return markdownHost.ReplaceAllStringFunc(markdownSpecial.Replace(s), func(www string) string { return www[:3] + `\.` })
	}
	var b strings.Builder
	done := 0
	for _, match := range markdownMention.FindAllStringSubmatchIndex(text, -1) {
		start, end := match[4], match[5]
		b.WriteString(escape(text[done:start]) + "`" + text[start:end] + "`")
		done = end
	}
	b.WriteString(escape(text[done:]))
	return markdownMark.ReplaceAllString(b.String(), `$1\$2$3`)
}

// markdownText is markdownLine for text with several lines, which stay lines.
// Each one after the first starts with indent, so that all belong to the same
// item of a list.
func markdownText(text, indent string) string {
	var b strings.Builder
	blank := false
	for line := range strings.SplitSeq(text, "\n") {
		line = markdownLine(line)
		if line == "" {
			blank = true
			continue
		}
		switch {
		case b.Len() == 0:
		case blank:
			b.WriteString("\n\n" + indent)
		default:
			b.WriteString("  \n" + indent) // Two spaces keep the line break.
		}
		b.WriteString(line)
		blank = false
	}
	return b.String()
}

// markdownCode returns text as code within a line.
func markdownCode(text string) string {
	text = strings.ReplaceAll(text, "\n", " ")
	fence := strings.Repeat("`", longestRun(text, '`')+1)
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") || strings.HasPrefix(text, " ") && strings.HasSuffix(text, " ") {
		text = " " + text + " "
	}
	return fence + text + fence
}

// markdownCodeBlock returns text as a block of code. language is letters and
// digits, or empty.
func markdownCodeBlock(text, language string) string {
	fence := strings.Repeat("`", max(longestRun(text, '`')+1, 3))
	return fence + language + "\n" + text + "\n" + fence + "\n"
}

// longestRun returns how often c follows itself in text at most.
func longestRun(text string, c rune) int {
	longest, run := 0, 0
	for _, r := range text {
		if r == c {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return longest
}
