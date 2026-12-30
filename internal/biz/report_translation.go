package biz

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// maxReportTranslation is the length of a translation, in characters: that of
// the longest source text, with room for a longer language.
// acceptance_report.proto repeats it.
const maxReportTranslation = 2 * maxReportCommentary

// ReportLanguage is the language a report is read in, whatever that of the
// dashboard.
type ReportLanguage string

const (
	ReportEnglish    ReportLanguage = "en"
	ReportIndonesian ReportLanguage = "id"
)

// TranslationOrigin is who wrote a translation first.
type TranslationOrigin string

const (
	MachineTranslation TranslationOrigin = "machine"
	HumanTranslation   TranslationOrigin = "human"
)

// ReportTranslation renders one business text of a report in a language. It
// belongs to Source as written: a changed text has no translation or review.
type ReportTranslation struct {
	Language ReportLanguage `json:"language"`
	Source   string         `json:"source"`
	Text     string         `json:"text"`
	// Origin stays machine when a user corrects the text.
	Origin     TranslationOrigin `json:"origin"`
	ReviewedBy UserRef           `json:"reviewedBy,omitzero"`
	// ReviewedAt is zero until a user approves Text.
	ReviewedAt time.Time `json:"reviewedAt,omitzero"`
}

// ReviewRequired reports whether a user still has to read a machine
// translation as it now reads.
func (t ReportTranslation) ReviewRequired() bool {
	return t.Origin == MachineTranslation && t.ReviewedAt.IsZero()
}

// TranslationID names a source text in a report.
func TranslationID(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:16])
}

// Translation returns the translation of source into language, if any.
func (r AcceptanceReport) Translation(language ReportLanguage, source string) (ReportTranslation, bool) {
	if i := r.translationIndex(language, source); i >= 0 {
		return r.Translations[i], true
	}
	return ReportTranslation{}, false
}

func (r AcceptanceReport) translationIndex(language ReportLanguage, source string) int {
	return slices.IndexFunc(r.Translations, func(t ReportTranslation) bool { return t.Language == language && t.Source == source })
}

// translate records text as the translation of source, or removes it when text
// is empty. A new text loses its review and keeps who wrote it first; origin is
// that of a text without one.
func (r *AcceptanceReport) translate(language ReportLanguage, source, text string, origin TranslationOrigin) (changed bool) {
	i := r.translationIndex(language, source)
	switch {
	case i < 0 && text == "":
		return false
	case i < 0:
		r.Translations = append(r.Translations, ReportTranslation{Language: language, Source: source, Text: text, Origin: origin})
	case text == "":
		r.Translations = slices.Delete(r.Translations, i, i+1)
	case r.Translations[i].Text == text:
		return false
	default:
		t := &r.Translations[i]
		t.Text, t.ReviewedBy, t.ReviewedAt = text, UserRef{}, time.Time{}
	}
	return true
}

func cleanTranslation(text string) (string, error) {
	text = strings.TrimSpace(cleanText(text))
	if utf8.RuneCountInString(text) > maxReportTranslation {
		return "", invalidReport("translations.edits.text", "Must have at most 8000 characters")
	}
	return text, nil
}

// TranslationPatch corrects and approves translations of one language.
type TranslationPatch struct {
	Language ReportLanguage
	Edits    []TranslationEdit
	// ReviewedIDs are approved as they read after Edits.
	ReviewedIDs []string
}

// TranslationEdit sets the translation of the source text ID; an empty Text
// removes it.
type TranslationEdit struct{ ID, Text string }

// patchTranslations applies patch for the user by. sources are the texts the
// report has now, by TranslationID.
func (r *AcceptanceReport) patchTranslations(patch TranslationPatch, sources map[string]string, by UserRef, now time.Time) error {
	for _, e := range patch.Edits {
		source, ok := sources[e.ID]
		if !ok {
			return invalidReport("translations.edits.id", "Must be a text of the report")
		}
		text, err := cleanTranslation(e.Text)
		if err != nil {
			return err
		}
		r.translate(patch.Language, source, text, HumanTranslation)
	}
	for _, id := range patch.ReviewedIDs {
		source, ok := sources[id]
		i := r.translationIndex(patch.Language, source)
		if !ok || i < 0 {
			return invalidReport("translations.reviewedIds", "Must be translated texts of the report")
		}
		r.Translations[i].ReviewedBy, r.Translations[i].ReviewedAt = by, now
	}
	return nil
}

// sources are the texts of r that can be translated, by TranslationID, and
// their ids in the order of the report.
func (uc ReportUsecase) sources(r AcceptanceReport) (map[string]string, []string, error) {
	texts, err := uc.Texts(r)
	if err != nil {
		return nil, nil, err
	}
	sources := make(map[string]string, len(texts))
	ids := make([]string, 0, len(texts))
	for _, text := range texts {
		id := TranslationID(text)
		if _, seen := sources[id]; !seen {
			sources[id] = text
			ids = append(ids, id)
		}
	}
	return sources, ids, nil
}
