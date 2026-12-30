package biz

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ReportEditionArtifacts is the owner type of the media that an edition keeps,
// apart from its originals and any retention.
const ReportEditionArtifacts = "report_edition"

// maxEditionReason is the length of the reason of an edition, in characters.
// acceptance_report.proto repeats it.
const maxEditionReason = 1000

// RecipientView is what a recipient of a draft would read, in the language and
// template of the draft.
type RecipientView struct {
	// Content is what an edition keeps, and Canonical the same as bytes that
	// are equal for equal content.
	Content, Canonical []byte
	// Title is that of Content.
	Title string
	// Texts are what people wrote, by where they are, as they would be shown.
	Texts map[string]string
	// EvidenceIDs are the Verification Attempts shown.
	EvidenceIDs []string
	// PendingTranslationIDs are machine translations that no one has reviewed.
	PendingTranslationIDs []string
}

// ReportPreview is the edition that issuing a draft now would make, and what
// still keeps it from being issued.
type ReportPreview struct {
	Report AcceptanceReport
	View   RecipientView
	// Media is the selected media of the evidence that the view shows.
	Media      []ReportMedia
	Candidates []MediaCandidate
	Issues     []PublicationTextIssue
	// Unavailable is selected media that is gone, Unreviewed the ids of that
	// which no one has confirmed as it is.
	Unavailable []ReportMedia
	Unreviewed  []string
	// Digest names the content and the media, masks included.
	Digest string
}

// blocker names what keeps p from being issued, whatever is acknowledged.
func (p ReportPreview) blocker() error {
	switch {
	case slices.ContainsFunc(p.Issues, func(i PublicationTextIssue) bool { return i.Blocked }):
		return invalidReport("text", "Must hold no secrets, credentials or URLs")
	case len(p.Unavailable) > 0:
		return invalidReport("media", "Replace or omit the media that is no longer available")
	case len(p.Unreviewed) > 0:
		return invalidReport("media", "Review every screenshot and recording")
	case len(p.View.PendingTranslationIDs) > 0:
		return invalidReport("translations", "Review every machine translation")
	}
	return nil
}

// Ready reports whether at most unacknowledged warnings keep p from being
// issued.
func (p ReportPreview) Ready() bool { return p.blocker() == nil }

// Preview returns the edition that issuing the draft now would make.
func (uc ReportUsecase) Preview(ctx context.Context, projectID, id string) (ReportPreview, error) {
	r, err := uc.Repo.AcceptanceReport(ctx, projectID, id)
	if err != nil {
		return ReportPreview{}, err
	}
	return uc.preview(ctx, r)
}

func (uc ReportUsecase) preview(ctx context.Context, r AcceptanceReport) (ReportPreview, error) {
	p := ReportPreview{Report: r}
	var err error
	if p.View, err = uc.Recipient(r); err != nil {
		return p, err
	}
	if p.Candidates, err = uc.mediaCandidates(ctx, r); err != nil {
		return p, err
	}
	for _, m := range r.Media {
		if !slices.Contains(p.View.EvidenceIDs, m.EvidenceID) {
			continue
		}
		p.Media = append(p.Media, m)
		if c, ok := candidateOf(p.Candidates, m); !ok || !c.Available {
			p.Unavailable = append(p.Unavailable, m)
		} else if m.ReviewedAt.IsZero() {
			p.Unreviewed = append(p.Unreviewed, m.ID)
		}
	}
	if p.Issues, err = uc.Text.CheckFields(ctx, r.ProjectID, p.View.Texts); err != nil {
		return p, err
	}
	p.Digest, err = editionDigest(p.View.Canonical, p.Media)
	return p, err
}

