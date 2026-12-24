package data

import (
	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

// optional maps an empty string to NULL.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// value returns the text behind s, or "" for NULL.
func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// deleted returns NotFound when a deletion matched no row.
func deleted(result *gorm.DB) error {
	if result.Error == nil && result.RowsAffected == 0 {
		return biz.NotFound
	}
	return result.Error
}
