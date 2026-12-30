package service

import (
	"context"
	"slices"
	"strconv"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

func (s *ReportService) PreviewReport(ctx context.Context, in *v1.PreviewReportRequest) (*v1.ReportPreview, error) {
	p, err := s.Reports.Preview(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	content, err := decodeEdition(p.View.Content)
	if err != nil {
		return nil, err
	}
	out := &v1.ReportPreview{Content: content, Version: int32(p.Report.Version), Digest: p.Digest,
		Media: previewMediaViews(p.Media), UnavailableMedia: previewMediaViews(p.Unavailable),
		UnreviewedMediaIds: p.Unreviewed, PendingTranslationIds: p.View.PendingTranslationIDs, Ready: p.Ready()}
	for _, c := range p.Candidates {
		out.MediaCandidates = append(out.MediaCandidates, &v1.ReportMediaCandidate{Id: c.ID, EvidenceId: c.EvidenceID,
			Kind: string(c.Kind), Name: c.Name, Available: c.Available})
	}
	for _, i := range p.Issues {
		out.TextIssues = append(out.TextIssues, &v1.ReportTextIssue{Section: i.Section, Blocked: i.Blocked})
	}
	return out, nil
}

func (s *ReportService) GetReportMedia(ctx context.Context, in *v1.GetReportMediaRequest) (*v1.ReportMediaContent, error) {
	m, err := s.Reports.Media(ctx, in.ProjectId, in.Id, in.MediaId, Current(ctx).Profile.May("test_runs:read"))
	if err != nil {
		return nil, err
	}
	return &v1.ReportMediaContent{ContentType: m.ContentType, Data: m.Data}, nil
}

func (s *ReportService) IssueReportEdition(ctx context.Context, in *v1.IssueReportEditionRequest) (*v1.ReportEdition, error) {
	e, err := s.Reports.Issue(ctx, biz.IssueReport{ProjectID: in.ProjectId, ReportID: in.Id, Version: int(in.Version),
		Digest: in.Digest, Reason: in.Reason, AcknowledgedWarnings: in.AcknowledgedWarnings, By: Current(ctx).Profile.Ref(),
		TestArtifacts: Current(ctx).Profile.May("test_runs:read")})
	if err != nil {
		return nil, err
	}
	return editionView(e)
}

func (s *ReportService) ListReportEditions(ctx context.Context, in *v1.ListReportEditionsRequest) (*v1.ListReportEditionsResponse, error) {
	limit := int(in.GetLimit())
	if limit == 0 {
		limit = 20
	}
	editions, total, err := s.Reports.Editions(ctx, in.ProjectId, in.ReviewId, offset(in), limit)
	if err != nil {
		return nil, err
	}
	out := &v1.ListReportEditionsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, e := range editions {
		out.Items = append(out.Items, editionHeader(e))
	}
	return out, nil
}

func (s *ReportService) GetReportEdition(ctx context.Context, in *v1.GetReportEditionRequest) (*v1.ReportEdition, error) {
	e, err := s.Reports.Edition(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return editionView(e)
}

func (s *ReportService) GetReportEditionMedia(ctx context.Context, in *v1.GetReportMediaRequest) (*v1.ReportMediaContent, error) {
	m, err := s.Reports.EditionMedia(ctx, in.ProjectId, in.Id, in.MediaId)
	if err != nil {
		return nil, err
	}
	return &v1.ReportMediaContent{ContentType: m.ContentType, Data: m.Data}, nil
}

func editionHeader(e biz.ReportEdition) *v1.ReportEdition {
	out := &v1.ReportEdition{Id: e.ID, ReviewId: e.ReviewID, ReportId: e.ReportID, Type: string(e.Type),
		Reference: e.Reference, Number: int32(e.Number), Title: e.Title, Language: string(e.Language),
		Template: string(e.Template), Reason: e.Reason, IssuedBy: userRef(e.IssuedBy), IssuedAt: timestamppb.New(e.IssuedAt)}
	for _, m := range e.Media {
		out.Media = append(out.Media, &v1.ReportEditionMedia{Id: m.ID, EvidenceId: m.EvidenceID, Kind: string(m.Kind)})
	}
	return out
}

func editionView(e biz.ReportEdition) (*v1.ReportEdition, error) {
	content, err := decodeEdition(e.Content)
	if err != nil {
		return nil, err
	}
	out := editionHeader(e)
	out.Content = content
	return out, nil
}

func decodeEdition(stored []byte) (*v1.ReportEditionContent, error) {
	out := &v1.ReportEditionContent{}
	// A later version of the API may have dropped a field that was stored.
	return out, protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(stored, out)
}

func previewMediaViews(media []biz.ReportMedia) []*v1.ReportEditionMedia {
	var out []*v1.ReportEditionMedia
	for _, m := range media {
		out = append(out, &v1.ReportEditionMedia{Id: m.ID, EvidenceId: m.EvidenceID, Kind: string(m.Kind)})
	}
	return out
}

func reportMediaViews(media []biz.ReportMedia) []*v1.ReportMedia {
	var out []*v1.ReportMedia
	for _, m := range media {
		view := &v1.ReportMedia{Id: m.ID, EvidenceId: m.EvidenceID, Kind: string(m.Kind)}
		for _, mask := range m.Masks {
			view.Masks = append(view.Masks, &v1.ScreenshotMask{X: int32(mask.X), Y: int32(mask.Y),
				Width: int32(mask.Width), Height: int32(mask.Height)})
		}
		if !m.ReviewedAt.IsZero() {
			view.ReviewedBy, view.ReviewedAt = userRef(m.ReviewedBy), timestamppb.New(m.ReviewedAt)
		}
		out = append(out, view)
	}
	return out
}

func mediaSelection(in *v1.ReportMediaSelection) []biz.ReportMedia {
	out := []biz.ReportMedia{}
	for _, item := range in.Items {
		m := biz.ReportMedia{EvidenceID: item.EvidenceId, ID: item.Id}
		for _, mask := range item.Masks {
			m.Masks = append(m.Masks, biz.ReportMask{X: int(mask.GetX()), Y: int(mask.GetY()),
				Width: int(mask.GetWidth()), Height: int(mask.GetHeight())})
		}
		out = append(out, m)
	}
	return out
}

// ReportRecipient is biz.ReportUsecase.Recipient.
func ReportRecipient(r biz.AcceptanceReport) (biz.RecipientView, error) {
	view, err := reportView(r, r.Template, r.Language)
	if err != nil {
		return biz.RecipientView{}, err
	}
	content := &v1.ReportEditionContent{Type: view.Type, Template: view.Template, Language: view.Language,
		Title: view.LocalizedTitle, Commentary: view.LocalizedCommentary, Content: view.Content,
		OmittedSections: view.OmittedSections}
	out := biz.RecipientView{Title: view.LocalizedTitle, Texts: map[string]string{},
		PendingTranslationIDs: slices.Clone(view.Publication.PendingTranslationIds)}
	for _, e := range view.Content.Evidence {
		out.EvidenceIDs = append(out.EvidenceIDs, e.Id)
	}
	collectTexts(content.ProtoReflect(), "", out.Texts)
	if out.Content, err = protojson.Marshal(content); err != nil {
		return biz.RecipientView{}, err
	}
	out.Canonical, err = proto.MarshalOptions{Deterministic: true}.Marshal(content)
	return out, err
}

// personNames are the string fields of a report that name people.
var personNames = map[protoreflect.Name]bool{"decision_maker": true, "owner": true}

// collectTexts adds to texts every string of m that a person wrote, by its
// path, such as content.evidence[0].observation.
func collectTexts(m protoreflect.Message, path string, texts map[string]string) {
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		field := fields.Get(i)
		if !m.Has(field) {
			continue
		}
		name := path + field.JSONName()
		add := func(value protoreflect.Value, name string) {
			switch {
			case field.Kind() == protoreflect.MessageKind:
				collectTexts(value.Message(), name+".", texts)
			case field.Kind() == protoreflect.StringKind && (businessTexts[field.Name()] || personNames[field.Name()]):
				texts[name] = value.String()
			}
		}
		if field.IsList() {
			list := m.Get(field).List()
			for j := range list.Len() {
				add(list.Get(j), name+"["+strconv.Itoa(j)+"]")
			}
			continue
		}
		add(m.Get(field), name)
	}
}
