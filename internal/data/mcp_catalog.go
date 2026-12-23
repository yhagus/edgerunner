package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type mcpCatalogEntry struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	Name                 string
	Description          string
	Command              string
	Parameters           []mcpParameter `gorm:"serializer:json"`
	Enabled              bool
}

// mcpParameter is the stored JSON form of biz.MCPParameter.
type mcpParameter struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Secret       bool   `json:"secret"`
	Required     bool   `json:"required"`
	DefaultValue string `json:"default_value"`
}

func mcpCatalogRow(e biz.MCPCatalogEntry) mcpCatalogEntry {
	row := mcpCatalogEntry{ID: e.ID, Name: e.Name, Description: e.Description, Command: e.Command,
		Parameters: make([]mcpParameter, len(e.Parameters)), Enabled: e.Enabled, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt}
	for i, p := range e.Parameters {
		row.Parameters[i] = mcpParameter(p)
	}
	return row
}

func (r mcpCatalogEntry) entity() biz.MCPCatalogEntry {
	e := biz.MCPCatalogEntry{ID: r.ID, Name: r.Name, Description: r.Description, Command: r.Command,
		Parameters: make([]biz.MCPParameter, len(r.Parameters)), Enabled: r.Enabled, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	for i, p := range r.Parameters {
		e.Parameters[i] = biz.MCPParameter(p)
	}
	return e
}

// MCPCatalog lists all entries by name.
func (s *Store) MCPCatalog(ctx context.Context) ([]biz.MCPCatalogEntry, error) {
	return readMCPCatalog(s.db.WithContext(ctx))
}

func readMCPCatalog(db *gorm.DB) ([]biz.MCPCatalogEntry, error) {
	var rows []mcpCatalogEntry
	if err := db.Order("name").Find(&rows).Error; err != nil {
		return nil, err
	}
	entries := make([]biz.MCPCatalogEntry, len(rows))
	for i, row := range rows {
		entries[i] = row.entity()
	}
	return entries, nil
}

// InsertCatalogEntry stores e and returns it as saved.
func (s *Store) InsertCatalogEntry(ctx context.Context, e biz.MCPCatalogEntry) (biz.MCPCatalogEntry, error) {
	row := mcpCatalogRow(e)
	err := s.db.WithContext(ctx).Clauses(clause.Returning{}).Create(&row).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return biz.MCPCatalogEntry{}, biz.MCPServerNameTaken
	}
	return row.entity(), err
}

// UpdateCatalogEntry applies change to the locked entry in one transaction
// and returns it as saved.
func (s *Store) UpdateCatalogEntry(ctx context.Context, id string, change func(*biz.MCPCatalogEntry) error) (biz.MCPCatalogEntry, error) {
	var saved biz.MCPCatalogEntry
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row mcpCatalogEntry
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.NotFound
		}
		if err != nil {
			return err
		}
		e := row.entity()
		if err := change(&e); err != nil {
			return err
		}
		row = mcpCatalogRow(e)
		// GORM sets updated_at.
		if err := tx.Clauses(clause.Returning{}).Select("*").Updates(&row).Error; err != nil {
			return err
		}
		saved = row.entity()
		return nil
	})
	return saved, err
}

// DeleteCatalogEntry removes the entry. The database removes the selections
// of it.
func (s *Store) DeleteCatalogEntry(ctx context.Context, id string) error {
	return deleted(s.db.WithContext(ctx).Where("id = ?", id).Delete(&mcpCatalogEntry{}))
}

// deleted returns NotFound when a deletion matched no row.
func deleted(result *gorm.DB) error {
	if result.Error == nil && result.RowsAffected == 0 {
		return biz.NotFound
	}
	return result.Error
}
