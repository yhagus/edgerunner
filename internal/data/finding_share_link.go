package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type findingShareLink struct {
	ID, SnapshotID, ProjectID, FindingID, PublisherID string
	InternalName, Revision                            string
	PasswordDigest                                    string
	PasswordAttempts                                  int
	PasswordAttemptedAt                               *time.Time
	Report                                            []byte
	RelatedRunID                                      *string
	OriginRunID                                       string
	ExpiresAt, FirstViewedAt, LastViewedAt            *time.Time
	ViewCount                                         int64
	Revoked                                           bool
}

// CreateFindingShareLink repeats authorization and disclosure checks under locks.
func (s *Store) CreateFindingShareLink(ctx context.Context, link biz.StoredFindingShareLink, cipher *biz.SecretCipher) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var p project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", link.ProjectID).Take(&p).Error; err != nil {
			return projectError(err)
		}
		target := biz.Audience(ctx)
		if target != "" {
			var old findingShareLink
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("snapshot_id=? AND project_id=? AND publisher_id=? AND finding_id=? AND NOT revoked", target, link.ProjectID, link.PublisherID, link.FindingID).Take(&old).Error; err != nil {
				return projectError(err)
			}
			if link.Replacement == nil || old.InternalName != link.InternalName {
				return biz.DraftChanged
			}
			var previous biz.Gallery
			if err := json.Unmarshal(old.Report, &previous); err != nil {
				return err
			}
			link.Replacement.PreviousDownloads = previous.Permissions()
			link.PasswordDigest = old.PasswordDigest
			if link.Replacement.Renew {
				if old.ExpiresAt == nil || old.ExpiresAt.After(link.Report.PublishedAt) {
					return biz.DraftChanged
				}
				if err := recordRenewal(tx, link.ProjectID, link.PublisherID, target, link.Report.PublishedAt); err != nil {
					return err
				}
			} else {
				link.ExpiresAt = old.ExpiresAt
			}
			link.Replacement.Token, link.Replacement.ExpiresAt = old.ID, link.ExpiresAt
		}
		owner := value(p.OwnerID) == link.PublisherID
		if !p.SharingEnabled || (p.SharingRequirePasswords && link.PasswordDigest == "") {
			return biz.Forbidden
		}
		if !owner {
			var count int64
			if err := tx.Model(&projectMember{}).Where("project_id = ? AND user_id = ?", link.ProjectID, link.PublisherID).Count(&count).Error; err != nil {
				return err
			}
			if count != 1 || !p.SharingQAEngineers {
				return biz.Forbidden
			}
		}
		if link.ExpiresAt == nil {
			if !owner || !p.SharingAllowPermanent {
				return biz.Forbidden
			}
		} else if !link.ExpiresAt.After(link.Report.PublishedAt) || link.ExpiresAt.After(link.Report.PublishedAt.Add(time.Duration(p.SharingMaxExpiryDays)*24*time.Hour)) {
			return biz.Forbidden
		}
		var environments []targetEnvironment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ?", link.ProjectID).Order("id").Find(&environments).Error; err != nil {
			return err
		}
		var secrets []environmentSecret
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ?", link.ProjectID).Order("id").Find(&secrets).Error; err != nil {
			return err
		}
		if len(secrets) > 0 && cipher == nil {
			return biz.Forbidden
		}
		var source qaFinding
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", link.ProjectID, link.FindingID).Take(&source).Error; err != nil {
			return projectError(err)
		}
		if source.TestRun.ID != "" {
			var original testRun
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND project_id = ?", source.TestRun.ID, link.ProjectID).Take(&original).Error; err != nil {
				return biz.DraftChanged
			}
		}
		var row findingPublicationDraft
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND finding_id = ? AND publisher_id = ? AND audience = ?", link.ProjectID, link.FindingID, link.PublisherID, biz.Audience(ctx)).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.DraftChanged
		}
		if err != nil {
			return err
		}
		store := &Store{db: tx}
		draft, err := store.FindingPublicationDraft(ctx, link.ProjectID, link.FindingID, link.PublisherID)
		if err != nil {
			return err
		}
		if row.ReviewedSourceVersion != source.Version || draft.Revision != link.Revision || draft.ReviewedWarnings != link.ReviewedWarnings || draft.InternalName != link.InternalName {
			return biz.DraftChanged
		}
		// Related resource grants are required whenever their details are included.
		if err := lockFindingSharePublisher(tx, link.PublisherID, !owner, draft.Environment != "", draft.RelatedRunID != ""); err != nil {
			return err
		}
		checker := biz.PublicationTextChecker{Environments: store, Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: cipher}}
		fields := draft.PublicationFields()
		p.entity().ReportBranding.AddPublicationFields(fields)
		issues, err := checker.CheckFields(ctx, link.ProjectID, fields)
		if err != nil {
			return err
		}
		if !draft.ReviewMatches(issues) {
			return biz.DraftChanged
		}
		expected, ok := biz.NewPublishedFindingReport(source.entity(), draft, link.Revision, link.Report.PublishedAt)
		expected.Branding = p.entity().ReportBranding
		if ok && draft.RelatedRunID != "" {
			var run testRun
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND project_id = ?", draft.RelatedRunID, link.ProjectID).Take(&run).Error
			if err != nil {
				return biz.DraftChanged
			}
			ok = biz.AddFindingRelatedRun(&expected, source.entity(), draft, run.entity(), true)
		}
		if !ok || !reflect.DeepEqual(expected, link.Report) {
			return biz.DraftChanged
		}
		for _, id := range link.Prepared.Originals {
			found := false
			for _, a := range source.Artifacts {
				if a.ID == id {
					found = true
				}
			}
			if !found {
				return biz.DraftChanged
			}
		}
		if len(link.Prepared.Originals) > 0 {
			if err := lockFindingSharePublisher(tx, link.PublisherID, !owner, false, true); err != nil {
				return err
			}
		}
		if err := attachGallery(tx, p, row.EvidenceReview, source.TestRun.ID, link.SnapshotID, link.ExpiresAt, link.Prepared); err != nil {
			return err
		}
		link.Report.Gallery = link.Prepared.Gallery
		report, err := json.Marshal(link.Report)
		if err != nil {
			return err
		}
		if target != "" {
			if err := tx.Table("finding_publication_drafts").Where("audience=? AND publisher_id=? AND finding_id=?", target, link.PublisherID, link.FindingID).Updates(map[string]any{"reviewed": false, "revision": link.SnapshotID}).Error; err != nil {
				return err
			}
			return tx.Table("finding_share_links").Where("snapshot_id=?", target).Updates(map[string]any{"expires_at": link.ExpiresAt, "report": report, "revision": link.Revision, "related_run_id": optional(draft.RelatedRunID)}).Error
		}
		if err := tx.Create(&findingShareLink{ID: link.ID, SnapshotID: link.SnapshotID, ProjectID: link.ProjectID, FindingID: link.FindingID, PublisherID: link.PublisherID, InternalName: link.InternalName, Revision: link.Revision, PasswordDigest: link.PasswordDigest, RelatedRunID: optional(draft.RelatedRunID), OriginRunID: source.TestRun.ID, Report: report, ExpiresAt: link.ExpiresAt}).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO finding_publication_drafts SELECT (jsonb_populate_record(NULL::finding_publication_drafts,to_jsonb(d) || jsonb_build_object('audience',?::text,'reviewed',false,'revision',gen_random_uuid()::text))).*
           FROM finding_publication_drafts d WHERE d.project_id=? AND d.finding_id=? AND d.publisher_id=? AND d.audience=''`, link.SnapshotID, link.ProjectID, link.FindingID, link.PublisherID).Error; err != nil {
			return err
		}
		if len(link.Prepared.Originals) == 0 && link.Prepared.PDF == "" {
			return nil
		}
		return tx.Table("finding_publication_drafts").Where("project_id=? AND finding_id=? AND publisher_id=? AND audience=''", link.ProjectID, link.FindingID, link.PublisherID).Updates(map[string]any{"working_evidence": "", "evidence_review": "", "reviewed": false}).Error
	})
}

func (s *Store) RecipientFindingShareLink(ctx context.Context, id string, now time.Time, recordView bool) (biz.PublishedFindingReport, error) {
	var row findingShareLink
	query := `SELECT l.id FROM finding_share_links l JOIN projects p ON p.id=l.project_id JOIN qa_findings f ON f.id=l.finding_id AND f.project_id=l.project_id JOIN users u ON u.id=l.publisher_id AND u.deactivated_at IS NULL
 WHERE l.id=? AND NOT l.revoked AND (l.expires_at IS NULL OR l.expires_at>?) AND p.sharing_enabled AND (NOT p.sharing_require_passwords OR l.password_digest <> '')
 AND (p.owner_id=u.id OR (p.sharing_qa_engineers AND EXISTS (SELECT 1 FROM project_members m WHERE m.project_id=p.id AND m.user_id=u.id) AND EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id=u.id AND r.is_system AND r.name=?)))
 AND EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=u.id AND rp.permission='qa_findings:read')
 AND (coalesce(l.report->>'environment','') = '' OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=u.id AND rp.permission='target_environments:read'))
 AND (l.origin_run_id = '' OR EXISTS (SELECT 1 FROM test_runs original WHERE original.id::text=l.origin_run_id AND original.project_id=l.project_id))
 AND ((l.report->'relatedRun' IS NULL AND l.report->'screenshots' IS NULL AND l.report->'videos' IS NULL) OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=u.id AND rp.permission='test_runs:read'))`
	var decisionErr error
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT * FROM finding_share_links WHERE id IN (`+query+`) FOR UPDATE`, id, now, biz.RoleQAEngineer).Scan(&row).Error; err != nil {
			return err
		}
		if row.ID == "" {
			decisionErr = biz.NotFound
			return nil
		}
		decisionErr = checkSharePassword(tx, "finding_share_links", row.ID, row.PasswordDigest, biz.SharePassword(ctx), row.PasswordAttempts, row.PasswordAttemptedAt, now)
		if decisionErr != nil {
			if decisionErr == biz.Unauthenticated {
				return nil
			}
			return decisionErr
		}
		var err error
		row.Report, err = applyGalleryPolicy(tx, row.ProjectID, row.Report)
		if err != nil {
			return err
		}
		if !recordView {
			return nil
		}
		return tx.Model(&findingShareLink{}).Where("id = ?", id).Updates(map[string]any{"view_count": gorm.Expr("view_count + 1"), "first_viewed_at": gorm.Expr("coalesce(first_viewed_at, ?)", now), "last_viewed_at": now}).Error
	})
	if err != nil {
		return biz.PublishedFindingReport{}, err
	}
	if decisionErr != nil {
		return biz.PublishedFindingReport{}, decisionErr
	}

	var report biz.PublishedFindingReport
	err = json.Unmarshal(row.Report, &report)
	return report, err
}

