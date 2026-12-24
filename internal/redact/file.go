package redact

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

const (
	// MaxText is the largest text that File reads, also inside an archive.
	MaxText = 64 << 20
	// maxUnpacked and maxEntries bound what one archive may hold.
	maxUnpacked = 512 << 20
	maxEntries  = 20_000
	// maxDepth is how many archives may be inside each other: the trace in an
	// archive that a test attached, and one more.
	maxDepth = 3
	// sniffed is how much of a file tells its type.
	sniffed = 512
)

// Why File cannot redact a file. Do not keep such a file.
var (
	ErrTooLarge   = errors.New("the file is too large to redact")
	ErrUnreadable = errors.New("the file is not readable")
)

// pictures are the types that File passes on unread. Their content decides,
// not their name.
var pictures = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"video/webm": true, "video/mp4": true, "video/avi": true,
}

const zipMagic = "PK\x03\x04"

// File returns the content of a file without the secrets:
//
//   - JSON, also with a value per line, stays valid.
//   - ZIP archives, such as Playwright traces, are redacted file by file,
//     including the names.
//   - The page of a Playwright HTML report is redacted together with the
//     results in it, which are an archive in Base64.
//   - Pictures and videos stay as they are.
//   - Anything else counts as text.
//
// Reading returns ErrTooLarge or ErrUnreadable when that is not possible. The
// caller closes the result before it closes file.
func (r *Redactor) File(file io.ReaderAt, size int64) io.ReadCloser {
	whole := io.NewSectionReader(file, 0, size)
	if r.starts.Load() == nil {
		return io.NopCloser(whole)
	}
	start := make([]byte, min(size, sniffed))
	if _, err := io.ReadFull(whole, start); err != nil {
		return failed(err)
	}
	if _, err := whole.Seek(0, io.SeekStart); err != nil {
		return failed(err)
	}
	switch {
	case isPicture(start):
		return io.NopCloser(whole)
	case !bytes.HasPrefix(start, []byte(zipMagic)):
		return &lazy{open: func() (io.Reader, error) {
			content, err := readText(whole)
			if err != nil {
				return nil, err
			}
			content, err = r.content(content, 0)
			return bytes.NewReader(content), err
		}}
	}
	reader, writer := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		writer.CloseWithError(r.archive(writer, file, size, 1))
	}()
	return &piped{reader, done}
}

func isPicture(start []byte) bool { return pictures[http.DetectContentType(start)] }

// lazy reads what open returns at the first Read.
type lazy struct {
	open   func() (io.Reader, error)
	reader io.Reader
	err    error
}

func (l *lazy) Read(p []byte) (int, error) {
	if l.reader == nil && l.err == nil {
		l.reader, l.err = l.open()
	}
	if l.err != nil {
		return 0, l.err
	}
	return l.reader.Read(p)
}

func (l *lazy) Close() error { return nil }

func failed(err error) io.ReadCloser {
	return &lazy{err: err}
}

// piped waits in Close until nobody reads the file any more.
type piped struct {
	*io.PipeReader
	done chan struct{}
}

func (p *piped) Close() error {
	err := p.PipeReader.Close()
	<-p.done
	return err
}

func readText(from io.Reader) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(from, MaxText+1))
	if err != nil {
		return nil, err
	}
	if len(content) > MaxText {
		return nil, ErrTooLarge
	}
	return content, nil
}

// content redacts anything that is in memory. depth counts the archives
// around it.
func (r *Redactor) content(content []byte, depth int) ([]byte, error) {
	if bytes.HasPrefix(content, []byte(zipMagic)) {
		if depth == maxDepth {
			return nil, fmt.Errorf("%w: too many archives inside each other", ErrUnreadable)
		}
		var out bytes.Buffer
		err := r.archive(&out, bytes.NewReader(content), int64(len(content)), depth+1)
		return out.Bytes(), err
	}
	text := string(content)
	switch {
	case json.Valid(content):
		return []byte(r.json(text)), nil
	case strings.Contains(text, embeddedArchive):
		page, err := r.page(text, depth)
		return []byte(page), err
	}
	first, _, several := strings.Cut(strings.TrimSpace(text), "\n")
	if !several || first == "" || !strings.HasPrefix(first, "{") || !json.Valid([]byte(first)) {
		return []byte(r.String(text)), nil
	}
	// A value per line. The last line can be incomplete.
	var out strings.Builder
	for line := range strings.Lines(text) {
		if json.Valid([]byte(line)) {
			out.WriteString(r.json(line))
		} else {
			out.WriteString(r.String(line))
		}
	}
	return []byte(out.String()), nil
}

