package biz

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ChatAttachment keeps only metadata in chat history. The worker and explicit
// download requests load the original bytes separately.
type ChatAttachment struct {
	Name      string
	MediaType string
	Size      int
	Data      []byte `json:"-"`
}

// maxAttachmentText bounds the text of the attachments of one request, in
// bytes, as it is or as OfficeText extracts it.
const maxAttachmentText = 128 << 10

func validateAttachments(files []ChatAttachment) error {
	invalid := func(reason string) error {
		return &InvalidField{Code: InvalidChatRequest, Field: "attachments", Reason: reason}
	}
	if len(files) > 5 {
		return invalid("Attach up to 5 files")
	}
	total, text := 0, 0
	for i := range files {
		f := &files[i]
		f.Size = len(f.Data)
		total += f.Size
		if total > 2<<20 {
			return invalid("Attachments must total 2 MiB or less")
		}
		if f.Size == 0 {
			return invalid("Remove empty files")
		}
		if strings.TrimSpace(f.Name) == "" || len(f.Name) > 255 || strings.ContainsAny(f.Name, "/\\") || strings.IndexFunc(f.Name, unicode.IsControl) >= 0 {
			return invalid("Use a file name without path separators or control characters, up to 255 bytes")
		}
		f.MediaType = http.DetectContentType(f.Data)
		switch strings.ToLower(path.Ext(f.Name)) {
		case ".jpg", ".jpeg", ".png", ".gif":
			cfg, format, err := image.DecodeConfig(bytes.NewReader(f.Data))
			if err != nil || f.MediaType != "image/"+format || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8000 || cfg.Height > 8000 {
				return invalid("Use a valid PNG, JPEG or GIF up to 8000 × 8000 pixels")
			}
		case ".pdf":
			if f.MediaType != "application/pdf" || !bytes.Contains(f.Data, []byte("%%EOF")) {
				return invalid("Use a valid PDF")
			}
		case ".txt", ".md", ".csv", ".tsv", ".log", ".json", ".xml", ".yaml", ".yml", ".html", ".css", ".js", ".ts", ".sql", ".py", ".go", ".vue", ".jsx", ".tsx", ".java", ".sh", ".feature":
			text += f.Size
			if text > maxAttachmentText || !utf8.Valid(f.Data) || bytes.IndexByte(f.Data, 0) >= 0 {
				return invalid("Use UTF-8 text files totaling up to 128 KiB")
			}
			f.MediaType = "text/plain"
		case ".docx", ".xlsx":
			f.MediaType = docxMediaType
			if strings.EqualFold(path.Ext(f.Name), ".xlsx") {
				f.MediaType = xlsxMediaType
			}
			extracted, _, err := OfficeText(*f)
			if text += len(extracted); err != nil || text > maxAttachmentText {
				return invalid("Use a valid DOCX or XLSX with up to 128 KiB of text")
			}
		default:
			return invalid("Choose a PNG, JPEG, GIF, PDF, DOCX, XLSX or supported text file")
		}
	}
	return nil
}
