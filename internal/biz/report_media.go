package biz

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"slices"
	"strings"
	"time"
)

const (
	maxReportScreenshots = 20
	maxReportVideos      = 5
	// maxReportScreenshotSize is the size of a picture that can be redacted.
	maxReportScreenshotSize = 32 << 20
)

// MediaKind is what a selected piece of media shows. Its values are those of
// the artifact kinds.
type MediaKind string

const (
	ScreenshotMedia = MediaKind(ArtifactScreenshot)
	VideoMedia      = MediaKind(ArtifactVideo)
)

// fileName is the name under which a copy of such media is kept: it tells
// nothing about the original.
func (k MediaKind) fileName() string {
	if k == VideoMedia {
		return "recording.webm"
	}
	return "screenshot.png"
}

// ReportMask is a rectangle of a screenshot, in pixels, that nobody is to see.
type ReportMask struct {
	X, Y, Width, Height int
}

// ReportMedia is a screenshot or recording of the evidence selected for a
// report draft.
type ReportMedia struct {
	// EvidenceID is the Verification Attempt that has the media, and ID its
	// supporting file or the Test Artifact that it cites.
	EvidenceID string       `json:"evidenceId"`
	ID         string       `json:"id"`
	Kind       MediaKind    `json:"kind"`
	Masks      []ReportMask `json:"masks,omitempty"`
	ReviewedBy UserRef      `json:"reviewedBy,omitzero"`
	// ReviewedAt is zero until a user confirms the media as it is masked.
	ReviewedAt time.Time `json:"reviewedAt,omitzero"`
}

// MediaCandidate is a screenshot or recording that the evidence of a draft can
// show. Logs, traces, reports and other files are none.
type MediaCandidate struct {
	EvidenceID, ID string
	Kind           MediaKind
	// Name is the file name of the original, for the editor only.
	Name string
	// Available is false for what has expired or was deleted.
	Available bool
	// TestArtifact tells a Test Artifact from a supporting file of the attempt.
	TestArtifact bool
}

// ReportRecords are the Verification Attempts that media comes from.
type ReportRecords interface {
	VerificationAttempts(ctx context.Context, projectID, reviewID string) ([]VerificationAttempt, error)
	EvidenceFile(ctx context.Context, projectID, reviewID, attemptID, id string) (EvidenceFile, error)
}

// mediaCandidates lists the media of the attempts that r selects.
func (uc ReportUsecase) mediaCandidates(ctx context.Context, r AcceptanceReport) ([]MediaCandidate, error) {
	attempts, err := uc.Records.VerificationAttempts(ctx, r.ProjectID, r.ReviewID)
	if err != nil {
		return nil, err
	}
	var candidates []MediaCandidate
	for _, a := range attempts {
		if !slices.Contains(r.EvidenceIDs, a.ID) {
			continue
		}
		for _, f := range a.Files {
			if strings.HasPrefix(f.MediaType, "image/") {
				candidates = append(candidates, MediaCandidate{EvidenceID: a.ID, ID: f.ID, Kind: ScreenshotMedia,
					Name: f.Name, Available: true})
			}
		}
		for _, ref := range a.References {
			kind := MediaKind(ref.Status)
			if ref.Kind != EvidenceTestArtifact || kind != ScreenshotMedia && kind != VideoMedia {
				continue
			}
			artifact, err := uc.Artifacts.Find(ctx, ref.ID)
			if err != nil && !errors.Is(err, NotFound) {
				return nil, err
			}
			candidates = append(candidates, MediaCandidate{EvidenceID: a.ID, ID: ref.ID, Kind: kind, Name: ref.Name,
				TestArtifact: true,
				Available: err == nil && artifact.Owner.Type == TestRunArtifacts &&
					(kind == VideoMedia || artifact.Size <= maxReportScreenshotSize)})
		}
	}
	return candidates, nil
}

func candidateOf(candidates []MediaCandidate, m ReportMedia) (MediaCandidate, bool) {
	i := slices.IndexFunc(candidates, func(c MediaCandidate) bool { return c.ID == m.ID && c.EvidenceID == m.EvidenceID })
	if i < 0 {
		return MediaCandidate{}, false
	}
	return candidates[i], true
}

