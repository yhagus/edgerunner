package service

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"slices"

	"github.com/google/uuid"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

func evidenceReview(e *v1.ScreenshotSelection, branding *v1.ReportBranding) (string, error) {
	if branding == nil {
		branding = &v1.ReportBranding{}
	}
	if len(e.GetVideos()) > 0 && (!e.Confirmed || !slices.Equal(e.Videos, e.ReviewedVideos) || len(e.Videos) > 5) {
		return "", biz.DraftChanged
	}
	if len(e.GetImages()) == 0 && len(e.GetVideos()) == 0 && !e.GetPdf() {
		if branding.GetOrganizationName() == "" && branding.GetAccentColor() == "" && branding.GetFooter() == "" && branding.GetConfidentialityNotice() == "" && branding.GetLogoDataUrl() == "" {
			return "", nil
		}
		e = nil
	} else if len(e.Images) > 0 && (!e.Confirmed || len(e.Images) > 20) {
		return "", biz.DraftChanged
	}
	data, err := json.Marshal(struct {
		Evidence *v1.ScreenshotSelection
		Branding *v1.ReportBranding
	}{e, branding})
	return string(data), err
}

func prepareGallery(ctx context.Context, store *biz.ArtifactStore, runID, owner string, selection *v1.ScreenshotSelection, project biz.Project) (biz.PreparedGallery, error) {
	var out biz.PreparedGallery
	policy := project.SharingSettings
	review, err := evidenceReview(selection, brandingView(project.ReportBranding))
	out.Review = review
	if err != nil || selection == nil {
		return out, err
	}
	if !policy.AllowEvidence && (len(selection.Images)+len(selection.Videos) > 0) || (selection.Downloads || selection.VideoDownloads || selection.Pdf) && !policy.AllowDownloads {
		return out, biz.Forbidden
	}
	if selection.Pdf {
		out.PDF = uuid.NewString()
	}
	out.ScreenshotDownloads = selection.Downloads && len(selection.Images) > 0
	out.VideoDownloads = selection.VideoDownloads && len(selection.Videos) > 0
	for _, id := range selection.Videos {
		a, err := store.Find(ctx, id)
		if err != nil || a.Kind != biz.ArtifactVideo || a.Owner.Type != biz.TestRunArtifacts || a.Owner.ID != runID {
			return out, biz.DraftChanged
		}
		_, file, err := store.Open(ctx, a.ID, a.Name)
		if err != nil {
			return out, biz.DraftChanged
		}
		recording, err := store.Put(ctx, biz.NewArtifact{Kind: biz.ArtifactVideo, Name: "recording.webm", Owner: biz.ArtifactOwner{Type: "shared_report", ID: owner}}, file)
		file.Close()
		if err != nil {
			return out, err
		}
		out.Videos = append(out.Videos, recording.ID)
		out.Originals = append(out.Originals, a.ID)
	}
	for _, item := range selection.Images {
		a, err := store.Find(ctx, item.GetId())
		if err != nil || a.Kind != biz.ArtifactScreenshot || a.Owner.Type != biz.TestRunArtifacts || a.Owner.ID != runID || a.Size > 32<<20 {
			return out, biz.DraftChanged
		}
		data, err := redactScreenshot(ctx, store, a, item.Masks)
		if err != nil {
			return out, err
		}
		copy, err := store.Put(ctx, biz.NewArtifact{Kind: biz.ArtifactScreenshot, Name: "screenshot.png", Owner: biz.ArtifactOwner{Type: "shared_report", ID: owner}}, bytes.NewReader(data))
		if err != nil {
			return out, err
		}
		out.Screenshots = append(out.Screenshots, copy.ID)
		out.Originals = append(out.Originals, a.ID)
	}
	return out, nil
}

func redactScreenshot(ctx context.Context, store *biz.ArtifactStore, a biz.Artifact, masks []*v1.ScreenshotMask) ([]byte, error) {
	_, file, err := store.Open(ctx, a.ID, a.Name)
	if err != nil {
		return nil, biz.DraftChanged
	}
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err != nil || int64(config.Width)*int64(config.Height) > 24000000 || len(masks) > 100 {
		return nil, biz.DraftChanged
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(file)
	if err != nil {
		return nil, biz.DraftChanged
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	for _, m := range masks {
		if m == nil || m.Width <= 0 || m.Height <= 0 {
			return nil, biz.DraftChanged
		}
		r := image.Rect(int(m.X), int(m.Y), int(m.X)+int(m.Width), int(m.Y)+int(m.Height))
		if !r.In(dst.Bounds()) {
			return nil, biz.DraftChanged
		}
		draw.Draw(dst, r, image.Black, image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, dst)
	return buf.Bytes(), err
}

func readScreenshot(ctx context.Context, store *biz.ArtifactStore, g biz.Gallery, in *v1.GetSharedTestRunReportRequest) ([]byte, error) {
	if !slices.Contains(g.Screenshots, in.Image) || in.Download && !g.ScreenshotDownloads {
		return nil, biz.NotFound
	}
	a, file, err := store.Open(ctx, in.Image, "screenshot.png")
	if err != nil {
		return nil, biz.NotFound
	}
	defer file.Close()
	if a.Owner.Type != "shared_report" {
		return nil, biz.NotFound
	}
	return io.ReadAll(file)
}

func discardGallery(ctx context.Context, store *biz.ArtifactStore, g biz.PreparedGallery) {
	for _, id := range g.Files() {
		_ = store.Delete(ctx, id)
	}
}

func previousEvidence(review string) *v1.ScreenshotSelection {
	var saved struct{ Evidence *v1.ScreenshotSelection }
	if review == "" || json.Unmarshal([]byte(review), &saved) != nil || saved.Evidence == nil {
		return nil
	}
	saved.Evidence.Confirmed = false
	saved.Evidence.ReviewedVideos = nil
	return saved.Evidence
}

func auditDownloadPermission(ctx context.Context, auth *biz.AuthUsecase, previous, current biz.DownloadPermissions, projectID, id, target string) {
	if previous == current {
		return
	}
	if target != "" {
		id = target
	}
	auth.Audit.Result(ctx, biz.AuditEvent{Action: "share_link.download_change", TargetType: "share_link", TargetID: id, Details: map[string]any{"project_id": projectID, "screenshots": current.Screenshots, "videos": current.Videos, "pdf": current.PDF}}, nil)
}

// Autosave never carries a confirmation across edits or browser sessions.
func workingEvidence(selection *v1.ScreenshotSelection) string {
	if selection == nil {
		return ""
	}
	selection.Confirmed = false
	selection.ReviewedVideos = nil
	data, _ := json.Marshal(struct{ Evidence *v1.ScreenshotSelection }{selection})
	return string(data)
}
