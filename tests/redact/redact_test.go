// Package redact tests what is left of Environment Secrets in the files and
// texts that a Test Run produces.
package redact

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/url"
	"strings"
	"sync"
	"testing"

	"edgerunner/internal/redact"
)

// awkward needs escaping in every format.
const awkward = `p@ss "w0rd"/+é<&'x\n%25`

func TestStringHidesEveryEncoding(t *testing.T) {
	t.Parallel()
	r := redact.New(awkward, "")
	quoted, err := json.Marshal(awkward)
	if err != nil {
		t.Fatal(err)
	}
	inside := string(quoted[1 : len(quoted)-1])
	twice, err := json.Marshal(inside)
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{
		"plain":            awkward,
		"JSON":             inside,
		"JSON in JSON":     string(twice[1 : len(twice)-1]),
		"form":             url.QueryEscape(awkward),
		"path":             url.PathEscape(awkward),
		"lower-case hex":   strings.ToLower(url.QueryEscape("p@")) + url.QueryEscape(awkward)[4:],
		"encoded twice":    url.QueryEscape(url.QueryEscape(awkward)),
		"HTML":             html.EscapeString(awkward),
		"HTML with names":  strings.NewReplacer("&", "&amp;", "<", "&lt;", `"`, "&quot;", "'", "&#x27;").Replace(awkward),
		"JavaScript":       strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(awkward),
		"a folder name":    "p-ss-w0rd-é-x-n-25",
		"hex":              hex.EncodeToString([]byte(awkward)),
		"a coloured diff":  "p@\x1b[7mss \x1b[27m" + awkward[5:],
		"coloured in JSON": `p@\u001b[7mss \u001b[27m\"w0rd\"/+é<&'x\\n%25`,
	}
	for name, text := range texts {
		if got, want := r.String("before "+text+" after"), "before [REDACTED] after"; got != want {
			t.Errorf("%s: String(%q) = %q, want %q", name, text, got, want)
		}
	}
	for _, prefix := range []string{"", "b", "bo", "bob:"} {
		for name, encoding := range map[string]*base64.Encoding{"standard": base64.StdEncoding, "URL": base64.RawURLEncoding} {
			encoded := encoding.EncodeToString([]byte(prefix + awkward + "!!"))
			got := r.String("Basic " + encoded)
			// What is left holds a few bits of the first and last character.
			if !strings.Contains(got, "[REDACTED]") || len(got) > len("Basic [REDACTED]")+len(prefix)*4/3+7 {
				t.Errorf("%s Base64 after %q = %q", name, prefix, got)
			}
		}
	}
}

func TestStringKeepsTheRest(t *testing.T) {
	t.Parallel()
	r := redact.New("hunter22", "a1b", "admin", "1234", "first line\nsecond line", "  padded  ")
	for text, want := range map[string]string{
		"admin is a word and 1234 is not":        "admin is a word and [REDACTED] is not",
		"hunter2 is not it, hunter22 is":         "hunter2 is not it, [REDACTED] is",
		"hunter22hunter22":                       "[REDACTED][REDACTED]",
		"a1b is too short to tell from words":    "a1b is too short to tell from words",
		"a log prints second line on its own":    "a log prints [REDACTED] on its own",
		"padded without the spaces, 100% & \\o/": "[REDACTED] without the spaces, 100% & \\o/",
		"":                                       "",
	} {
		if got := r.String(text); got != want {
			t.Errorf("String(%q) = %q, want %q", text, got, want)
		}
	}
	if got := redact.New().String("anything"); got != "anything" {
		t.Errorf("without secrets = %q", got)
	}
}

// A model gets nothing of a secret, however short, even when that garbles
// other words. Only the lines of a longer secret may be too short.
func TestStrictHidesShortSecrets(t *testing.T) {
	t.Parallel()
	r := redact.New("admin\n", "123", "7", " ", "{\n  \"key\": \"long-enough\"\n}", "hunter22")
	r.ExtendTokens("en", "dark", "s3ssion-0815")
	for text, want := range map[string]string{
		`Received: "admin", the administrator`: `Received: "[REDACTED]", the [REDACTED]istrator`,
		"PIN 123, room 7 and %31%32%33":        "PIN [REDACTED], room [REDACTED] and [REDACTED]",
		"{dark: hunter22} is open in en":       "{dark: [REDACTED]} is open in en",
		"s3ssion-0815 was [REDACTED] before":   "[REDACTED] was [REDACTED] before",
		"":                                     "",
	} {
		if got := r.Strict().String(text); got != want {
			t.Errorf("Strict().String(%q) = %q, want %q", text, got, want)
		}
	}
	if got, want := r.Strict().CutString("the user adm"), "the user [REDACTED]"; got != want {
		t.Errorf("Strict().CutString = %q, want %q", got, want)
	}
	if got, want := r.String("admin 123 en s3ssion-0815"), "admin 123 en [REDACTED]"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
	// What was hidden once stays readable as such.
	if got := redact.New("A", "RED").Strict().String("x [REDACTED] A"); got != "x [REDACTED] [REDACTED]" {
		t.Errorf("a hidden text again = %q", got)
	}
}

