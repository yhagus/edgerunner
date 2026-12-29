package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/goregular"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

type derivativeKey struct{}

// WriteDerivative writes a binary response only after a recipient operation has
// authorized the current publication and selected the published copy.
func WriteDerivative(w http.ResponseWriter, r *http.Request) bool {
	handler, _ := r.Context().Value(derivativeKey{}).(*http.HandlerFunc)
	if handler == nil || *handler == nil {
		return false
	}
	(*handler)(w, r)
	return true
}

func serveDerivative(ctx context.Context, store *biz.ArtifactStore, g biz.Gallery, in *v1.GetSharedTestRunReportRequest, pdf func() ([]byte, error)) error {
	handler, _ := ctx.Value(derivativeKey{}).(*http.HandlerFunc)
	if handler == nil || in.Image != "" {
		return biz.NotFound
	}
	if in.Pdf != "" {
		if in.Pdf != g.PDF || in.Video != "" {
			return biz.NotFound
		}
		data, err := pdf()
		if err != nil {
			return err
		}
		*handler = func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", `attachment; filename="report.pdf"`)
			_, _ = w.Write(data)
		}
		return nil
	}
	if !slices.Contains(g.Videos, in.Video) || in.Download && !g.VideoDownloads {
		return biz.NotFound
	}
	a, file, err := store.Open(ctx, in.Video, "recording.webm")
	if err != nil {
		return biz.NotFound
	}
	if a.Owner.Type != "shared_report" || a.Kind != biz.ArtifactVideo {
		file.Close()
		return biz.NotFound
	}
	*handler = func(w http.ResponseWriter, r *http.Request) {
		defer file.Close()
		w.Header().Set("Content-Type", "video/webm")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if in.Download {
			w.Header().Set("Content-Disposition", `attachment; filename="recording.webm"`)
		}
		http.ServeContent(w, r, "recording.webm", time.Time{}, file)
	}
	return nil
}

func countsLine(c biz.TestCounts) string {
	rate := "N/A"
	if total := c.Passed + c.Failed + c.Flaky; total > 0 {
		rate = fmt.Sprintf("%.2f%%", 100*float64(c.Passed)/float64(total))
	}
	return fmt.Sprintf("%d total    %d passed    %d failed    %d flaky    %d skipped    %d unfinished    Pass rate %s", c.Total, c.Passed, c.Failed, c.Flaky, c.Skipped, max(0, c.Total-c.Passed-c.Failed-c.Flaky-c.Skipped), rate)
}
func runLines(r biz.PublishedTestRunReport) []string {
	lines := []string{"Recorded outcome: " + r.Status, countsLine(r.Counts), r.FailureMessage}
	if r.Status == "cancelled" || r.Status == "timed_out" || r.Status == "error" || (r.Status == "failed" && r.FailureCode != "TESTS_FAILED") {
		lines = append(lines, "Execution was cut short. Coverage may be incomplete.")
	}
	if !r.HideDuration && (r.StartedAt == nil || r.FinishedAt == nil) {
		lines = append(lines, "Duration unavailable")
	} else if !r.HideDuration {
		lines = append(lines, fmt.Sprintf("Duration: %.2f seconds", float64(r.DurationMS)/1000))
	}
	if !r.HideSummary {
		lines = append(lines, r.Summary)
	}
	if !r.HideQANotes {
		lines = append(lines, r.QANotes)
	}
	if r.Limitations != "" {
		lines = append(lines, "Limitations: "+r.Limitations)
	}
	if r.Recommendation != "" {
		lines = append(lines, "QA recommendation: "+r.Recommendation)
	}
	if r.ResultsTruncated {
		lines = append(lines, "Result details are truncated.")
	}
	if r.ResultsFiltered {
		lines = append(lines, "Selected results only. Counts cover the full run.")
	}
	for _, result := range r.Results {
		lines = append(lines, result.Status+"   "+result.Title, result.Failure)
	}
	return lines
}
func findingLines(r biz.PublishedFindingReport) []string {
	lines := []string{r.Severity + "   " + r.Status, r.Environment, r.Description}
	for i, step := range r.Steps {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, step))
	}
	if r.Expected != "" {
		lines = append(lines, "Expected: "+r.Expected)
	}
	if r.Actual != "" {
		lines = append(lines, "Actual: "+r.Actual)
	}
	if r.RelatedRun != nil {
		lines = append(lines, "Related run: "+r.RelatedRun.Status, countsLine(r.RelatedRun.Counts))
	}
	return lines
}

func reportPDF(ctx context.Context, store *biz.ArtifactStore, g biz.Gallery, branding biz.ReportBranding, title string, published time.Time, lines []string) ([]byte, error) {
	doc := fpdf.New("P", "mm", "A4", "")
	doc.SetMargins(18, 18, 18)
	doc.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	doc.AddPage()
	doc.SetTextColor(21, 34, 50)
	write := func(text string, size float64) {
		if text == "" {
			return
		}
		doc.SetFont("Go", "", size)
		doc.MultiCell(0, size*0.52, text, "", "L", false)
		doc.Ln(2)
	}
	if encoded, ok := strings.CutPrefix(branding.LogoDataURL, "data:image/png;base64,"); ok {
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, biz.DraftChanged
		}
		opts := fpdf.ImageOptions{ImageType: "PNG"}
		info := doc.RegisterImageOptionsReader("logo", opts, bytes.NewReader(data))
		if info == nil {
			return nil, biz.Unavailable
		}
		w, h := info.Extent()
		scale := min(45/w, 16/h)
		doc.ImageOptions("logo", 18, 18, w*scale, h*scale, false, opts, 0, "")
		doc.SetY(21 + h*scale)
	}
	write(branding.OrganizationName, 13)
	write(title, 20)
	write("Published "+published.UTC().Format(time.RFC3339), 10)
	for _, line := range lines {
		write(line, 11)
	}
	for _, id := range g.Screenshots {
		data, err := readScreenshot(ctx, store, g, &v1.GetSharedTestRunReportRequest{Image: id})
		if err != nil {
			return nil, err
		}
		opts := fpdf.ImageOptions{ImageType: "PNG"}
		info := doc.RegisterImageOptionsReader(id, opts, bytes.NewReader(data))
		if info == nil {
			return nil, biz.Unavailable
		}
		w, h := info.Extent()
		scale := min(174/w, 225/h)
		doc.AddPage()
		doc.ImageOptions(id, 18, 20, w*scale, h*scale, false, opts, 0, "")
		doc.SetY(25 + h*scale)
	}
	write(branding.Footer, 10)
	write(branding.ConfidentialityNotice, 10)
	var buf bytes.Buffer
	err := doc.Output(&buf)
	return buf.Bytes(), err
}
