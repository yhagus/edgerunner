package qaindex

import (
	"regexp"
	"slices"
	"strings"
)

const (
	// maxTestTags is how many tags of a test are kept.
	maxTestTags = 50
	// maxBlocks is how many describe blocks around a test count.
	maxBlocks = 50
)

// usableTag is what a tag must look like to select tests with it.
var usableTag = regexp.MustCompile(`^@[A-Za-z0-9_:./-]{1,60}$`)

// TestSpec is what a Test Spec declares. It comes from the source code alone,
// so these stay unknown, and Problems tells when the file has them: titles and
// tags that are computed, and how many tests a loop makes. Tests are found when
// they call `test` from Playwright, also under the name it is imported as, but
// not through a function that wraps it. Tags that the Playwright configuration
// adds are not known either.
type TestSpec struct {
	// Tests are the first tests in the file.
	Tests []Test
	// Count is the number of all declarations of a test.
	Count int
	// Tags holds how many tests have each tag.
	Tags map[string]int
	// Scenarios are the paths of Scenarios that comments name.
	Scenarios []string
	Problems  []Problem
}

// Test is a declaration of a test, or of several in a loop.
type Test struct {
	// Title starts with the titles of the describe blocks around the test. What
	// is computed shows as an ellipsis.
	Title string
	Line  int
	// Tags are those of the test and of the describe blocks around it.
	Tags []string
	// Computed means that the title or the tags are not complete.
	Computed bool
}

// titleSeparator is what Playwright puts between the titles of blocks.
const titleSeparator = " › "

// ParseTestSpec reads the TypeScript or JavaScript of a Test Spec.
func ParseTestSpec(source string) TestSpec {
	tokens, comments := scan(strings.ToValidUTF8(source, "\uFFFD"))
	p := specParser{tokens: tokens, closing: pairs(tokens), names: testNames(tokens), found: map[Problem]bool{},
		out: TestSpec{Scenarios: links(scenarioPath, comments), Tags: map[string]int{}}}
	p.parse()
	p.found[NoTests] = p.out.Count == 0
	p.found[Truncated] = p.out.Count > len(p.out.Tests)
	p.out.Problems = problems(p.found)
	return p.out
}

type specParser struct {
	tokens []token
	// closing holds the index of the closing bracket for each opening one.
	closing map[int]int
	// names are what the file calls `test`.
	names []string
	// blocks are the describe blocks around the current token.
	blocks []block
	found  map[Problem]bool
	out    TestSpec
}

// block is a describe block or a test. It ends at the token with the index end.
type block struct {
	title    string
	tags     []string
	computed bool
	end      int
}

// testNames returns the names that `test` has in the file.
func testNames(tokens []token) []string {
	names := []string{"test"}
	for i := 2; i < len(tokens) && len(names) < 10; i++ {
		if tokens[i].kind == word && tokens[i-1].is(word, "as") && tokens[i-2].is(word, "test") {
			names = append(names, tokens[i].text)
		}
	}
	return names
}

func (p *specParser) parse() {
	for i, t := range p.tokens {
		for len(p.blocks) > 0 && p.blocks[len(p.blocks)-1].end <= i {
			p.blocks = p.blocks[:len(p.blocks)-1]
		}
		if t.kind != word || !slices.Contains(p.names, t.text) || p.is(i-1, mark, ".") {
			continue
		}
		if members, open, ok := p.call(i); ok {
			p.declaration(t.line, members, open)
		}
	}
}

// is reports whether there is a token at i with that kind and text.
func (p *specParser) is(i int, kind tokenKind, text string) bool {
	return i >= 0 && i < len(p.tokens) && p.tokens[i].is(kind, text)
}

// call returns the names after the one at i, as in test.describe.only, and the
// index of the bracket that calls them. ok is false when nothing does.
func (p *specParser) call(i int) (members []string, open int, ok bool) {
	for i++; p.is(i, mark, ".") && i+1 < len(p.tokens) && len(members) < 4; i += 2 {
		members = append(members, p.tokens[i+1].text)
	}
	return members, i, p.is(i, mark, "(")
}

var (
	testModifiers     = []string{"only", "skip", "fixme", "fail"}
	describeModifiers = []string{"only", "skip", "fixme", "parallel", "serial"}
)

