package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type environmentSecret struct {
	CreatedAt, UpdatedAt         time.Time
	ID, ProjectID, EnvironmentID string
	Key                          string
	ValueCiphertext              []byte
}

func (s environmentSecret) entity() biz.EnvironmentSecret {
	return biz.EnvironmentSecret{ID: s.ID, ProjectID: s.ProjectID, EnvironmentID: s.EnvironmentID, Key: s.Key, SealedValue: s.ValueCiphertext,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}
}

func environmentSecretError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.EnvironmentSecretKeyTaken
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, gorm.ErrForeignKeyViolated):
		return biz.NotFound
	default:
		return err
	}
}

func (s *Store) EnvironmentSecrets(ctx context.Context, projectID, environmentID string) ([]biz.EnvironmentSecret, error) {
	var rows []environmentSecret
	err := s.db.WithContext(ctx).Where("project_id = ? AND environment_id = ?", projectID, environmentID).Order("key").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if _, err := s.TargetEnvironments(ctx, projectID, environmentID); err != nil {
			return nil, err
		}
	}
	secrets := make([]biz.EnvironmentSecret, len(rows))
	for i, row := range rows {
		secrets[i] = row.entity()
	}
	return secrets, nil
}

func (s *Store) InsertEnvironmentSecret(ctx context.Context, secret biz.EnvironmentSecret) (biz.EnvironmentSecret, error) {
	row := environmentSecret{ID: secret.ID, ProjectID: secret.ProjectID, EnvironmentID: secret.EnvironmentID, Key: secret.Key, ValueCiphertext: secret.SealedValue}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return biz.EnvironmentSecret{}, environmentSecretError(err)
	}
	return row.entity(), nil
}

func (s *Store) UpdateEnvironmentSecret(ctx context.Context, projectID, environmentID, key string, seal func(id string) []byte) (biz.EnvironmentSecret, error) {
	var row environmentSecret
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND environment_id = ? AND key = ?", projectID, environmentID, key).Take(&row).Error
		if err != nil {
			return environmentSecretError(err)
		}
		// GORM sets updated_at.
		return tx.Model(&row).Clauses(clause.Returning{}).Update("value_ciphertext", seal(row.ID)).Error
	})
	if err != nil {
		return biz.EnvironmentSecret{}, err
	}
	return row.entity(), nil
}

func (s *Store) DeleteEnvironmentSecret(ctx context.Context, projectID, environmentID, key string) error {
	result := s.db.WithContext(ctx).Where("project_id = ? AND environment_id = ? AND key = ?", projectID, environmentID, key).Delete(&environmentSecret{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.NotFound
	}
	return nil
}
