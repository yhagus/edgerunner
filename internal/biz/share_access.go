package biz

import "time"

// ShareAccess is the live state needed to authorize access to one Snapshot.
// Callers must load this state afresh for each recipient request.
type ShareAccess struct {
	LinkID, SnapshotID                                                               string
	PublicAccessEnabled, ProjectSharingEnabled, PublisherAuthorized, SourceAvailable bool
	Revoked, PasswordRequired                                                        bool
	ExpiresAt                                                                        *time.Time
}

// Allows denies password-protected links until password verification is available.
func (a ShareAccess) Allows(snapshotID string, now time.Time) bool {
	return a.LinkID != "" && a.SnapshotID != "" && snapshotID == a.SnapshotID &&
		a.PublicAccessEnabled && a.ProjectSharingEnabled && a.PublisherAuthorized && a.SourceAvailable && !a.Revoked &&
		!a.PasswordRequired && (a.ExpiresAt == nil || now.Before(*a.ExpiresAt))
}

// ShareExpiry validates a requested lifetime against current Project policy.
// A zero lifetime requests a permanent link. Password requirements are denied
// until publication and recipient password checks are implemented.
func ShareExpiry(settings SharingSettings, days int32, owner bool, now time.Time) (*time.Time, bool) {
	if !settings.Enabled || settings.RequirePasswords {
		return nil, false
	}
	if days == 0 {
		return nil, owner && settings.AllowPermanent
	}
	if (days != 1 && days != 7 && days != 30 && days != 90) || days > settings.MaxExpiryDays {
		return nil, false
	}
	expiry := now.Add(time.Duration(days) * 24 * time.Hour)
	return &expiry, true
}