// archive writes the ZIP archive in file to w without the secrets.
func (r *Redactor) archive(w io.Writer, file io.ReaderAt, size int64, depth int) error {
	unreadable := func(err error) error { return fmt.Errorf("%w: %w", ErrUnreadable, err) }
	in, err := zip.NewReader(file, size)
	if err != nil {
		return unreadable(err)
	}
	if len(in.File) > maxEntries {
		return ErrTooLarge
	}
	out := zip.NewWriter(w)
	unpacked := 0
	for _, entry := range in.File {
		content, picture, err := readEntry(entry)
		if errors.Is(err, ErrTooLarge) {
			return err
		}
		if err != nil {
			return unreadable(err)
		}
		if unpacked += len(content); unpacked > maxUnpacked {
			return ErrTooLarge
		}
		name := r.String(entry.Name)
		if picture {
			if err := copyEntry(out, entry, name); err != nil {
				return err
			}
			continue
		}
		if content, err = r.content(content, depth); err != nil {
			return err
		}
		to, err := out.CreateHeader(&zip.FileHeader{Name: name, Method: entry.Method, Modified: entry.Modified})
		if err != nil {
			return unreadable(err)
		}
		if _, err := to.Write(content); err != nil {
			return err
		}
	}
	return out.Close()
}

// readEntry returns the content of entry, or picture for one that stays as it
// is.
func readEntry(entry *zip.File) (content []byte, picture bool, err error) {
	from, err := entry.Open()
	if err != nil {
		return nil, false, err
	}
	defer from.Close()
	start := make([]byte, sniffed)
	n, err := io.ReadFull(from, start)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, false, err
	}
	start = start[:n]
	if isPicture(start) {
		return nil, true, nil
	}
	content, err = readText(io.MultiReader(bytes.NewReader(start), from))
	return content, false, err
}

// copyEntry copies entry without unpacking it.
func copyEntry(out *zip.Writer, entry *zip.File, name string) error {
	header := entry.FileHeader
	header.Name = name
	to, err := out.CreateRaw(&header)
	if err != nil {
		return err
	}
	from, err := entry.OpenRaw()
	if err != nil {
		return err
	}
	_, err = io.Copy(to, from)
	return err
}

const (
	archiveURL = "data:application/zip;base64,"
	// embeddedArchive is how the URL of an archive in a page starts.
	embeddedArchive = archiveURL + "UEsDB"
)

// base64Text matches the content of such a URL.
var base64Text = regexp.MustCompile(`^[A-Za-z0-9+/]+={0,2}`)

// programs matches the script and the style of a page.
var programs = regexp.MustCompile(`(?s)<script\b.*?</script>|<style\b.*?</style>`)

// page redacts a page that carries an archive, as a Playwright report does.
// Its script and style are Playwright's own and hold no results; replacing a
// secret such as "test" in them would break the page.
func (r *Redactor) page(text string, depth int) (string, error) {
	var out strings.Builder
	for {
		before, rest, found := strings.Cut(text, embeddedArchive)
		if !found {
			out.WriteString(r.aroundPrograms(text))
			return out.String(), nil
		}
		out.WriteString(r.aroundPrograms(before))
		rest = strings.TrimPrefix(embeddedArchive, archiveURL) + rest
		encoded := base64Text.FindString(rest)
		content, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return "", fmt.Errorf("%w: %w", ErrUnreadable, err)
		}
		if content, err = r.content(content, depth); err != nil {
			return "", err
		}
		out.WriteString(archiveURL + base64.StdEncoding.EncodeToString(content))
		text = rest[len(encoded):]
	}
}

func (r *Redactor) aroundPrograms(text string) string {
	var out strings.Builder
	at := 0
	for _, found := range programs.FindAllStringIndex(text, -1) {
		out.WriteString(r.String(text[at:found[0]]))
		out.WriteString(text[found[0]:found[1]])
		at = found[1]
	}
	out.WriteString(r.String(text[at:]))
	return out.String()
}

// fieldName matches a key that is a name rather than data.
var fieldName = regexp.MustCompile(`^[A-Za-z]+$`)

// JSON is String for a text that is JSON, which it keeps valid.
func (r *Redactor) JSON(text string) string {
	if r.starts.Load() == nil || !json.Valid([]byte(text)) {
		return r.String(text)
	}
	return r.json(text)
}

// json redacts valid JSON so that it stays valid and keeps its structure.
func (r *Redactor) json(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		switch c := text[i]; {
		case c == '"':
			end := i + 1
			for text[end] != '"' {
				if text[end] == '\\' {
					end++
				}
				end++
			}
			inside, after := text[i+1:end], strings.TrimLeft(text[end+1:], " \t\r\n")
			if !strings.HasPrefix(after, ":") || !fieldName.MatchString(inside) {
				inside, _ = r.redact(inside, inString)
			}
			out.WriteString(`"` + inside + `"`)
			i = end + 1
		case c == '-' || c >= '0' && c <= '9':
			number := text[i:]
			if end := strings.IndexFunc(number, func(c rune) bool { return !strings.ContainsRune("+-.eE0123456789", c) }); end >= 0 {
				number = number[:end]
			}
			if end, _ := r.starts.Load().match(number, 0, whole); end == len(number) {
				out.WriteString("0")
			} else {
				out.WriteString(number)
			}
			i += len(number)
		default:
			out.WriteByte(c)
			i++
		}
	}
	return out.String()
}
