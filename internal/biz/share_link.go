package biz

import "time"

// StoredShareLink is a private record and is not a recipient response.
type StoredShareLink struct {
	ID, SnapshotID, ProjectID, TestRunID, PublisherID string
	InternalName, Revision                            string
	Report                                            PublishedTestRunReport
	ExpiresAt                                         *time.Time
	Revoked                                           bool
}
