package data

import (
	"time"

	"github.com/alexedwards/argon2id"
	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

// checkSharePassword runs while the link row is locked. The attempt update is
// committed even on failure, so concurrent guesses cannot bypass the limit.
func checkSharePassword(tx *gorm.DB, table, id, digest, password string, attempts int, attemptedAt *time.Time, now time.Time) error {
	if digest == "" {
		return nil
	}
	if password == "" {
		return biz.Unauthenticated
	}
	if attemptedAt == nil || now.Sub(*attemptedAt) >= 15*time.Minute {
		attempts = 0
	}
	if attempts >= 5 {
		return biz.Unauthenticated
	}
	valid := false
	if len(password) <= 128 {
		valid, _ = argon2id.ComparePasswordAndHash(password, digest)
	}
	if valid {
		return tx.Table(table).Where("id = ?", id).Updates(map[string]any{"password_attempts": 0, "password_attempted_at": nil}).Error
	}
	if err := tx.Table(table).Where("id = ?", id).Updates(map[string]any{"password_attempts": attempts + 1, "password_attempted_at": now}).Error; err != nil {
		return err
	}
	return biz.Unauthenticated
}
