package data

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"edgerunner/internal/biz"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// manageShareActor locks the Project and current grants so membership changes cannot race management.
func manageShareActor(tx *gorm.DB, projectID, actorID string) (bool, error) {
	var p project
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", projectID).Take(&p).Error; err != nil {
		return false, projectError(err)
	}
	owner := value(p.OwnerID) == actorID
	if !owner {
		var count int64
		if err := tx.Model(&projectMember{}).Where("project_id = ? AND user_id = ?", projectID, actorID).Count(&count).Error; err != nil {
			return false, err
		}
		if count != 1 || !p.SharingQAEngineers {
			return false, biz.Forbidden
		}
	}
	if err := lockPublisherPermissions(tx, actorID, !owner, false, false, false); err != nil {
		return false, err
	}
	return owner, nil
}

type managedShareRow struct {
	ID, SnapshotID, SourceID, TestRunID, PublisherID, Publisher, InternalName string
	Report                                                                    []byte
	ExpiresAt, FirstViewedAt, LastViewedAt                                    *time.Time
	DownloadCount, ViewCount                                                  int64
	Revoked                                                                   bool
}

func (s *Store) ListManagedShares(ctx context.Context, projectID, actorID string) ([]biz.ManagedShare, error) {
	var result []biz.ManagedShare
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		owner, err := manageShareActor(tx, projectID, actorID)
		if err != nil {
			return err
		}
		for _, source := range []struct{ table, column, kind string }{{"share_links", "test_run_id", "test_run"}, {"finding_share_links", "finding_id", "finding"}} {
			if !owner {
				if err := lockPublisherPermissions(tx, actorID, true, false, source.kind == "test_run", source.kind == "finding"); errors.Is(err, biz.Forbidden) {
					continue
				} else if err != nil {
					return err
				}
			}
			var rows []managedShareRow
			q := tx.Table(source.table+" AS l").Select("l.id, l.snapshot_id, l."+source.column+" AS source_id, l.publisher_id, u.name AS publisher, l.internal_name, l.report, l.expires_at, l.first_viewed_at, l.last_viewed_at, l.download_count, l.view_count, l.revoked").Joins("JOIN users u ON u.id = l.publisher_id").Where("l.project_id = ?", projectID)
			if !owner {
				q = q.Where("l.publisher_id = ?", actorID)
			}
			if err := q.Scan(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				var report struct {
					Title       string          `json:"title"`
					Environment string          `json:"environment"`
					RelatedRun  json.RawMessage `json:"relatedRun"`
				}
				if err := json.Unmarshal(row.Report, &report); err != nil {
					return err
				}
				if !owner {
					needsEnvironment := report.Environment != ""
					if source.kind == "test_run" {
						var count int64
						if err := tx.Model(&testRun{}).Where("id = ? AND project_id = ? AND environment_id IS NOT NULL", row.SourceID, projectID).Count(&count).Error; err != nil {
							return err
						}
						needsEnvironment = count > 0
					}
					needsRun := source.kind == "test_run" || (len(report.RelatedRun) > 0 && string(report.RelatedRun) != "null")
					if err := lockPublisherPermissions(tx, actorID, true, needsEnvironment, needsRun, source.kind == "finding"); errors.Is(err, biz.Forbidden) {
						continue
					} else if err != nil {
						return err
					}
				}
				item := biz.ManagedShare{ID: row.SnapshotID, SourceType: source.kind, SourceID: row.SourceID, Title: report.Title, InternalName: row.InternalName, PublisherID: row.PublisherID, Publisher: row.Publisher, ExpiresAt: row.ExpiresAt, FirstViewedAt: row.FirstViewedAt, LastViewedAt: row.LastViewedAt, DownloadCount: row.DownloadCount, ViewCount: row.ViewCount, Revoked: row.Revoked}
				if row.PublisherID == actorID && !row.Revoked {
					item.Token = row.ID
				}
				result = append(result, item)
			}
		}
		if len(result) == 0 {
			return nil
		}
		ids := make([]string, len(result))
		byID := make(map[string]*biz.ManagedShare, len(result))
		for i := range result {
			ids[i] = result[i].ID
			byID[ids[i]] = &result[i]
		}
		var events []biz.ShareEvent
		err = tx.Raw(`SELECT a.target_id, a.occurred_at, a.action, coalesce(u.name, a.actor_id::text, 'System') AS actor,
          coalesce(a.details->>'cause','') AS cause FROM audit_events a LEFT JOIN users u ON a.actor_id=u.id
          WHERE a.target_type='share_link' AND a.target_id IN ? AND a.outcome='success' AND a.details->>'project_id'=?
          ORDER BY a.occurred_at DESC`, ids, projectID).Scan(&events).Error
		if err != nil {
			return err
		}
		for _, event := range events {
			item := byID[event.TargetID]
			item.History = append(item.History, event)
		}
		return nil
	})
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, err
}

func (s *Store) RevokeManagedShare(ctx context.Context, projectID, snapshotID, actorID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		owner, err := manageShareActor(tx, projectID, actorID)
		if err != nil {
			return err
		}
		for _, source := range []struct {
			table        string
			run, finding bool
		}{{"share_links", true, false}, {"finding_share_links", false, true}} {
			var row managedShareRow
			err := tx.Table(source.table).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND snapshot_id = ?", projectID, snapshotID).Take(&row).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if !owner && row.PublisherID != actorID {
				return biz.Forbidden
			}
			if !owner {
				needsEnvironment, needsRun := false, source.run
				if source.run {
					var count int64
					if err := tx.Model(&testRun{}).Where("id = ? AND project_id = ? AND environment_id IS NOT NULL", row.TestRunID, projectID).Count(&count).Error; err != nil {
						return err
					}
					needsEnvironment = count > 0
				} else {
					var report biz.PublishedFindingReport
					if err := json.Unmarshal(row.Report, &report); err != nil {
						return err
					}
					needsEnvironment, needsRun = report.Environment != "", report.RelatedRun != nil
				}
				if err := lockPublisherPermissions(tx, actorID, true, needsEnvironment, needsRun, source.finding); err != nil {
					return err
				}
			}
			return tx.Table(source.table).Where("snapshot_id = ? AND project_id = ?", snapshotID, projectID).Update("revoked", true).Error
		}
		return biz.NotFound
	})
}
