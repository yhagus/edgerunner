package biz

import "time"

// ManagedShare is private management metadata; Token must only be returned to its publisher.
type ManagedShare struct {
	ID, Token, SourceType, SourceID, Title, InternalName, PublisherID, Publisher string
	ExpiresAt, FirstViewedAt, LastViewedAt                                       *time.Time
	ViewCount                                                                    int64
	Revoked                                                                      bool
}