// ChangeFindingShareLinkExpiry applies current policy to an owned finding link.
func (s *Store) ChangeFindingShareLinkExpiry(ctx context.Context, projectID, findingID, snapshotID, actorID string, days *int32, passwordDigest *string, now time.Time) (*time.Time, error) {
	var expiry *time.Time
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var p project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", projectID).Take(&p).Error; err != nil {
			return projectError(err)
		}
		var link findingShareLink
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND finding_id = ? AND snapshot_id = ? AND revoked = false", projectID, findingID, snapshotID).Take(&link).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.NotFound
		} else if err != nil {
			return err
		}
		owner := value(p.OwnerID) == actorID
		if !owner && actorID != link.PublisherID {
			return biz.Forbidden
		}
		if !owner {
			var count int64
			if err := tx.Model(&projectMember{}).Where("project_id = ? AND user_id = ?", projectID, actorID).Count(&count).Error; err != nil {
				return err
			}
			if count != 1 || !p.SharingQAEngineers {
				return biz.Forbidden
			}
		}
		var report biz.PublishedFindingReport
		if err := json.Unmarshal(link.Report, &report); err != nil {
			return err
		}
		if err := lockFindingSharePublisher(tx, actorID, !owner, report.Environment != "", report.RelatedRun != nil); err != nil {
			return err
		}
		effectiveDigest := link.PasswordDigest
		if passwordDigest != nil {
			effectiveDigest = *passwordDigest
		}
		if p.SharingRequirePasswords && effectiveDigest == "" {
			return biz.Forbidden
		}
		expiry = link.ExpiresAt
		changes := map[string]any{}
		if days != nil {
			var ok bool
			expiry, ok = biz.ShareExpiry(p.entity().SharingSettings, *days, owner, now)
			if !ok {
				return biz.Forbidden
			}
			if link.ExpiresAt != nil && !link.ExpiresAt.After(now) {
				if err := auditRenewal(tx, projectID, actorID, snapshotID, link.Report, now); err != nil {
					return err
				}
			}
			changes["expires_at"] = expiry
		}
		if passwordDigest != nil {
			changes["password_digest"] = *passwordDigest
			changes["password_attempts"] = 0
			changes["password_attempted_at"] = nil
		}
		return tx.Model(&findingShareLink{}).Where("id = ?", link.ID).Updates(changes).Error
	})
	return expiry, err
}