func editionDigest(content []byte, media []ReportMedia) (string, error) {
	shown := slices.Clone(media)
	for i := range shown {
		shown[i].ReviewedBy, shown[i].ReviewedAt = UserRef{}, time.Time{}
	}
	encoded, err := json.Marshal(shown)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	sum.Write(content)
	sum.Write(encoded)
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// ReportEdition is an issued edition of a report. It never changes.
type ReportEdition struct {
	ID, ProjectID, ReviewID, ReportID string
	Type                              ReportType
	// Reference is that of the Acceptance Report of the review, and empty for a
	// progress report. Number counts its editions, or those of a progress
	// report draft, from 1.
	Reference string
	Number    int
	Title     string
	Language  ReportLanguage
	Template  ReportTemplate
	Reason    string
	// Content is the RecipientView.Content that was approved.
	Content  []byte
	Media    []EditionMedia
	Digest   string
	IssuedBy UserRef
	IssuedAt time.Time
}

// EditionMedia is a screenshot or recording of an edition.
type EditionMedia struct {
	ID         string    `json:"id"`
	EvidenceID string    `json:"evidenceId"`
	Kind       MediaKind `json:"kind"`
	// ArtifactID is the copy that the edition keeps.
	ArtifactID string `json:"artifactId"`
}

// ReportEditionRepo stores editions. It has no way to change one. What belongs
// to another Project is NotFound.
type ReportEditionRepo interface {
	// InsertReportEdition stores e under the next number, allocating the
	// reference of an Acceptance Report first, and returns both in e. It returns
	// AcceptanceReportChanged when the draft is no longer in draftVersion, and
	// AcceptanceReportIssued when the latest edition has the Digest of e.
	InsertReportEdition(ctx context.Context, e ReportEdition, draftVersion int) (ReportEdition, error)
	ReportEdition(ctx context.Context, projectID, id string) (ReportEdition, error)
	// ReportEditions returns a page of the editions of a Project, or of one
	// review, without their Content, the latest issued first, with the number
	// of all.
	ReportEditions(ctx context.Context, projectID, reviewID string, offset, limit int) ([]ReportEdition, int, error)
}

// IssueReport asks to issue what a preview showed.
type IssueReport struct {
	ProjectID, ReportID string
	// Version and Digest are those of the preview that the user approves.
	Version int
	Digest  string
	Reason  string
	// AcknowledgedWarnings are the sections of the warnings that the user has
	// reviewed.
	AcknowledgedWarnings []string
	By                   UserRef
	// TestArtifacts is whether By may read Test Runs, whose media the edition
	// would copy.
	TestArtifacts bool
}

// Issue keeps the approved content of a draft as an edition, with copies of its
// media. It returns Forbidden for media of a Test Run without TestArtifacts.
func (uc ReportUsecase) Issue(ctx context.Context, in IssueReport) (_ ReportEdition, err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditAcceptanceReportIssue, TargetAcceptanceReport, in.ProjectID, in.ReportID), err)
	}()
	reason := strings.TrimSpace(cleanText(in.Reason))
	if reason == "" || utf8.RuneCountInString(reason) > maxEditionReason {
		return ReportEdition{}, invalidReport("reason", "Must have 1 to 1000 characters")
	}
	p, err := uc.Preview(ctx, in.ProjectID, in.ReportID)
	if err != nil {
		return ReportEdition{}, err
	}
	if p.Report.Version != in.Version || p.Digest != in.Digest {
		return ReportEdition{}, AcceptanceReportChanged
	}
	if err := p.blocker(); err != nil {
		return ReportEdition{}, err
	}
	for _, issue := range p.Issues {
		if !slices.Contains(in.AcknowledgedWarnings, issue.Section) {
			return ReportEdition{}, invalidReport("acknowledgedWarnings", "Review every warning")
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return ReportEdition{}, err
	}
	r := p.Report
	e := ReportEdition{ID: id.String(), ProjectID: r.ProjectID, ReviewID: r.ReviewID, ReportID: r.ID, Type: r.Type,
		Title: p.View.Title, Language: r.Language, Template: r.Template, Reason: reason, Content: p.View.Content,
		Media: []EditionMedia{}, Digest: p.Digest, IssuedBy: in.By, IssuedAt: databaseNow()}
	defer func() {
		if err != nil {
			uc.discardMedia(context.WithoutCancel(ctx), e.Media)
		}
	}()
	for _, m := range p.Media {
		copied, err := uc.copyMedia(ctx, p, m, e.ID, in.TestArtifacts)
		if err != nil {
			return ReportEdition{}, err
		}
		e.Media = append(e.Media, copied)
	}
	issued, err := uc.Repo.InsertReportEdition(ctx, e, r.Version)
	if err != nil {
		return ReportEdition{}, err
	}
	return issued, nil
}

func (uc ReportUsecase) copyMedia(ctx context.Context, p ReportPreview, m ReportMedia, editionID string, testArtifacts bool) (EditionMedia, error) {
	c, _ := candidateOf(p.Candidates, m)
	if c.TestArtifact && !testArtifacts {
		return EditionMedia{}, Forbidden
	}
	file, err := uc.renderMedia(ctx, p.Report, c, m)
	if errors.Is(err, NotFound) {
		return EditionMedia{}, invalidReport("media", "Replace or omit the media that is no longer available")
	}
	if err != nil {
		return EditionMedia{}, err
	}
	defer file.Close()
	stored, err := uc.Artifacts.Put(ctx, NewArtifact{Kind: ArtifactKind(m.Kind), Name: m.Kind.fileName(), Keep: true,
		Owner: ArtifactOwner{Type: ReportEditionArtifacts, ID: editionID}}, file)
	if err != nil {
		return EditionMedia{}, fmt.Errorf("copy report media: %w", err)
	}
	return EditionMedia{ID: m.ID, EvidenceID: m.EvidenceID, Kind: m.Kind, ArtifactID: stored.ID}, nil
}

func (uc ReportUsecase) discardMedia(ctx context.Context, media []EditionMedia) {
	for _, m := range media {
		// Retention retries what this leaves.
		_ = uc.Artifacts.Delete(ctx, m.ArtifactID)
	}
}

// Edition returns an issued edition.
func (uc ReportUsecase) Edition(ctx context.Context, projectID, id string) (ReportEdition, error) {
	return uc.Repo.ReportEdition(ctx, projectID, id)
}

// Editions is ReportEditionRepo.ReportEditions; an empty reviewID lists all of
// the Project's.
func (uc ReportUsecase) Editions(ctx context.Context, projectID, reviewID string, offset, limit int) ([]ReportEdition, int, error) {
	if reviewID != "" && uuid.Validate(reviewID) != nil {
		return nil, 0, invalidReport("reviewId", "Must be a UUID")
	}
	return uc.Repo.ReportEditions(ctx, projectID, reviewID, offset, limit)
}

// EditionMedia returns the copy of the media id that an edition keeps.
func (uc ReportUsecase) EditionMedia(ctx context.Context, projectID, editionID, id string) (MediaContent, error) {
	e, err := uc.Repo.ReportEdition(ctx, projectID, editionID)
	if err != nil {
		return MediaContent{}, err
	}
	i := slices.IndexFunc(e.Media, func(m EditionMedia) bool { return m.ID == id })
	if i < 0 {
		return MediaContent{}, NotFound
	}
	_, file, err := uc.Artifacts.Open(ctx, e.Media[i].ArtifactID, e.Media[i].Kind.fileName())
	if err != nil {
		return MediaContent{}, err
	}
	return readMedia(e.Media[i].Kind, file)
}