// Whatever way a text is cut into pieces, no part of a secret is shown.
func TestSplitHidesSecretsAcrossPieces(t *testing.T) {
	t.Parallel()
	r := redact.New("abcabcd", "line one\nline two", "short", "", "abcabcdef", "cdefgh", "p@ss w0rd")
	for text, want := range map[string]string{
		"x abcabcabcd y":                      "x abc[REDACTED] y",
		"abcabcdef":                           "[REDACTED]",
		"abcab":                               "abcab",
		`{"key":"line one\nline two"}`:        `{"key":"[REDACTED]"}`,
		"line one\nline two and line one":     "[REDACTED] and [REDACTED]",
		"a short text with nothing secret":    "a short text with nothing secret",
		"/login?p=p%40ss%20w0rd&q=100%":       "/login?p=[REDACTED]&q=100%",
		`in quotes \"p@ss\u0020w0rd\" & more`: `in quotes \"[REDACTED]\" & more`,
	} {
		if got := r.String(text); got != want {
			t.Errorf("String(%q) = %q, want %q", text, got, want)
		}
		for cut := range len(text) {
			first, rest := r.Split(text[:cut])
			second, rest := r.Split(rest + text[cut:])
			if got := first + second + r.String(rest); got != want {
				t.Errorf("%q cut at %d shows %q, want %q", text, cut, got, want)
			}
		}
	}
	// Most of an ordinary text is shown at once.
	if safe, rest := r.Split("an ordinary sentence"); safe != "an ordinary sentence" || rest != "" {
		t.Errorf("Split keeps %q back", rest)
	}
	var zero redact.Redactor
	if text := "anything"; zero.String(text) != text {
		t.Error("the zero Redactor changes a text")
	}
}

func TestCutTextLosesTheStartOfASecret(t *testing.T) {
	t.Parallel()
	r := redact.New("correct-horse")
	for text, want := range map[string]string{
		"token correct-ho":    "token [REDACTED]",
		"token correct-horse": "token [REDACTED]",
		"token is":            "token is",
	} {
		if got := r.CutString(text); got != want {
			t.Errorf("CutString(%q) = %q, want %q", text, got, want)
		}
	}
}

// file passes content through File.
func file(r *redact.Redactor, content []byte) ([]byte, error) {
	reader := r.File(bytes.NewReader(content), int64(len(content)))
	defer reader.Close()
	return io.ReadAll(reader)
}

func wantFile(t *testing.T, r *redact.Redactor, content, want string) {
	t.Helper()
	got, err := file(r, []byte(content))
	if err != nil || string(got) != want {
		t.Errorf("File(%q) = %q, %v, want %q", content, got, err, want)
	}
}

