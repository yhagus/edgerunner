package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type acceptanceReportEdition struct {
	ID, ProjectID, ReviewID, ReportID string
	Type                              biz.ReportType
	Number                            int
	Reference, Title                  string
	Language                          biz.ReportLanguage
	Template                          biz.ReportTemplate
	Reason                            string
	Content                           string
	Media                             []biz.EditionMedia `gorm:"serializer:json"`
	Digest                            string
	IssuedBy                          *string
	IssuedByName                      string
	IssuedAt                          time.Time
}

func (row acceptanceReportEdition) edition() biz.ReportEdition {
	return biz.ReportEdition{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, ReportID: row.ReportID,
		Type: row.Type, Number: row.Number, Reference: row.Reference, Title: row.Title, Language: row.Language,
		Template: row.Template, Reason: row.Reason, Content: []byte(row.Content), Media: row.Media, Digest: row.Digest,
		IssuedBy: biz.UserRef{ID: value(row.IssuedBy), Name: row.IssuedByName}, IssuedAt: row.IssuedAt}
}

// acceptanceReportReference is the permanent reference of the Acceptance Report
// of a review.
type acceptanceReportReference struct {
	ProjectID, ReviewID string
	Sequence            int
}

// InsertReportEdition implements biz.ReportEditionRepo.
func (s *Store) InsertReportEdition(ctx context.Context, e biz.ReportEdition, draftVersion int) (biz.ReportEdition, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Holding the Project numbers its editions one at a time; holding the
		// draft keeps it as it was approved.
		var held project
		if err := tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Select("id").Where("id = ?", e.ProjectID).
			Take(&held).Error; err != nil {
			return err
		}
		var draft acceptanceReport
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("project_id = ? AND id = ? AND version = ?", e.ProjectID, e.ReportID, draftVersion).Take(&draft).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.AcceptanceReportChanged
		}
		if err != nil {
			return err
		}
		series := tx.Where("project_id = ? AND type = ?", e.ProjectID, e.Type)
		if e.Type == biz.AcceptanceAccount {
			series = series.Where("review_id = ?", e.ReviewID)
			if e.Reference, err = reportReference(tx, e.ProjectID, e.ReviewID); err != nil {
				return err
			}
		} else {
			series = series.Where("report_id = ?", e.ReportID)
		}
		var latest acceptanceReportEdition
		err = series.Select("number", "digest").Order("number DESC").Take(&latest).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if latest.Digest == e.Digest {
			return biz.AcceptanceReportIssued
		}
		e.Number = latest.Number + 1
		return tx.Create(&acceptanceReportEdition{ID: e.ID, ProjectID: e.ProjectID, ReviewID: e.ReviewID,
			ReportID: e.ReportID, Type: e.Type, Number: e.Number, Reference: e.Reference, Title: e.Title,
			Language: e.Language, Template: e.Template, Reason: e.Reason, Content: string(e.Content), Media: e.Media,
			Digest: e.Digest, IssuedBy: optional(e.IssuedBy.ID), IssuedByName: e.IssuedBy.Name, IssuedAt: e.IssuedAt}).Error
	})
	return e, err
}

// reportReference returns the reference of the Acceptance Report of a review,
// allocating the next of the Project for the first. The caller holds the
// Project.
func reportReference(tx *gorm.DB, projectID, reviewID string) (string, error) {
	var row acceptanceReportReference
	err := tx.Where("project_id = ? AND review_id = ?", projectID, reviewID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row = acceptanceReportReference{ProjectID: projectID, ReviewID: reviewID}
		err = tx.Model(&acceptanceReportReference{}).Where("project_id = ?", projectID).
			Select("coalesce(max(sequence), 0) + 1").Scan(&row.Sequence).Error
		if err == nil {
			err = tx.Create(&row).Error
		}
	}
	return fmt.Sprintf("AR-%04d", row.Sequence), err
}

// ReportEdition implements biz.ReportEditionRepo.
func (s *Store) ReportEdition(ctx context.Context, projectID, id string) (biz.ReportEdition, error) {
	var row acceptanceReportEdition
	err := s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.ReportEdition{}, biz.NotFound
	}
	return row.edition(), err
}

// ReportEditions implements biz.ReportEditionRepo.
func (s *Store) ReportEditions(ctx context.Context, projectID, reviewID string, offset, limit int) ([]biz.ReportEdition, int, error) {
	query := s.db.WithContext(ctx).Model(&acceptanceReportEdition{}).Where("project_id = ?", projectID)
	if reviewID != "" {
		query = query.Where("review_id = ?", reviewID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []acceptanceReportEdition
	if err := query.Omit("content").Order("issued_at DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	editions := make([]biz.ReportEdition, len(rows))
	for i, row := range rows {
		editions[i] = row.edition()
	}
	return editions, int(total), nil
}

// expireReportEditionArtifacts stops serving the media of the editions of a
// Project. It belongs into the transaction that deletes the Project.
func expireReportEditionArtifacts(tx *gorm.DB, projectID string) error {
	editions := tx.Model(&acceptanceReportEdition{}).Select("id").Where("project_id = ?", projectID)
	return tx.Model(&artifact{}).Where("owner_type = ? AND owner_id IN (?)", biz.ReportEditionArtifacts, editions).
		Update("expires_at", time.Now().UTC()).Error
}
