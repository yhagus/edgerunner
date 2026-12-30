package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type acceptanceImport struct {
	ID, ProjectID string
	// CreatedBy and ChatThreadID are null after their row was deleted.
	CreatedBy, ChatThreadID *string
	ChatTurnID              string
	Suggestions             []acceptanceSuggestion `gorm:"serializer:json"`
	CreatedAt, UpdatedAt    time.Time
	Version                 int
}

type acceptanceSuggestion struct {
	ID            string                `json:"id"`
	Kind          biz.SuggestionKind    `json:"kind"`
	Basis         biz.SuggestionBasis   `json:"basis"`
	Status        biz.SuggestionStatus  `json:"status"`
	Source        string                `json:"source,omitempty"`
	AreaName      string                `json:"area_name,omitempty"`
	Reference     string                `json:"reference,omitempty"`
	Title         string                `json:"title,omitempty"`
	Description   string                `json:"description,omitempty"`
	Priority      biz.BusinessPriority  `json:"priority,omitempty"`
	Criteria      []acceptanceCriterion `json:"criteria,omitempty"`
	RequirementID string                `json:"requirement_id,omitempty"`
}

func newAcceptanceImport(i biz.AcceptanceImport) acceptanceImport {
	row := acceptanceImport{ID: i.ID, ProjectID: i.ProjectID, ChatTurnID: i.ChatTurnID, Suggestions: make([]acceptanceSuggestion, len(i.Suggestions)),
		CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, Version: i.Version}
	if i.CreatedBy != "" {
		row.CreatedBy = &i.CreatedBy
	}
	if i.ChatThreadID != "" {
		row.ChatThreadID = &i.ChatThreadID
	}
	for n, s := range i.Suggestions {
		stored := acceptanceSuggestion{ID: s.ID, Kind: s.Kind, Basis: s.Basis, Status: s.Status, Source: s.Source, AreaName: s.AreaName,
			Reference: s.Reference, Title: s.Title, Description: s.Description, Priority: s.Priority, RequirementID: s.RequirementID}
		for _, c := range s.Criteria {
			stored.Criteria = append(stored.Criteria, acceptanceCriterion(c))
		}
		row.Suggestions[n] = stored
	}
	return row
}

func (row acceptanceImport) entity() biz.AcceptanceImport {
	i := biz.AcceptanceImport{ID: row.ID, ProjectID: row.ProjectID, ChatTurnID: row.ChatTurnID, Suggestions: make([]biz.AcceptanceSuggestion, len(row.Suggestions)),
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Version: row.Version}
	if row.CreatedBy != nil {
		i.CreatedBy = *row.CreatedBy
	}
	if row.ChatThreadID != nil {
		i.ChatThreadID = *row.ChatThreadID
	}
	for n, stored := range row.Suggestions {
		s := biz.AcceptanceSuggestion{ID: stored.ID, Kind: stored.Kind, Basis: stored.Basis, Status: stored.Status, Source: stored.Source,
			AreaName: stored.AreaName, Reference: stored.Reference, Title: stored.Title, Description: stored.Description,
			Priority: stored.Priority, RequirementID: stored.RequirementID}
		for _, c := range stored.Criteria {
			s.Criteria = append(s.Criteria, biz.AcceptanceCriterion(c))
		}
		i.Suggestions[n] = s
	}
	return i
}

