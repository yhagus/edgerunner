package data

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// withdrawShares records only opaque management identifiers, never recipient tokens.
func withdrawShares(tx *gorm.DB, table, where, cause string, args ...any) error {
	var rows []struct{ SnapshotID, ProjectID string }
	if err := tx.Table(table).Select("snapshot_id, project_id").Where("revoked = false").Where(where, args...).Scan(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	if err := tx.Table(table).Where("revoked = false").Where(where, args...).Update("revoked", true).Error; err != nil {
		return err
	}
	for _, row := range rows {
		details, err := json.Marshal(map[string]string{"project_id": row.ProjectID, "cause": cause})
		if err != nil {
			return err
		}
		target := "share_link"
		if err := tx.Create(&auditEvent{ID: uuid.NewString(), OccurredAt: time.Now().UTC(), Action: "share_link.revoke", Outcome: "success", TargetType: &target, TargetID: &row.SnapshotID, Details: string(details)}).Error; err != nil {
			return err
		}
	}
	return nil
}