func TestFileKeepsJSONValid(t *testing.T) {
	t.Parallel()
	r := redact.New("1234", "nabc4", "titles")
	// Numbers change only as a whole, field names stay, and an escape is not
	// torn apart.
	wantFile(t, r, `{"titles":"a titles","pin":1234,"time":512345.25,"text":"\nabc4 nabc4","ok":true}`,
		`{"titles":"a [REDACTED]","pin":0,"time":512345.25,"text":"\nabc4 [REDACTED]","ok":true}`)
	wantFile(t, r, "{\"pin\":1234}\n{\"half a line 1234\n", "{\"pin\":0}\n{\"half a line [REDACTED]\n")
	wantFile(t, r, "a plain 1234\nline", "a plain [REDACTED]\nline")
}

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for name, content := range files {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func unpack(t *testing.T, data []byte) map[string]string {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range r.File {
		content, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(content)
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(text)
	}
	return files
}

const jpeg = "\xff\xd8\xff\xe0 not text: hunter22"

func TestFileOpensArchives(t *testing.T) {
	t.Parallel()
	r := redact.New("hunter22")
	trace := archive(t, map[string]string{
		"trace.trace":       `{"type":"before","params":{"text":"hunter22"}}` + "\n" + `{"type":"resource","sha1":"ab-hunter22.json"}` + "\n",
		"resources/a.jpeg":  jpeg,
		"ab-hunter22.json":  `{"password":"hunter22"}`,
		"resources/page.gz": "opaque",
	})
	got, err := file(r, trace)
	if err != nil {
		t.Fatal(err)
	}
	files := unpack(t, got)
	want := map[string]string{
		"trace.trace": `{"type":"before","params":{"text":"[REDACTED]"}}` + "\n" + `{"type":"resource","sha1":"ab-[REDACTED].json"}` + "\n",
		// The name changes with the reference to it. Pictures stay as they are.
		"ab-[REDACTED].json": `{"password":"[REDACTED]"}`, "resources/a.jpeg": jpeg, "resources/page.gz": "opaque",
	}
	for name, content := range want {
		if files[name] != content {
			t.Errorf("%s = %q, want %q", name, files[name], content)
		}
	}
	if len(files) != len(want) {
		t.Errorf("archive has %d files, want %d", len(files), len(want))
	}
}

// TestFileOpensTheReportPage uses the shape that the HTML reporter of
// Playwright 1.66 writes: the page, its program, and the results as an
// archive in Base64.
func TestFileOpensTheReportPage(t *testing.T) {
	t.Parallel()
	r := redact.New("hunter22", "function")
	data := base64.StdEncoding.EncodeToString(archive(t, map[string]string{"report.json": `{"title":"types hunter22"}`}))
	page := func(title, data string) string {
		return `<!DOCTYPE html><title>` + title + `</title><script type="module">function start(){}</script>` +
			`<template id="playwrightReportBase64">data:application/zip;base64,` + data + `</template>`
	}
	got, err := file(r, []byte(page("hunter22", data)))
	if err != nil {
		t.Fatal(err)
	}
	before, rest, _ := strings.Cut(string(got), "data:application/zip;base64,")
	encoded, _, _ := strings.Cut(rest, "<")
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if got := unpack(t, decoded)["report.json"]; got != `{"title":"types [REDACTED]"}` {
		t.Errorf("results = %s", got)
	}
	if want, _, _ := strings.Cut(page("[REDACTED]", ""), "data:"); before != want {
		t.Errorf("page = %q, want %q", before, want)
	}
	// Any other page has no program worth keeping.
	wantFile(t, r, "<script>login('hunter22')</script>", "<script>login('[REDACTED]')</script>")
}

func TestFileRefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	r := redact.New("hunter22")
	broken := archive(t, map[string]string{"trace.trace": "x"})[:40]
	if _, err := file(r, broken); !errors.Is(err, redact.ErrUnreadable) {
		t.Errorf("a broken archive = %v, want ErrUnreadable", err)
	}
	deep := archive(t, map[string]string{"a": "hunter22"})
	for range 5 {
		deep = archive(t, map[string]string{"a.zip": string(deep)})
	}
	if _, err := file(r, deep); !errors.Is(err, redact.ErrUnreadable) {
		t.Errorf("archives in archives = %v, want ErrUnreadable", err)
	}
	// A small file can hold a very large one.
	bomb := archive(t, map[string]string{"trace.trace": strings.Repeat("0", redact.MaxText+1)})
	if _, err := file(r, bomb); !errors.Is(err, redact.ErrTooLarge) {
		t.Errorf("a bomb = %v, want ErrTooLarge", err)
	}
	if got, err := file(redact.New(), broken); err != nil || !bytes.Equal(got, broken) {
		t.Errorf("without secrets = %v, want the file as it is", err)
	}
}

func FuzzFileKeepsJSONValid(f *testing.F) {
	f.Add("nabc4", `{"a\u001b":["\\nabc4\nabc4",1234,-1.5e3]}`)
	f.Add(`\"\`, `["\\\"\\"]`)
	f.Add("%%25", `["%25%2525"]`)
	f.Fuzz(func(t *testing.T, secret, content string) {
		if !json.Valid([]byte(content)) {
			t.Skip()
		}
		got, err := file(redact.New(secret), []byte(content))
		if err != nil || !json.Valid(got) {
			t.Errorf("File(%q) without %q = %q, %v, want valid JSON", content, secret, got, err)
		}
	})
}

// A secret can become known while a run is going on.
func TestExtendAddsSecrets(t *testing.T) {
	t.Parallel()
	r := redact.New()
	var reading sync.WaitGroup
	for range 4 {
		reading.Go(func() {
			for range 1000 {
				_ = r.String("first-secret and second-secret")
			}
		})
	}
	r.Extend("first-secret")
	r.Extend("second-secret", "")
	reading.Wait()
	if got, want := r.String("first-secret and second-secret"), "[REDACTED] and [REDACTED]"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
}
