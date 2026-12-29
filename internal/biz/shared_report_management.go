package biz

import "time"

// ManagedShare is private management metadata; Token must only be returned to its publisher.
type ManagedShare struct {
	ID, Token, SourceType, SourceID, Title, InternalName, PublisherID, Publisher string
	ExpiresAt, FirstViewedAt, LastViewedAt                                       *time.Time
	History                                                                      []ShareEvent
	DownloadCount, ViewCount                                                     int64
	Revoked                                                                      bool
}

type ShareEvent struct {
	TargetID, Action, Actor, Cause string
	OccurredAt                     time.Time
}
