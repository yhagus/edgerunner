package data

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

func attachGallery(tx *gorm.DB, p project, review, runID, owner string, expiry *time.Time, g biz.PreparedGallery) error {
	if g.Review != review || len(g.Originals) != len(g.Files()) {
		return biz.DraftChanged
	}
	if g.PDF != "" && !p.SharingAllowDownloads {
		return biz.Forbidden
	}
	if len(g.Originals) == 0 {
		return nil
	}
	if !p.SharingAllowEvidence || (g.ScreenshotDownloads || g.VideoDownloads) && !p.SharingAllowDownloads {
		return biz.Forbidden
	}
	var rows []artifact
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id IN ? AND kind IN ('screenshot','video') AND owner_type='test_run' AND owner_id=? AND published_at IS NOT NULL AND (expires_at IS NULL OR expires_at>?)", g.Originals, runID, time.Now()).Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) != len(g.Originals) {
		return biz.DraftChanged
	}
	result := tx.Model(&artifact{}).Where("owner_type='shared_report' AND owner_id=? AND id IN ?", owner, g.Files()).Update("expires_at", expiry)
	if result.Error != nil {
		return result.Error
	}
	if int(result.RowsAffected) != len(g.Files()) {
		return biz.DraftChanged
	}
	return nil
}

func (s *Store) RecordShareActivity(ctx context.Context, token string, download, finding bool) error {
	table := "share_links"
	if finding {
		table = "finding_share_links"
	}
	query := s.db.WithContext(ctx).Table(table).Where("id=?", token)
	if download {
		return query.Update("download_count", gorm.Expr("download_count+1")).Error
	}
	return query.Updates(map[string]any{"view_count": gorm.Expr("view_count+1"), "first_viewed_at": gorm.Expr("coalesce(first_viewed_at,now())"), "last_viewed_at": gorm.Expr("now()")}).Error
}

func applyGalleryPolicy(tx *gorm.DB, projectID string, report []byte) ([]byte, error) {
	var g biz.Gallery
	if err := json.Unmarshal(report, &g); err != nil {
		return nil, err
	}
	if len(g.Files()) == 0 && g.PDF == "" {
		return report, nil
	}
	var policy project
	if err := tx.Select("sharing_allow_evidence", "sharing_allow_downloads").Where("id=?", projectID).Take(&policy).Error; err != nil {
		return nil, err
	}
	if policy.SharingAllowEvidence && policy.SharingAllowDownloads {
		return report, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(report, &fields); err != nil {
		return nil, err
	}
	if !policy.SharingAllowEvidence {
		delete(fields, "videos")
		delete(fields, "screenshots")
	}
	if !policy.SharingAllowDownloads {
		delete(fields, "pdf")
	}
	delete(fields, "videoDownloads")
	delete(fields, "screenshotDownloads")
	return json.Marshal(fields)
}

func auditRenewal(tx *gorm.DB, projectID, actorID, snapshotID string, report []byte, now time.Time) error {
	var gallery biz.Gallery
	if err := json.Unmarshal(report, &gallery); err != nil {
		return err
	}
	if len(gallery.Files()) > 0 {
		return biz.DraftChanged
	}
	return recordRenewal(tx, projectID, actorID, snapshotID, now)
}
func recordRenewal(tx *gorm.DB, projectID, actorID, snapshotID string, now time.Time) error {
	details, err := json.Marshal(map[string]string{"project_id": projectID})
	if err != nil {
		return err
	}
	target := "share_link"
	return tx.Create(&auditEvent{ID: uuid.NewString(), OccurredAt: now, ActorID: &actorID, Action: "share_link.renew", Outcome: "success", TargetType: &target, TargetID: &snapshotID, Details: string(details)}).Error
}
