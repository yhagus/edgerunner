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
	r := redact.New("hunter22", "abc", "first line\nsecond line", "  padded  ")
	for text, want := range map[string]string{
		"hunter2 is not it, hunter22 is":         "hunter2 is not it, [REDACTED] is",
		"hunter22hunter22":                       "[REDACTED][REDACTED]",
		"abc is too short to tell from words":    "abc is too short to tell from words",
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
	r := redact.New("1234", "nabc", "title")
	// Numbers change only as a whole, field names stay, and an escape is not
	// torn apart.
	wantFile(t, r, `{"title":"a title","pin":1234,"time":512345.25,"text":"\nabc nabc","ok":true}`,
		`{"title":"a [REDACTED]","pin":0,"time":512345.25,"text":"\nabc [REDACTED]","ok":true}`)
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
	f.Add("nabc", `{"a\u001b":["\\nabc\nabc",1234,-1.5e3]}`)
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
