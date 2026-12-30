package biz

import "testing"

// FuzzOfficeText feeds arbitrary archives to the extractor and checks the bound
// on what it returns.
func FuzzOfficeText(f *testing.F) {
	f.Add([]byte("PK\x03\x04"), true)
	f.Add([]byte("PK\x05\x06\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), false)
	f.Fuzz(func(t *testing.T, data []byte, sheet bool) {
		mediaType := docxMediaType
		if sheet {
			mediaType = xlsxMediaType
		}
		text, ok, _ := OfficeText(ChatAttachment{MediaType: mediaType, Data: data})
		if !ok || len(text) > maxAttachmentText {
			t.Errorf("OfficeText = %d bytes, %t", len(text), ok)
		}
	})
}
