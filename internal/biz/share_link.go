package biz

import "time"

// StoredShareLink is a private record and is not a recipient response.
type StoredShareLink struct {
	Prepared                                          PreparedGallery
	Replacement                                       *ShareReplacement
	ID, SnapshotID, ProjectID, TestRunID, PublisherID string
	InternalName, Revision, ReviewedWarnings          string
	PasswordDigest                                    string
	Report                                            PublishedTestRunReport
	FirstViewedAt, LastViewedAt                       *time.Time
	ViewCount                                         int64
	ExpiresAt                                         *time.Time
	Revoked                                           bool
}
