package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type acceptanceReport struct {
	ID, ProjectID, ReviewID   string
	Type                      biz.ReportType
	Template                  biz.ReportTemplate
	Title                     string
	Commentary, Suggestions   biz.ReportCommentary `gorm:"serializer:json"`
	EvidenceIDs, CandidateIDs []string             `gorm:"serializer:json"`
	Snapshot                  string
	Media                     []biz.ReportMedia `gorm:"serializer:json"`
	Language                  biz.ReportLanguage
	Translations              []biz.ReportTranslation `gorm:"serializer:json"`
	PreviousReportID          *string
	EffectiveAt               time.Time
	ScheduleID                *string
	ScheduledFor              *time.Time
	Version                   int
	CreatedBy                 *string
	CreatedByName             string
	CreatedAt, UpdatedAt      time.Time
}

func (row acceptanceReport) report() biz.AcceptanceReport {
	var scheduledFor time.Time
	if row.ScheduledFor != nil {
		scheduledFor = *row.ScheduledFor
	}
	return biz.AcceptanceReport{ScheduleID: value(row.ScheduleID), ScheduledFor: scheduledFor, ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, Type: row.Type,
		Template: row.Template, Title: row.Title, Commentary: row.Commentary, Suggestions: row.Suggestions,
		EvidenceIDs: row.EvidenceIDs, CandidateIDs: row.CandidateIDs, Snapshot: []byte(row.Snapshot), Media: row.Media,
		Language: row.Language, Translations: row.Translations,
		PreviousID: value(row.PreviousReportID), EffectiveAt: row.EffectiveAt, Version: row.Version,
		CreatedBy: biz.UserRef{ID: value(row.CreatedBy), Name: row.CreatedByName}, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
}

// InsertAcceptanceReport implements biz.AcceptanceReportRepo.
func (s *Store) InsertAcceptanceReport(ctx context.Context, r biz.AcceptanceReport) error {
	row := acceptanceReport{ID: r.ID, ProjectID: r.ProjectID, ReviewID: r.ReviewID,
		Type: r.Type, Template: r.Template, Title: r.Title, Commentary: r.Commentary, Suggestions: r.Suggestions,
		EvidenceIDs: r.EvidenceIDs, CandidateIDs: r.CandidateIDs, Snapshot: string(r.Snapshot), Media: r.Media,
		Language: r.Language, Translations: r.Translations,
		PreviousReportID: optional(r.PreviousID), EffectiveAt: r.EffectiveAt, Version: r.Version,
		CreatedBy: optional(r.CreatedBy.ID), CreatedByName: r.CreatedBy.Name, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.ScheduleID == "" {
		return s.db.WithContext(ctx).Create(&row).Error
	}
	row.ScheduleID, row.ScheduledFor = &r.ScheduleID, &r.ScheduledFor
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Disabling the schedule and removing its owner drop what is pending, and
		// wait for this lock.
		var pending reportSchedule
		err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").
			Where("id = ? AND pending_report_id = ?", r.ScheduleID, r.ID).Take(&pending).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.NotFound
		}
		if err != nil {
			return err
		}
		if err := tx.Create(&row).Error; errors.Is(err, gorm.ErrDuplicatedKey) {
			return biz.ReportOccurrencePrepared
		} else {
			return err
		}
	})
}

// AcceptanceReport implements biz.AcceptanceReportRepo.
func (s *Store) AcceptanceReport(ctx context.Context, projectID, id string) (biz.AcceptanceReport, error) {
	return takeReport(s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id))
}

// PrecedingReport implements biz.AcceptanceReportRepo.
func (s *Store) PrecedingReport(ctx context.Context, projectID, reviewID string, kind biz.ReportType, before time.Time) (biz.AcceptanceReport, error) {
	earlier := func() *gorm.DB {
		return s.db.WithContext(ctx).
			Where("acceptance_reports.project_id = ? AND acceptance_reports.review_id = ?", projectID, reviewID).
			Where("acceptance_reports.effective_at < ?", before)
	}
	issued, err := takeReport(earlier().
		Joins("JOIN acceptance_report_editions e ON e.report_id = acceptance_reports.id").
		Order("e.issued_at DESC, e.id DESC"))
	if !errors.Is(err, biz.NotFound) {
		return issued, err
	}
	return takeReport(earlier().Where("type = ?", kind).Order("effective_at DESC, id DESC"))
}

func takeReport(query *gorm.DB) (biz.AcceptanceReport, error) {
	var row acceptanceReport
	err := query.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.AcceptanceReport{}, biz.NotFound
	}
	return row.report(), err
}

// AcceptanceReports implements biz.AcceptanceReportRepo.
func (s *Store) AcceptanceReports(ctx context.Context, projectID, reviewID string, offset, limit int) ([]biz.AcceptanceReport, int, error) {
	query := s.db.WithContext(ctx).Model(&acceptanceReport{}).Where("project_id = ?", projectID)
	if reviewID != "" {
		query = query.Where("review_id = ?", reviewID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []acceptanceReport
	err := query.Omit("snapshot").Order("effective_at DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	reports := make([]biz.AcceptanceReport, len(rows))
	for i, row := range rows {
		reports[i] = row.report()
	}
	return reports, int(total), nil
}

// UpdateAcceptanceReport implements biz.AcceptanceReportRepo.
func (s *Store) UpdateAcceptanceReport(ctx context.Context, r biz.AcceptanceReport) (bool, error) {
	result := s.db.WithContext(ctx).Model(&acceptanceReport{}).
		Where("project_id = ? AND id = ? AND version = ?", r.ProjectID, r.ID, r.Version).
		Select("Title", "Template", "Commentary", "EvidenceIDs", "Media", "Language", "Translations", "Version", "UpdatedAt").
		Updates(&acceptanceReport{Title: r.Title, Template: r.Template, Commentary: r.Commentary, EvidenceIDs: r.EvidenceIDs, Media: r.Media,
			Language: r.Language, Translations: r.Translations, Version: r.Version + 1, UpdatedAt: r.UpdatedAt})
	return result.RowsAffected == 1, result.Error
}

// SuggestReportCommentary implements biz.AcceptanceReportRepo.
func (s *Store) SuggestReportCommentary(ctx context.Context, projectID, id string, c biz.ReportCommentary) error {
	return s.db.WithContext(ctx).Model(&acceptanceReport{}).Where("project_id = ? AND id = ?", projectID, id).
		Select("Suggestions").UpdateColumns(&acceptanceReport{Suggestions: c}).Error
}
