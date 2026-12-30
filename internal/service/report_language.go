package service

import (
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// businessTexts are the string fields of a report that people wrote about the
// delivery. All others are references, names of people, codes or figures, which
// no language changes.
var businessTexts = map[protoreflect.Name]bool{
	"business_area_name": true, "business_impact": true, "commitment": true, "criterion_text": true,
	"description": true, "exclusions": true, "next_actions": true, "observation": true, "original_exclusions": true,
	"phase": true, "reason": true, "review_name": true, "review_names": true, "risks": true, "summary": true,
	"text": true, "title": true,
}

// mapBusinessTexts replaces every business text of m, in the order of the
// fields, by what f returns for it.
func mapBusinessTexts(m protoreflect.Message, f func(string) string) {
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		field := fields.Get(i)
		if !m.Has(field) {
			continue
		}
		isMessage := field.Kind() == protoreflect.MessageKind
		isText := field.Kind() == protoreflect.StringKind && businessTexts[field.Name()]
		switch value := m.Get(field); {
		case field.IsList():
			list := value.List()
			for j := range list.Len() {
				if isMessage {
					mapBusinessTexts(list.Get(j).Message(), f)
				} else if isText && list.Get(j).String() != "" {
					list.Set(j, protoreflect.ValueOfString(f(list.Get(j).String())))
				}
			}
		case isMessage:
			mapBusinessTexts(value.Message(), f)
		case isText:
			m.Set(field, protoreflect.ValueOfString(f(value.String())))
		}
	}
}

// localizeReport puts the texts of out, a view of r, into language and says
// which translations still keep it from publication.
func localizeReport(out *v1.AcceptanceReport, r biz.AcceptanceReport, language biz.ReportLanguage) {
	out.Language = string(language)
	out.Publication = &v1.ReportPublication{}
	texts := map[string]string{}
	// ownTitle is the default title in the language viewed, when the draft has
	// the default one.
	var ownTitle string
	if biz.IsDefaultReportTitle(r.Title, out.Content.GetReviewName(), r.Type) {
		ownTitle = biz.DefaultReportTitle(out.Content.GetReviewName(), r.Type, language)
	}
	localize := func(source string) string {
		text, seen := texts[source]
		if seen {
			return text
		}
		entry := &v1.ReportTranslation{Id: biz.TranslationID(source), Source: source}
		text = source
		if t, ok := r.Translation(language, source); !ok {
			switch {
			case source == r.Title && ownTitle != "":
				text = ownTitle
			// The records are kept in English.
			case language != biz.ReportEnglish:
				out.Publication.Untranslated++
			}
		} else {
			text, entry.Text, entry.Origin, entry.ReviewRequired = t.Text, t.Text, string(t.Origin), t.ReviewRequired()
			if !t.ReviewedAt.IsZero() {
				entry.ReviewedBy, entry.ReviewedAt = userRef(t.ReviewedBy), timestamppb.New(t.ReviewedAt)
			}
			if entry.ReviewRequired {
				out.Publication.PendingTranslationIds = append(out.Publication.PendingTranslationIds, entry.Id)
			}
		}
		texts[source] = text
		out.Translations = append(out.Translations, entry)
		return text
	}
	out.LocalizedTitle = localize(r.Title)
	out.LocalizedCommentary = commentaryView(r.Commentary)
	mapBusinessTexts(out.LocalizedCommentary.ProtoReflect(), localize)
	mapBusinessTexts(out.Content.ProtoReflect(), localize)
	out.Publication.Ready = len(out.Publication.PendingTranslationIds) == 0
}

// ReportTexts is biz.ReportUsecase.Texts.
func ReportTexts(r biz.AcceptanceReport) ([]string, error) {
	snapshot, err := decodeSnapshot(r.Snapshot)
	if err != nil {
		return nil, err
	}
	snapshot.Content.Evidence = snapshot.EvidenceCandidates
	texts := []string{r.Title}
	collect := func(text string) string {
		texts = append(texts, text)
		return text
	}
	mapBusinessTexts(commentaryView(r.Commentary).ProtoReflect(), collect)
	mapBusinessTexts(snapshot.Content.ProtoReflect(), collect)
	return texts, nil
}
