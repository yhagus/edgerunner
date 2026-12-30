package biz

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// Media types of the Office documents that attachments can be.
const (
	docxMediaType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	xlsxMediaType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

// Limits on an Office document, which is a zip archive that a sender controls.
const (
	maxOfficeEntries  = 500
	maxOfficeUnpacked = 16 << 20 // bytes that all entries declare together
	maxOfficeRead     = 8 << 20  // bytes unpacked while extracting
	maxOfficeColumns  = 1000
)

// errOfficeDocument is why a document gives no text.
var errOfficeDocument = errors.New("not a readable document within the limits")

// OfficeText returns the text of a DOCX or XLSX attachment, at most
// maxAttachmentText bytes. ok is false for any other attachment. It fails for a
// document that is malformed or over a limit.
func OfficeText(f ChatAttachment) (text string, ok bool, err error) {
	var extract func(*officeArchive) error
	switch f.MediaType {
	case docxMediaType:
		extract = (*officeArchive).document
	case xlsxMediaType:
		extract = (*officeArchive).workbook
	default:
		return "", false, nil
	}
	archive, err := zip.NewReader(bytes.NewReader(f.Data), int64(len(f.Data)))
	if err != nil || len(archive.File) > maxOfficeEntries {
		return "", true, errOfficeDocument
	}
	a := &officeArchive{parts: make(map[string]*zip.File, len(archive.File)), unread: maxOfficeRead}
	var unpacked uint64
	for _, part := range archive.File {
		// Each size is bounded first, so that the sum cannot overflow.
		if part.UncompressedSize64 > maxOfficeUnpacked {
			return "", true, errOfficeDocument
		}
		unpacked += part.UncompressedSize64
		a.parts[part.Name] = part
	}
	if unpacked > maxOfficeUnpacked {
		return "", true, errOfficeDocument
	}
	if err := extract(a); err != nil {
		return "", true, fmt.Errorf("%w: %w", errOfficeDocument, err)
	}
	return a.text.String(), true, nil
}

type officeArchive struct {
	parts map[string]*zip.File
	// unread is how many bytes may still be unpacked.
	unread int64
	text   strings.Builder
}

func (a *officeArchive) write(text string) error {
	if a.text.Len()+len(text) > maxAttachmentText {
		return errors.New("too much text")
	}
	a.text.WriteString(text)
	return nil
}

// walk calls visit with every token of the XML part name.
func (a *officeArchive) walk(name string, visit func(*xml.Decoder, xml.Token) error) error {
	part, ok := a.parts[name]
	if !ok {
		return fmt.Errorf("no %s", name)
	}
	content, err := part.Open()
	if err != nil {
		return err
	}
	defer content.Close()
	// One byte more than is left tells a part that does not fit.
	limited := &io.LimitedReader{R: content, N: a.unread + 1}
	decoder := xml.NewDecoder(limited)
	for {
		token, err := decoder.Token()
		if limited.N == 0 {
			return errors.New("too large")
		}
		// The decoder fails at an end with elements still open.
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if err := visit(decoder, token); err != nil {
			return err
		}
	}
	a.unread = limited.N - 1
	return nil
}

// document writes the paragraphs of a DOCX, and the cells of a table row apart
// by tabs.
func (a *officeArchive) document() error {
	// cell is how deep in table cells the walk is, and pending the separator
	// that the next text of a row needs.
	cell, pending := 0, ""
	return a.walk("word/document.xml", func(d *xml.Decoder, token xml.Token) error {
		switch token := token.(type) {
		case xml.StartElement:
			switch token.Name.Local {
			case "t":
				var text string
				if err := d.DecodeElement(&text, &token); err != nil {
					return err
				}
				separator := pending
				pending = ""
				return a.write(separator + text)
			case "tab":
				return a.write("\t")
			case "br":
				return a.write("\n")
			case "tc":
				cell++
			}
		case xml.EndElement:
			switch token.Name.Local {
			case "p":
				if cell == 0 {
					return a.write("\n")
				}
				pending = " "
			case "tc":
				cell--
				pending = "\t"
			case "tr":
				pending = ""
				return a.write("\n")
			}
		}
		return nil
	})
}

// workbook writes each sheet of an XLSX as tab-separated rows.
func (a *officeArchive) workbook() error {
	targets := map[string]string{}
	err := a.walk("xl/_rels/workbook.xml.rels", func(_ *xml.Decoder, token xml.Token) error {
		if e, ok := token.(xml.StartElement); ok && e.Name.Local == "Relationship" {
			target := attribute(e, "Id")
			to := attribute(e, "Target")
			if !strings.HasPrefix(to, "/") {
				to = path.Join("xl", to)
			}
			targets[target] = strings.TrimPrefix(to, "/")
		}
		return nil
	})
	if err != nil {
		return err
	}
	type sheet struct{ name, part string }
	var sheets []sheet
	err = a.walk("xl/workbook.xml", func(_ *xml.Decoder, token xml.Token) error {
		if e, ok := token.(xml.StartElement); ok && e.Name.Local == "sheet" {
			sheets = append(sheets, sheet{attribute(e, "name"), targets[attribute(e, "id")]})
		}
		return nil
	})
	if err != nil {
		return err
	}
	shared, err := a.sharedStrings()
	if err != nil {
		return err
	}
	for _, s := range sheets {
		if err := a.write("Sheet: " + s.name + "\n"); err != nil {
			return err
		}
		if err := a.sheet(s.part, shared); err != nil {
			return err
		}
	}
	return nil
}

// sharedStrings are the texts that cells name by position. A workbook without
// text has none.
func (a *officeArchive) sharedStrings() ([]string, error) {
	const name = "xl/sharedStrings.xml"
	if _, ok := a.parts[name]; !ok {
		return nil, nil
	}
	var shared []string
	var item strings.Builder
	err := a.walk(name, func(d *xml.Decoder, token xml.Token) error {
		switch token := token.(type) {
		case xml.StartElement:
			switch token.Name.Local {
			case "rPh": // How to pronounce the text.
				return d.Skip()
			case "t":
				var text string
				if err := d.DecodeElement(&text, &token); err != nil {
					return err
				}
				item.WriteString(text)
			}
		case xml.EndElement:
			if token.Name.Local == "si" {
				shared = append(shared, item.String())
				item.Reset()
			}
		}
		return nil
	})
	return shared, err
}

func (a *officeArchive) sheet(part string, shared []string) error {
	var kind, value string
	column, written := 0, 0
	return a.walk(part, func(d *xml.Decoder, token xml.Token) error {
		switch token := token.(type) {
		case xml.StartElement:
			switch token.Name.Local {
			case "row":
				column, written = 0, 0
			case "c":
				kind, value = attribute(token, "t"), ""
				// A reference such as C7 places a cell after skipped ones.
				if at := columnOf(attribute(token, "r")); at > 0 {
					column = at - 1
				}
				if column >= maxOfficeColumns {
					return errors.New("too many columns")
				}
			case "v", "t":
				var text string
				if err := d.DecodeElement(&text, &token); err != nil {
					return err
				}
				value += text
			}
		case xml.EndElement:
			switch token.Name.Local {
			case "c":
				if kind == "s" && value != "" {
					i, err := strconv.Atoi(value)
					if err != nil || i < 0 || i >= len(shared) {
						return errors.New("unknown shared string")
					}
					value = shared[i]
				}
				if value != "" {
					tabs := strings.Repeat("\t", max(column-written, 0))
					written = max(written, column)
					if err := a.write(tabs + strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(value)); err != nil {
						return err
					}
				}
				column++
			case "row":
				return a.write("\n")
			}
		}
		return nil
	})
}

// columnOf returns the column number of a cell reference, starting at 1; 0 for
// none. It stops counting past maxOfficeColumns.
func columnOf(reference string) int {
	n := 0
	for _, r := range reference {
		if r < 'A' || r > 'Z' || n > maxOfficeColumns {
			break
		}
		n = n*26 + int(r-'A') + 1
	}
	return n
}

// attribute returns the value of the attribute with the local name.
func attribute(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
