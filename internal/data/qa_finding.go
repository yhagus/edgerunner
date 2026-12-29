package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type qaFinding struct {
	ID, ProjectID          string
	Title, Description     string
	Severity               biz.FindingSeverity
	Status                 biz.FindingStatus
	Steps                  []string `gorm:"serializer:json"`
	EnvironmentID          *string
	EnvironmentName        string
	WebBaseURL, APIBaseURL string
	TestRun                findingTestRun    `gorm:"serializer:json"`
	Artifacts              []findingArtifact `gorm:"serializer:json"`
	CodeReferences         []codeReference   `gorm:"serializer:json"`
	Origin                 biz.FindingOrigin
	ChatThreadID           *string
	ChatTurnID             *string
	CreatedBy              *string
	CreatedByName          string
	CreatedAt, UpdatedAt   time.Time
	Version                int
}

// findingTestRun, findingArtifact and codeReference are what a finding stores
// of the values they are named after in biz.
type findingTestRun struct {
	ID        string             `json:"id,omitempty"`
	Mode      biz.PlaywrightMode `json:"mode,omitempty"`
	Status    biz.TestRunStatus  `json:"status,omitempty"`
	CreatedAt time.Time          `json:"createdAt,omitzero"`
}

type findingArtifact struct {
	ID   string           `json:"id"`
	Kind biz.ArtifactKind `json:"kind"`
	Name string           `json:"name"`
}

type codeReference struct {
	RepositoryID     string `json:"repositoryId"`
	RepositoryName   string `json:"repositoryName"`
	Branch           string `json:"branch"`
	Commit           string `json:"commit"`
	Path             string `json:"path"`
	StartLine        int    `json:"startLine"`
	EndLine          int    `json:"endLine"`
	Excerpt          string `json:"excerpt"`
	ExcerptTruncated bool   `json:"excerptTruncated"`
}

func newQAFinding(f biz.QAFinding) qaFinding {
	row := qaFinding{ID: f.ID, ProjectID: f.ProjectID, Title: f.Title, Description: f.Description, Severity: f.Severity, Status: f.Status,
		Steps: notNil(f.Steps), EnvironmentID: optional(f.Environment.ID), EnvironmentName: f.Environment.Name,
		WebBaseURL: f.Environment.WebBaseURL, APIBaseURL: f.Environment.APIBaseURL,
		TestRun:   findingTestRun{ID: f.TestRun.ID, Mode: f.TestRun.Mode, Status: f.TestRun.Status, CreatedAt: f.TestRun.CreatedAt},
		Artifacts: make([]findingArtifact, len(f.Artifacts)), CodeReferences: make([]codeReference, len(f.CodeReferences)),
		Origin: f.Origin, ChatThreadID: optional(f.ChatThreadID), ChatTurnID: optional(f.ChatTurnID),
		CreatedBy: optional(f.CreatedBy.ID), CreatedByName: f.CreatedBy.Name, CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt, Version: f.Version}
	for i, a := range f.Artifacts {
		row.Artifacts[i] = findingArtifact{ID: a.ID, Kind: a.Kind, Name: a.Name}
	}
	for i, r := range f.CodeReferences {
		row.CodeReferences[i] = codeReference{RepositoryID: r.RepositoryID, RepositoryName: r.RepositoryName, Branch: r.Branch, Commit: r.Commit,
			Path: r.Path, StartLine: r.StartLine, EndLine: r.EndLine, Excerpt: r.Excerpt, ExcerptTruncated: r.ExcerptTruncated}
	}
	return row
}

func (row qaFinding) entity() biz.QAFinding {
	f := biz.QAFinding{ID: row.ID, ProjectID: row.ProjectID, Title: row.Title, Description: row.Description, Severity: row.Severity, Status: row.Status,
		Steps: row.Steps,
		Environment: biz.TargetEnvironment{ID: value(row.EnvironmentID), ProjectID: row.ProjectID, Name: row.EnvironmentName,
			WebBaseURL: row.WebBaseURL, APIBaseURL: row.APIBaseURL},
		TestRun:        biz.FindingTestRun{ID: row.TestRun.ID, Mode: row.TestRun.Mode, Status: row.TestRun.Status, CreatedAt: row.TestRun.CreatedAt},
		CodeReferences: make([]biz.CodeReference, len(row.CodeReferences)),
		Origin:         row.Origin, ChatThreadID: value(row.ChatThreadID), ChatTurnID: value(row.ChatTurnID),
		CreatedBy: biz.UserRef{ID: value(row.CreatedBy), Name: row.CreatedByName}, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Version: row.Version}
	for _, a := range row.Artifacts {
		// Findings from before transcripts of the agent were private can have one.
		if !a.Kind.Private() {
			f.Artifacts = append(f.Artifacts, biz.FindingArtifact{ID: a.ID, Kind: a.Kind, Name: a.Name})
		}
	}
	for i, r := range row.CodeReferences {
		f.CodeReferences[i] = biz.CodeReference{
			CodeLocation:   biz.CodeLocation{RepositoryID: r.RepositoryID, Branch: r.Branch, Commit: r.Commit, Path: r.Path, StartLine: r.StartLine, EndLine: r.EndLine},
			RepositoryName: r.RepositoryName, Excerpt: r.Excerpt, ExcerptTruncated: r.ExcerptTruncated}
	}
	return f
}

