package platform_test

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"edgerunner/tests/support"
)

const (
	docxType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

// office is a zip of parts, given as name and content in turn.
func office(t *testing.T, parts ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for i := 0; i < len(parts); i += 2 {
		part, err := archive.Create(parts[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(parts[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func docx(t *testing.T, body string) []byte {
	t.Helper()
	return office(t, "word/document.xml",
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`+body+`</w:body></w:document>`)
}

func xlsx(t *testing.T, rows, shared string) []byte {
	t.Helper()
	return office(t,
		"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Billing" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml", `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`+shared+`</sst>`,
		"xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+rows+`</sheetData></worksheet>`)
}

func TestOfficeAttachmentsReachTheAgentAsText(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	document := docx(t, `<w:p><w:r><w:t>Customers can cancel </w:t></w:r><w:r><w:t>a paid order.</w:t></w:r></w:p>`+
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>PAY-1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Refunds</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`)
	sheet := xlsx(t, `<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="inlineStr"><is><t>Third column</t></is></c></row>`+
		`<row r="2"><c r="A2" t="s"><v>1</v></c><c r="B2"><v>42</v></c></row>`,
		`<si><t>reference</t></si><si><r><t>PAY</t></r><r><t>-2</t></r><rPh><t>ignored</t></rPh></si>`)

	thread := c.thread(t)
	var turn chatTurn
	c.post(t, thread.ID, c.account, "Read these", map[string]any{"attachments": []map[string]any{
		{"name": "orders.DOCX", "data": document}, {"name": "billing.xlsx", "data": sheet},
	}}).Want(t, 201, &turn)
	if done := c.await(t, turn, chatTurn.ended); done.Status != "completed" {
		t.Fatalf("turn = %+v", done)
	}
	requests := stack.RunnerRequests(t)
	var message struct {
		Message struct{ Content []struct{ Type, Text string } }
	}
	if err := json.Unmarshal([]byte(requests[len(requests)-1].Stdin), &message); err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, block := range message.Message.Content {
		texts = append(texts, block.Text)
	}
	got := strings.Join(texts, "|")
	for _, want := range []string{"Customers can cancel a paid order.\n", "PAY-1\tRefunds",
		"Sheet: Billing\nreference\t\tThird column\nPAY-2\t42\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("the agent read %q, want %q", got, want)
		}
	}

	// The original is what can be downloaded.
	res := c.srv.Do(t, "GET", c.threads()+"/"+thread.ID+"/turns/"+turn.ID+"?includeAttachments=true", c.account.AccessToken, nil)
	for _, want := range []string{docxType, xlsxType, base64.StdEncoding.EncodeToString(sheet)} {
		if !strings.Contains(string(res.Body), want) {
			t.Errorf("turn has no %.60q", want)
		}
	}
}

func TestMalformedOfficeAttachmentsAreRefused(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	thread := c.thread(t)

	many := []string{"word/document.xml", "<document/>"}
	for i := range 1000 {
		many = append(many, "word/media/"+strconv.Itoa(i), "")
	}
	bomb := strings.Repeat(" ", 32<<20)
	repeated := strings.Repeat(`<row><c t="s"><v>0</v></c></row>`, 1000)
	for name, data := range map[string][]byte{
		"not a zip.docx":           []byte("text"),
		"legacy.doc":               []byte("text"),
		"no document.docx":         office(t, "readme.txt", "hello"),
		"no workbook.xlsx":         docx(t, ""),
		"broken xml.docx":          office(t, "word/document.xml", "<w:document><w:body>"),
		"bomb.docx":                docx(t, bomb),
		"too many entries.docx":    office(t, many...),
		"expanding strings.xlsx":   xlsx(t, repeated, "<si><t>"+strings.Repeat("x", 1000)+"</t></si>"),
		"missing string.xlsx":      xlsx(t, `<row><c t="s"><v>7</v></c></row>`, ""),
		"far column.xlsx":          xlsx(t, `<row><c r="ZZZZZZZZ1"><v>1</v></c></row>`, ""),
		"over the text limit.docx": docx(t, "<w:p><w:r><w:t>"+strings.Repeat("x", 129<<10)+"</w:t></w:r></w:p>"),
	} {
		t.Run(name, func(t *testing.T) {
			c.post(t, thread.ID, c.account, "Check the file", map[string]any{"attachments": []map[string]any{{"name": name, "data": data}}}).
				WantError(t, 400, "VALIDATION_FAILED")
		})
	}
}