// openMedia returns the original of c, or NotFound when it is gone.
func (uc ReportUsecase) openMedia(ctx context.Context, r AcceptanceReport, c MediaCandidate) (io.ReadSeekCloser, error) {
	if !c.Available {
		return nil, NotFound
	}
	if !c.TestArtifact {
		file, err := uc.Records.EvidenceFile(ctx, r.ProjectID, r.ReviewID, c.EvidenceID, c.ID)
		if err != nil {
			return nil, err
		}
		return readSeekNopCloser{bytes.NewReader(file.Data)}, nil
	}
	artifact, err := uc.Artifacts.Find(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	_, content, err := uc.Artifacts.Open(ctx, artifact.ID, artifact.Name)
	return content, err
}

type readSeekNopCloser struct{ io.ReadSeeker }

func (readSeekNopCloser) Close() error { return nil }

// renderMedia returns what a recipient gets of m: the masked picture, or the
// recording as it is.
func (uc ReportUsecase) renderMedia(ctx context.Context, r AcceptanceReport, c MediaCandidate, m ReportMedia) (io.ReadSeekCloser, error) {
	original, err := uc.openMedia(ctx, r, c)
	if err != nil || m.Kind == VideoMedia {
		return original, err
	}
	defer original.Close()
	masks := make([]image.Rectangle, len(m.Masks))
	for i, mask := range m.Masks {
		if mask.Width <= 0 || mask.Height <= 0 {
			return nil, DraftChanged
		}
		masks[i] = image.Rect(mask.X, mask.Y, mask.X+mask.Width, mask.Y+mask.Height)
	}
	data, err := MaskImage(original, masks)
	if err != nil {
		return nil, err
	}
	return readSeekNopCloser{bytes.NewReader(data)}, nil
}

// patchMedia applies the media edits of patch to r, whose evidence selection is
// already that of the patch.
func (uc ReportUsecase) patchMedia(ctx context.Context, r *AcceptanceReport, patch ReportPatch, now time.Time) error {
	kept := slices.DeleteFunc(slices.Clone(r.Media), func(m ReportMedia) bool { return !slices.Contains(r.EvidenceIDs, m.EvidenceID) })
	r.Media = append([]ReportMedia{}, kept...)
	if patch.Media == nil && len(patch.ReviewedMediaIDs) == 0 {
		return nil
	}
	candidates, err := uc.mediaCandidates(ctx, *r)
	if err != nil {
		return err
	}
	if patch.Media != nil {
		if r.Media, err = uc.selectMedia(ctx, *r, candidates, *patch.Media); err != nil {
			return err
		}
	}
	for _, id := range patch.ReviewedMediaIDs {
		i := slices.IndexFunc(r.Media, func(m ReportMedia) bool { return m.ID == id })
		if i < 0 {
			return invalidReport("reviewedMediaIds", "Must be selected media")
		}
		if c, ok := candidateOf(candidates, r.Media[i]); !ok || !c.Available {
			return invalidReport("reviewedMediaIds", "Media that is no longer available cannot be reviewed")
		}
		r.Media[i].ReviewedBy, r.Media[i].ReviewedAt = patch.By, now
	}
	return nil
}

// selectMedia returns selected as the media of r. What stays as it was keeps
// its review, even when it has become unavailable.
func (uc ReportUsecase) selectMedia(ctx context.Context, r AcceptanceReport, candidates []MediaCandidate, selected []ReportMedia) ([]ReportMedia, error) {
	out := []ReportMedia{}
	count := map[MediaKind]int{}
	for _, m := range selected {
		if slices.ContainsFunc(out, func(o ReportMedia) bool { return o.ID == m.ID }) {
			return nil, invalidReport("media.items", "Must not repeat media")
		}
		old := slices.IndexFunc(r.Media, func(o ReportMedia) bool {
			return o.ID == m.ID && o.EvidenceID == m.EvidenceID && slices.Equal(o.Masks, m.Masks)
		})
		if old >= 0 {
			m = r.Media[old]
		} else {
			c, ok := candidateOf(candidates, m)
			if !ok || !c.Available {
				return nil, invalidReport("media.items", "Must be available media of the selected evidence")
			}
			m = ReportMedia{EvidenceID: m.EvidenceID, ID: m.ID, Kind: c.Kind, Masks: m.Masks}
			if m.Kind == VideoMedia && len(m.Masks) > 0 {
				return nil, invalidReport("media.items.masks", "A recording cannot be masked")
			}
			if m.Kind == ScreenshotMedia {
				// Rendering proves that the masks fit the picture.
				picture, err := uc.renderMedia(ctx, r, c, m)
				if errors.Is(err, DraftChanged) {
					return nil, invalidReport("media.items.masks", "Must lie within the picture")
				}
				if err != nil {
					return nil, err
				}
				picture.Close()
			}
		}
		count[m.Kind]++
		out = append(out, m)
	}
	if count[ScreenshotMedia] > maxReportScreenshots || count[VideoMedia] > maxReportVideos {
		return nil, invalidReport("media.items", "Must have at most 20 screenshots and 5 videos")
	}
	return out, nil
}

// MediaContent is the bytes of a screenshot or recording.
type MediaContent struct {
	ContentType string
	Data        []byte
}

func readMedia(kind MediaKind, file io.ReadCloser) (MediaContent, error) {
	defer file.Close()
	data, err := io.ReadAll(file)
	return MediaContent{ContentType: contentTypeOf(kind.fileName()), Data: data}, err
}

// Media returns the selected media id of a draft as a recipient would get it.
// testArtifacts says whether the user may read the Test Artifacts of the
// Project.
func (uc ReportUsecase) Media(ctx context.Context, projectID, reportID, id string, testArtifacts bool) (MediaContent, error) {
	r, err := uc.Repo.AcceptanceReport(ctx, projectID, reportID)
	if err != nil {
		return MediaContent{}, err
	}
	i := slices.IndexFunc(r.Media, func(m ReportMedia) bool { return m.ID == id })
	if i < 0 {
		return MediaContent{}, NotFound
	}
	candidates, err := uc.mediaCandidates(ctx, r)
	if err != nil {
		return MediaContent{}, err
	}
	c, ok := candidateOf(candidates, r.Media[i])
	if !ok {
		return MediaContent{}, NotFound
	}
	if c.TestArtifact && !testArtifacts {
		return MediaContent{}, Forbidden
	}
	file, err := uc.renderMedia(ctx, r, c, r.Media[i])
	if err != nil {
		return MediaContent{}, err
	}
	return readMedia(r.Media[i].Kind, file)
}