// declaration handles a call that may declare a test or a describe block.
func (p *specParser) declaration(line int, members []string, open int) {
	modifiers := testModifiers
	describes := len(members) > 0 && members[0] == "describe"
	if describes {
		members, modifiers = members[1:], describeModifiers
	}
	for _, member := range members {
		if !slices.Contains(modifiers, member) {
			return // test.beforeEach, test.step and the like.
		}
	}
	first := open + 1
	hasTitle := first < len(p.tokens) && p.tokens[first].kind == text
	if !hasTitle && !describes && len(members) > 0 {
		return // test.skip(condition) declares nothing.
	}
	var own block
	next := p.argumentEnd(first)
	titleKnown := true
	switch {
	case hasTitle:
		own.title, titleKnown = p.tokens[first].text, !p.tokens[first].computed
		if next > first+1 { // 'a' + b
			own.title, titleKnown = own.title+"…", false
		}
	case !describes || !p.isFunction(first): // A describe block needs no title.
		titleKnown = false
	}
	own.title = strings.Join(strings.Fields(own.title), " ")
	tags, tagsKnown := p.details(next)
	own.tags, own.computed = p.usable(append(titleTags(own.title), tags...)), !titleKnown || !tagsKnown
	own.title, own.tags = cut(own.title), own.tags[:min(len(own.tags), maxTestTags)]
	p.found[ComputedTitles] = p.found[ComputedTitles] || !titleKnown
	p.found[ComputedTags] = p.found[ComputedTags] || !tagsKnown
	if !describes {
		p.add(own, line)
		return
	}
	if len(p.blocks) < maxBlocks {
		own.end = p.end(open)
		p.blocks = append(p.blocks, own)
	}
}

// end returns the index of the bracket that closes the one at open, or of the
// end of the file when it is missing.
func (p *specParser) end(open int) int {
	if end, ok := p.closing[open]; ok {
		return end
	}
	return len(p.tokens)
}

// isFunction reports whether a function literal starts at i.
func (p *specParser) isFunction(i int) bool {
	return p.is(i, word, "async") || p.is(i, word, "function") || p.is(i, mark, "(") || p.is(i+1, mark, "=") && p.is(i+2, mark, ">")
}

func (p *specParser) add(own block, line int) {
	p.out.Count++
	test := Test{Line: line}
	var titles []string
	for _, b := range append(slices.Clone(p.blocks), own) {
		if b.title != "" {
			titles = append(titles, b.title)
		}
		test.Computed = test.Computed || b.computed
		for _, tag := range b.tags {
			if len(test.Tags) < maxTestTags && !slices.Contains(test.Tags, tag) {
				test.Tags = append(test.Tags, tag)
				p.out.Tags[tag]++
			}
		}
	}
	if len(p.out.Tests) < maxEntries {
		test.Title = cut(strings.Join(titles, titleSeparator))
		p.out.Tests = append(p.out.Tests, test)
	}
}

// argumentEnd returns the index of the comma or bracket that ends the argument
// at i.
func (p *specParser) argumentEnd(i int) int {
	for ; i < len(p.tokens); i++ {
		if p.tokens[i].kind != mark {
			continue
		}
		switch p.tokens[i].text {
		case ",", ")", "]", "}":
			return i
		case "(", "[", "{":
			i = p.end(i)
		}
	}
	return len(p.tokens)
}

// details reads the tags in the second argument, after the comma at i. known
// is false when it has more that only running it could tell.
func (p *specParser) details(i int) (tags []string, known bool) {
	if !p.is(i, mark, ",") || p.isFunction(i+1) {
		return nil, true
	}
	i++
	if !p.is(i, mark, "{") {
		// Details in a variable come before the function. Alone, it is the
		// function.
		end := p.argumentEnd(i)
		return nil, !p.is(end, mark, ",") || p.is(end+1, mark, ")")
	}
	end := p.end(i)
	known = true
	for i++; i < end; i = p.argumentEnd(i) + 1 {
		switch {
		case p.is(i, mark, "."): // ...details
			known = false
		case p.tokens[i].kind == mark || p.tokens[i].text != "tag":
		case p.is(i+1, mark, ":"):
			values, complete := p.tagValues(i + 2)
			tags, known = append(tags, values...), known && complete
		default: // { tag }
			known = false
		}
	}
	return tags, known
}

// tagValues reads the text, or the list of texts, at i.
func (p *specParser) tagValues(i int) (tags []string, known bool) {
	if !p.is(i, mark, "[") {
		return p.tagValue(i)
	}
	end := p.end(i)
	known = true
	for i++; i < end; i = p.argumentEnd(i) + 1 {
		value, complete := p.tagValue(i)
		tags, known = append(tags, value...), known && complete
	}
	return tags, known
}

func (p *specParser) tagValue(i int) (tags []string, known bool) {
	if i < len(p.tokens) && p.tokens[i].kind == text && !p.tokens[i].computed && p.argumentEnd(i) == i+1 {
		return []string{p.tokens[i].text}, true
	}
	return nil, false
}

// titleTags returns the tags in a title.
func titleTags(title string) []string {
	return slices.DeleteFunc(strings.Fields(title), func(word string) bool { return !strings.HasPrefix(word, "@") || word == "@" })
}

// usable returns the tags that can select tests, and notes whether there are
// others.
func (p *specParser) usable(tags []string) []string {
	return slices.DeleteFunc(tags, func(tag string) bool {
		unusable := !usableTag.MatchString(tag)
		p.found[UnusableTags] = p.found[UnusableTags] || unusable
		return unusable
	})
}
