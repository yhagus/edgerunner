package data

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type agentProfile struct {
	CreatedAt, UpdatedAt time.Time
	UserID               string `gorm:"primaryKey"`
	Instructions         string
}

type skill struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	UserID               string
	Name                 string
	Content              string
	Enabled              bool
}

func (r skill) entity() biz.Skill {
	return biz.Skill{ID: r.ID, Name: r.Name, Content: r.Content, Enabled: r.Enabled, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

type remoteMCPServer struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	UserID               string
	Name                 string
	Transport            string
	URL                  string
	HeaderNames          []string `gorm:"serializer:json"`
	Headers              []byte
	Enabled              bool
}

// TableName overrides the name GORM derives from the type.
func (remoteMCPServer) TableName() string { return "remote_mcp_servers" }

func (r remoteMCPServer) entity() biz.RemoteMCPServer {
	return biz.RemoteMCPServer{ID: r.ID, Name: r.Name, Transport: biz.MCPTransport(r.Transport), URL: r.URL,
		HeaderNames: r.HeaderNames, SealedHeaders: r.Headers, Enabled: r.Enabled, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

type catalogMCPSelection struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	UserID               string
	EntryID              string
	Parameters           []byte
	Enabled              bool
}

// TableName overrides the name GORM derives from the type.
func (catalogMCPSelection) TableName() string { return "catalog_mcp_selections" }

func (r catalogMCPSelection) entity() biz.CatalogSelection {
	return biz.CatalogSelection{ID: r.ID, EntryID: r.EntryID, SealedValues: r.Parameters, Enabled: r.Enabled,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// AgentProfile returns the profile of the user as of one moment.
func (s *Store) AgentProfile(ctx context.Context, userID string) (biz.AgentProfile, error) {
	var p biz.AgentProfile
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		p, err = readAgentProfile(tx, userID)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return p, err
}

// ChangeAgentProfile runs change in a transaction that holds the lock of the
// user's profile row, which it creates when missing.
func (s *Store) ChangeAgentProfile(ctx context.Context, userID string, change func(biz.AgentProfile, biz.AgentProfileWriter) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := agentProfile{UserID: userID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).Take(&row).Error; err != nil {
			return err
		}
		p, err := readAgentProfile(tx, userID)
		if err != nil {
			return err
		}
		return change(p, agentProfileWriter{tx: tx, userID: userID})
	})
}

func readAgentProfile(tx *gorm.DB, userID string) (biz.AgentProfile, error) {
	p := biz.AgentProfile{UserID: userID}
	var err error
	if p.Catalog, err = readMCPCatalog(tx); err != nil {
		return p, err
	}
	var profiles []agentProfile // One, or none before the first change.
	if err := tx.Where("user_id = ?", userID).Find(&profiles).Error; err != nil {
		return p, err
	}
	if len(profiles) == 0 {
		return p, nil
	}
	p.Instructions = profiles[0].Instructions

	var skills []skill
	if err := tx.Where("user_id = ?", userID).Order("name").Find(&skills).Error; err != nil {
		return p, err
	}
	for _, row := range skills {
		p.Skills = append(p.Skills, row.entity())
	}
	var servers []remoteMCPServer
	if err := tx.Where("user_id = ?", userID).Order("name").Find(&servers).Error; err != nil {
		return p, err
	}
	for _, row := range servers {
		p.RemoteServers = append(p.RemoteServers, row.entity())
	}
	var selections []catalogMCPSelection
	if err := tx.Where("user_id = ?", userID).Find(&selections).Error; err != nil {
		return p, err
	}
	for _, row := range selections {
		p.Selections = append(p.Selections, row.entity())
	}
	return p, nil
}

// agentProfileWriter writes to the profile of one user inside tx.
type agentProfileWriter struct {
	tx     *gorm.DB
	userID string
}

func (w agentProfileWriter) SaveInstructions(instructions string) error {
	return w.tx.Model(&agentProfile{}).Where("user_id = ?", w.userID).Update("instructions", instructions).Error
}

func (w agentProfileWriter) SaveSkill(s biz.Skill) (biz.Skill, error) {
	row := skill{ID: s.ID, UserID: w.userID, Name: s.Name, Content: s.Content, Enabled: s.Enabled, CreatedAt: s.CreatedAt}
	err := w.save(&row)
	return row.entity(), err
}

func (w agentProfileWriter) DeleteSkill(id string) error { return w.delete(&skill{}, id) }

func (w agentProfileWriter) SaveRemoteServer(r biz.RemoteMCPServer) (biz.RemoteMCPServer, error) {
	row := remoteMCPServer{ID: r.ID, UserID: w.userID, Name: r.Name, Transport: string(r.Transport), URL: r.URL,
		HeaderNames: r.HeaderNames, Headers: r.SealedHeaders, Enabled: r.Enabled, CreatedAt: r.CreatedAt}
	err := w.save(&row)
	return row.entity(), err
}

func (w agentProfileWriter) DeleteRemoteServer(id string) error {
	return w.delete(&remoteMCPServer{}, id)
}

func (w agentProfileWriter) SaveSelection(s biz.CatalogSelection) error {
	err := w.save(&catalogMCPSelection{ID: s.ID, UserID: w.userID, EntryID: s.EntryID, Parameters: s.SealedValues,
		Enabled: s.Enabled, CreatedAt: s.CreatedAt})
	// The profile row is locked, so only the entry can be missing.
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return biz.NotFound
	}
	return err
}

func (w agentProfileWriter) DeleteSelection(id string) error {
	return w.delete(&catalogMCPSelection{}, id)
}

// save inserts row, or replaces the one with its ID, and reads the stored
// times back.
func (w agentProfileWriter) save(row any) error {
	return w.tx.Clauses(clause.OnConflict{UpdateAll: true}, clause.Returning{}).Create(row).Error
}

func (w agentProfileWriter) delete(model any, id string) error {
	return deleted(w.tx.Where("id = ? AND user_id = ?", id, w.userID).Delete(model))
}