// qaFindingError explains the failure to store a finding. What it references
// was there a moment ago.
func qaFindingError(err error) error {
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return biz.NotFound
	}
	return err
}

// qaFindingSummary reads a finding without its longer parts.
type qaFindingSummary struct {
	ID, ProjectID, Title          string
	Severity                      biz.FindingSeverity
	Status                        biz.FindingStatus
	Origin                        biz.FindingOrigin
	EnvironmentName               string
	TestRunID                     string
	ArtifactCount, ReferenceCount int
	CreatedBy                     *string
	CreatedByName                 string
	CreatedAt, UpdatedAt          time.Time
}

// QAFindings implements biz.QAFindingRepo.
func (s *Store) QAFindings(ctx context.Context, projectID string, filter biz.QAFindingFilter, offset, limit int) ([]biz.QAFindingSummary, int, error) {
	q := s.db.WithContext(ctx).Model(&qaFinding{}).Where("project_id = ?", projectID)
	if filter.Severity != "" {
		q = q.Where("severity = ?", filter.Severity)
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.Search != "" {
		q = q.Where("POSITION(LOWER(?) IN LOWER(title)) > 0", filter.Search)
	}
	q = q.Session(&gorm.Session{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		_, err := s.Projects(ctx, projectID)
		return nil, 0, err
	}
	var rows []qaFindingSummary
	err := q.Select("id, project_id, title, severity, status, origin, environment_name, created_by, created_by_name, created_at, updated_at, "+
		"COALESCE(test_run->>'id', '') AS test_run_id, (SELECT count(*) FROM jsonb_array_elements(artifacts) a WHERE a->>'kind' NOT IN ?) AS artifact_count, jsonb_array_length(code_references) AS reference_count", biz.PrivateArtifactKinds()).
		Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	findings := make([]biz.QAFindingSummary, len(rows))
	for i, row := range rows {
		findings[i] = biz.QAFindingSummary{ID: row.ID, ProjectID: row.ProjectID, Title: row.Title, Severity: row.Severity, Status: row.Status,
			Origin: row.Origin, EnvironmentName: row.EnvironmentName, TestRunID: row.TestRunID, Artifacts: row.ArtifactCount, References: row.ReferenceCount,
			CreatedBy: biz.UserRef{ID: value(row.CreatedBy), Name: row.CreatedByName}, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	}
	return findings, int(total), nil
}

// QAFinding implements biz.QAFindingRepo.
func (s *Store) QAFinding(ctx context.Context, projectID, id string) (biz.QAFinding, error) {
	var row qaFinding
	err := s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.QAFinding{}, biz.NotFound
	}
	if err != nil {
		return biz.QAFinding{}, err
	}
	return row.entity(), nil
}

// InsertQAFinding implements biz.QAFindingRepo.
func (s *Store) InsertQAFinding(ctx context.Context, f biz.QAFinding) error {
	row := newQAFinding(f)
	return qaFindingError(s.db.WithContext(ctx).Create(&row).Error)
}

// InsertQAFindingDraft implements biz.QAFindingRepo.
func (s *Store) InsertQAFindingDraft(ctx context.Context, f biz.QAFinding, limit int) (bool, error) {
	stored := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Holding the turn lets simultaneous calls of the agent take turns.
		var turn struct{ ID string }
		err := tx.Table("chat_turns").Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Select("id").Where("id = ?", f.ChatTurnID).Take(&turn).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.NotFound
		}
		if err != nil {
			return err
		}
		var drafted int64
		if err := tx.Model(&qaFinding{}).Where("chat_turn_id = ?", f.ChatTurnID).Count(&drafted).Error; err != nil || drafted >= int64(limit) {
			return err
		}
		row := newQAFinding(f)
		if err := tx.Create(&row).Error; err != nil {
			return qaFindingError(err)
		}
		stored = true
		return nil
	})
	return stored && err == nil, err
}

// UpdateQAFinding implements biz.QAFindingRepo.
func (s *Store) UpdateQAFinding(ctx context.Context, f biz.QAFinding) (bool, error) {
	known := f.Version
	f.Version++
	row := newQAFinding(f)
	// The rest of a finding never changes, except by deleting what it links to.
	result := s.db.WithContext(ctx).Model(&qaFinding{}).Where("project_id = ? AND id = ? AND version = ?", f.ProjectID, f.ID, known).
		Select("title", "description", "severity", "status", "steps", "environment_id", "environment_name", "web_base_url", "api_base_url",
			"test_run", "artifacts", "code_references", "updated_at", "version").Updates(&row)
	if errors.Is(result.Error, gorm.ErrForeignKeyViolated) {
		return false, nil // The environment was deleted just now, which also changed the finding.
	}
	return result.RowsAffected == 1, result.Error
}

// DeleteQAFinding implements biz.QAFindingRepo.
func (s *Store) DeleteQAFinding(ctx context.Context, projectID, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var p project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", projectID).Take(&p).Error; err != nil {
			return projectError(err)
		}
		if err := withdrawShares(tx, "finding_share_links", "project_id = ? AND finding_id = ?", "finding_deleted", projectID, id); err != nil {
			return err
		}
		return deleted(tx.Where("project_id = ? AND id = ?", projectID, id).Delete(&qaFinding{}))
	})
}
