package data

import (
	"database/sql"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Store keeps business data in PostgreSQL.
type Store struct{ db *gorm.DB }

func NewStore(pool *sql.DB) (*Store, error) {
	db, err := gorm.Open(dialect(pool), &gorm.Config{
		DisableAutomaticPing: true,
		// Report unique violations as gorm.ErrDuplicatedKey.
		TranslateError: true,
		Logger:         logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}