// AcceptanceImports implements biz.AcceptanceImportRepo.
func (s *Store) AcceptanceImports(ctx context.Context, projectID, userID, threadID string, offset, limit int) ([]biz.AcceptanceImport, int, error) {
	q := s.db.WithContext(ctx).Model(&acceptanceImport{}).Where("project_id = ? AND created_by = ?", projectID, userID)
	if threadID != "" {
		q = q.Where("chat_thread_id = ?", threadID)
	}
	q = q.Session(&gorm.Session{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []acceptanceImport
	if err := q.Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	imports := make([]biz.AcceptanceImport, len(rows))
	for n, row := range rows {
		imports[n] = row.entity()
	}
	return imports, int(total), nil
}

// AcceptanceImport implements biz.AcceptanceImportRepo.
func (s *Store) AcceptanceImport(ctx context.Context, projectID, userID, id string) (biz.AcceptanceImport, error) {
	var row acceptanceImport
	err := s.db.WithContext(ctx).Where("project_id = ? AND created_by = ? AND id = ?", projectID, userID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.AcceptanceImport{}, biz.NotFound
	}
	if err != nil {
		return biz.AcceptanceImport{}, err
	}
	return row.entity(), nil
}

// ProposeSuggestions implements biz.AcceptanceImportRepo.
func (s *Store) ProposeSuggestions(ctx context.Context, i biz.AcceptanceImport, limit int) (bool, error) {
	stored := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Holding the turn lets simultaneous calls of the agent take turns.
		var turn struct{ ID string }
		err := tx.Table("chat_turns").Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Select("id").Where("id = ?", i.ChatTurnID).Take(&turn).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.NotFound
		}
		if err != nil {
			return err
		}
		var earlier []acceptanceImport
		if err := tx.Where("chat_turn_id = ?", i.ChatTurnID).Find(&earlier).Error; err != nil {
			return err
		}
		row := newAcceptanceImport(i)
		if len(earlier) == 0 {
			if len(row.Suggestions) > limit {
				return nil
			}
			stored = true
			return tx.Create(&row).Error
		}
		suggestions := append(earlier[0].Suggestions, row.Suggestions...)
		if len(suggestions) > limit {
			return nil
		}
		earlier[0].Suggestions, earlier[0].UpdatedAt = suggestions, i.UpdatedAt
		stored, err = updateImport(tx, earlier[0])
		return err
	})
	return stored && err == nil, err
}

// updateImport stores the suggestions and update time of row and the next
// version, unless the import is not at the version of row any more.
func updateImport(db *gorm.DB, row acceptanceImport) (bool, error) {
	known := row.Version
	row.Version++
	result := db.Model(&acceptanceImport{}).Where("id = ? AND version = ?", row.ID, known).
		Select("suggestions", "updated_at", "version").Updates(&row)
	return result.RowsAffected == 1, result.Error
}

// UpdateAcceptanceImport implements biz.AcceptanceImportRepo.
func (s *Store) UpdateAcceptanceImport(ctx context.Context, i biz.AcceptanceImport) (bool, error) {
	return updateImport(s.db.WithContext(ctx), newAcceptanceImport(i))
}

// ApplyAcceptanceImport implements biz.AcceptanceImportRepo.
func (s *Store) ApplyAcceptanceImport(ctx context.Context, a biz.AcceptanceImportApplication) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// First, so that of two decisions on a suggestion only one goes on.
		saved, err := updateImport(tx, newAcceptanceImport(a.Import))
		if err != nil {
			return err
		}
		if !saved {
			return biz.AcceptanceImportChanged
		}
		for _, area := range a.Areas {
			row := businessArea{ID: area.ID, ProjectID: area.ProjectID, Name: area.Name, CreatedAt: area.CreatedAt, UpdatedAt: area.UpdatedAt}
			if err := tx.Create(&row).Error; err != nil {
				return businessAreaError(err)
			}
		}
		references := map[string]string{} // By requirement ID.
		for _, r := range a.Requirements {
			reference, err := insertRequirement(tx, r)
			if err != nil {
				return err
			}
			references[r.ID] = reference
		}
		for n, q := range a.Review.Scope.Requirements {
			if reference, added := references[q.RequirementID]; added {
				a.Review.Scope.Requirements[n].Reference = reference
			}
		}
		saved, err = updateReview(tx, a.Review, "draft")
		if err != nil {
			return err
		}
		if !saved {
			return biz.AcceptanceReviewChanged
		}
		return nil
	})
}

// TakenReferences implements biz.AcceptanceImportRepo.
func (s *Store) TakenReferences(ctx context.Context, projectID string, references []string) ([]string, error) {
	var taken []string
	if len(references) == 0 {
		return taken, nil
	}
	err := s.db.WithContext(ctx).Model(&businessRequirement{}).Where("project_id = ? AND LOWER(reference) IN ?", projectID, references).
		Pluck("LOWER(reference)", &taken).Error
	return taken, err
}
