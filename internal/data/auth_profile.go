package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

// Values of auth_profiles.scope.
const (
	authProfileShared   = "shared"
	authProfilePersonal = "personal"
)

type authProfile struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	Scope                string
	OwnerID              *string
	Name                 string
	BaseURL              string
	AuthToken            []byte
	AllowedModels        []string `gorm:"serializer:json"`
	DefaultModel         string
}

func authProfileRow(p biz.AuthProfile) authProfile {
	row := authProfile{ID: p.ID, Scope: authProfileShared, Name: p.Name, BaseURL: p.BaseURL, AuthToken: p.SealedToken,
		AllowedModels: p.AllowedModels, DefaultModel: p.DefaultModel, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
	if !p.Scope.Shared {
		row.Scope, row.OwnerID = authProfilePersonal, &p.Scope.OwnerID
	}
	return row
}

func (r authProfile) entity() biz.AuthProfile {
	p := biz.AuthProfile{ID: r.ID, Name: r.Name, BaseURL: r.BaseURL, SealedToken: r.AuthToken,
		AllowedModels: r.AllowedModels, DefaultModel: r.DefaultModel, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.OwnerID == nil {
		p.Scope = biz.SharedAuthProfiles()
	} else {
		p.Scope = biz.PersonalAuthProfiles(*r.OwnerID)
	}
	return p
}

// inScope limits db to the profiles scope reaches.
func inScope(db *gorm.DB, scope biz.AuthProfileScope) *gorm.DB {
	if scope.Shared {
		return db.Where("scope = ?", authProfileShared)
	}
	return db.Where("scope = ? AND owner_id = ?", authProfilePersonal, scope.OwnerID)
}

// AuthProfiles lists the profiles in scope by name.
func (s *Store) AuthProfiles(ctx context.Context, scope biz.AuthProfileScope) ([]biz.AuthProfile, error) {
	var rows []authProfile
	if err := inScope(s.db.WithContext(ctx), scope).Order("name").Find(&rows).Error; err != nil {
		return nil, err
	}
	profiles := make([]biz.AuthProfile, len(rows))
	for i, row := range rows {
		profiles[i] = row.entity()
	}
	return profiles, nil
}

// AuthProfile returns the profile with the given ID in any scope.
func (s *Store) AuthProfile(ctx context.Context, id string) (biz.AuthProfile, error) {
	var row authProfile
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error; err != nil {
		return biz.AuthProfile{}, authProfileError(err)
	}
	return row.entity(), nil
}

// InsertAuthProfile stores p and returns it as saved.
func (s *Store) InsertAuthProfile(ctx context.Context, p biz.AuthProfile) (biz.AuthProfile, error) {
	row := authProfileRow(p)
	if err := s.db.WithContext(ctx).Clauses(clause.Returning{}).Create(&row).Error; err != nil {
		return biz.AuthProfile{}, authProfileError(err)
	}
	return row.entity(), nil
}

// UpdateAuthProfile applies change to the locked profile in one transaction
// and returns it as saved.
func (s *Store) UpdateAuthProfile(ctx context.Context, scope biz.AuthProfileScope, id string, change func(*biz.AuthProfile) error) (biz.AuthProfile, error) {
	var saved biz.AuthProfile
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row authProfile
		if err := inScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}), scope).Where("id = ?", id).Take(&row).Error; err != nil {
			return authProfileError(err)
		}
		p := row.entity()
		if err := change(&p); err != nil {
			return err
		}
		row = authProfileRow(p)
		// GORM sets updated_at.
		if err := tx.Clauses(clause.Returning{}).Select("*").Updates(&row).Error; err != nil {
			return authProfileError(err)
		}
		saved = row.entity()
		return nil
	})
	return saved, err
}

// DeleteAuthProfile removes the profile with its encrypted token.
func (s *Store) DeleteAuthProfile(ctx context.Context, scope biz.AuthProfileScope, id string) error {
	result := inScope(s.db.WithContext(ctx), scope).Where("id = ?", id).Delete(&authProfile{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.NotFound
	}
	return nil
}

func authProfileError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return biz.NotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.AuthProfileNameTaken
	default:
		return err
	}
}
