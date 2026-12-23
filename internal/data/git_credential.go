package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type gitCredential struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	Name, Kind           string
	Host, Username       string
	SecretCiphertext     []byte
	CreatedByID          *string
}

func (c gitCredential) entity() biz.GitCredential {
	out := biz.GitCredential{ID: c.ID, Name: c.Name, Kind: biz.GitCredentialKind(c.Kind), Host: c.Host, Username: c.Username,
		SealedSecret: c.SecretCiphertext, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
	if c.CreatedByID != nil {
		out.CreatedByID = *c.CreatedByID
	}
	return out
}

func gitCredentialError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.GitCredentialNameTaken
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return biz.GitCredentialInUse
	default:
		return err
	}
}

func (s *Store) GitCredentials(ctx context.Context, id string) ([]biz.GitCredential, error) {
	q := s.db.WithContext(ctx).Order("name, id")
	if id != "" {
		q = q.Where("id = ?", id)
	}
	var rows []gitCredential
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if id != "" && len(rows) == 0 {
		return nil, biz.NotFound
	}
	credentials := make([]biz.GitCredential, len(rows))
	for i, row := range rows {
		credentials[i] = row.entity()
	}
	return credentials, nil
}

func (s *Store) InsertGitCredential(ctx context.Context, c biz.GitCredential) (biz.GitCredential, error) {
	row := gitCredential{ID: c.ID, Name: c.Name, Kind: string(c.Kind), Host: c.Host, Username: c.Username, SecretCiphertext: c.SealedSecret}
	if c.CreatedByID != "" {
		row.CreatedByID = &c.CreatedByID
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return biz.GitCredential{}, gitCredentialError(err)
	}
	return row.entity(), nil
}

func (s *Store) UpdateGitCredential(ctx context.Context, id string, patch biz.GitCredentialPatch) (biz.GitCredential, error) {
	changes := map[string]any{"updated_at": time.Now().UTC()}
	if patch.Name != nil {
		changes["name"] = *patch.Name
	}
	if patch.Username != nil {
		changes["username"] = *patch.Username
	}
	if patch.SealedSecret != nil {
		changes["secret_ciphertext"] = patch.SealedSecret
	}
	var row gitCredential
	result := s.db.WithContext(ctx).Model(&row).Clauses(clause.Returning{}).Where("id = ?", id).Updates(changes)
	if result.Error != nil {
		return biz.GitCredential{}, gitCredentialError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.GitCredential{}, biz.NotFound
	}
	return row.entity(), nil
}

func (s *Store) DeleteGitCredential(ctx context.Context, id string) error {
	result := s.db.WithContext(ctx).Where("id = ?", id).Delete(&gitCredential{})
	if result.Error != nil {
		return gitCredentialError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.NotFound
	}
	return nil
}
