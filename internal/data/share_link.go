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

type shareLink struct {
	ID, SnapshotID, ProjectID, TestRunID, PublisherID string
	InternalName, Revision                            string
	PasswordDigest                                    string
	PasswordAttempts                                  int
	PasswordAttemptedAt                               *time.Time
	Report                                            []byte
	ExpiresAt, FirstViewedAt, LastViewedAt            *time.Time
	ViewCount                                         int64
	Revoked                                           bool
}

// CreateShareLink stores a snapshot only while its reviewed draft is unchanged.
// Authorization and text checks are repeated while relevant rows are locked.
func (s *Store) CreateShareLink(ctx context.Context, link biz.StoredShareLink, cipher *biz.SecretCipher) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var projectRow project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", link.ProjectID).Take(&projectRow).Error; err != nil {
			return projectError(err)
		}
		target := biz.Audience(ctx)
		if target != "" {
			var old shareLink
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("snapshot_id=? AND project_id=? AND publisher_id=? AND test_run_id=? AND NOT revoked", target, link.ProjectID, link.PublisherID, link.TestRunID).Take(&old).Error; err != nil {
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
		owner := value(projectRow.OwnerID) == link.PublisherID
		if !projectRow.SharingEnabled || (projectRow.SharingRequirePasswords && link.PasswordDigest == "") {
			return biz.Forbidden
		}
		if !owner {
			var count int64
			if err := tx.Model(&projectMember{}).Where("project_id = ? AND user_id = ?", link.ProjectID, link.PublisherID).Count(&count).Error; err != nil {
				return err
			}
			if count != 1 || !projectRow.SharingQAEngineers {
				return biz.Forbidden
			}
			if err := tx.Raw(`SELECT count(*) FROM user_roles JOIN roles ON roles.id = user_roles.role_id
                JOIN users ON users.id = user_roles.user_id
                WHERE users.id = ? AND users.deactivated_at IS NULL AND roles.is_system AND roles.name = ?`, link.PublisherID, biz.RoleQAEngineer).Scan(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return biz.Forbidden
			}
		}
		if link.ExpiresAt == nil {
			if !owner || !projectRow.SharingAllowPermanent {
				return biz.Forbidden
			}
		} else if !link.ExpiresAt.After(link.Report.PublishedAt) || link.ExpiresAt.After(link.Report.PublishedAt.Add(time.Duration(projectRow.SharingMaxExpiryDays)*24*time.Hour)) {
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
		var source testRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", link.ProjectID, link.TestRunID).Take(&source).Error; err != nil {
			return projectError(err)
		}
		if err := lockSharePublisher(tx, link.PublisherID, !owner, source.EnvironmentID != nil); err != nil {
			return err
		}
		var draft publicationDraft
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND test_run_id = ? AND publisher_id = ? AND audience = ?", link.ProjectID, link.TestRunID, link.PublisherID, biz.Audience(ctx)).Take(&draft).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.DraftChanged
		}
		if err != nil {
			return err
		}
		if !draft.Reviewed || link.Revision == "" || draft.Revision != link.Revision || draft.ReviewedWarnings != link.ReviewedWarnings || draft.InternalName != link.InternalName || draft.Title != link.Report.Title || draft.Limitations != link.Report.Limitations || draft.Recommendation != link.Report.Recommendation {
			return biz.DraftChanged
		}
		transactionStore := &Store{db: tx}
		checker := biz.PublicationTextChecker{Environments: transactionStore, Secrets: biz.EnvironmentSecretUsecase{Repo: transactionStore, Cipher: cipher}}
		fields := biz.PublicationDraft(draft).PublicationFields()
		projectRow.entity().ReportBranding.AddPublicationFields(fields)
		issues, err := checker.CheckFields(ctx, link.ProjectID, fields)
		if err != nil {
			return err
		}
		if !biz.PublicationDraft(draft).ReviewMatches(issues) {
			return biz.DraftChanged
		}
		expected, ok := biz.NewPublishedTestRunReport(source.entity(), biz.PublicationDraft(draft), link.Revision, link.Report.PublishedAt)
		expected.Branding = projectRow.entity().ReportBranding
		if ok {
			ok = biz.ApplyPublicationSections(&expected, biz.PublicationDraft(draft))
		}
		if ok && draft.ShowResults {
			results, total, err := transactionStore.TestRunResults(ctx, link.TestRunID, "", 0, 5000)
			if err != nil {
				return err
			}
			ok = biz.AddPublicationResults(&expected, biz.PublicationDraft(draft), results, total)
		}
		if !ok || !reflect.DeepEqual(expected, link.Report) {
			return biz.DraftChanged
		}
		if err := attachGallery(tx, projectRow, draft.EvidenceReview, link.TestRunID, link.SnapshotID, link.ExpiresAt, link.Prepared); err != nil {
			return err
		}
		link.Report.Gallery = link.Prepared.Gallery
		report, err := json.Marshal(link.Report)
		if err != nil {
			return err
		}
		if target != "" {
			if err := tx.Table("publication_drafts").Where("audience=? AND publisher_id=? AND test_run_id=?", target, link.PublisherID, link.TestRunID).Updates(map[string]any{"reviewed": false, "revision": link.SnapshotID}).Error; err != nil {
				return err
			}
			return tx.Table("share_links").Where("snapshot_id=?", target).Updates(map[string]any{"expires_at": link.ExpiresAt, "report": report, "revision": link.Revision}).Error
		}
		if err := tx.Create(&shareLink{ID: link.ID, SnapshotID: link.SnapshotID, ProjectID: link.ProjectID, TestRunID: link.TestRunID, PublisherID: link.PublisherID, InternalName: link.InternalName, Revision: link.Revision, PasswordDigest: link.PasswordDigest, Report: report, ExpiresAt: link.ExpiresAt, Revoked: link.Revoked}).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO publication_drafts SELECT (jsonb_populate_record(NULL::publication_drafts,to_jsonb(d) || jsonb_build_object('audience',?::text,'reviewed',false,'revision',gen_random_uuid()::text))).*
           FROM publication_drafts d WHERE d.project_id=? AND d.test_run_id=? AND d.publisher_id=? AND d.audience=''`, link.SnapshotID, link.ProjectID, link.TestRunID, link.PublisherID).Error; err != nil {
			return err
		}
		if len(link.Prepared.Originals) == 0 && link.Prepared.PDF == "" {
			return nil
		}
		return tx.Table("publication_drafts").Where("project_id=? AND test_run_id=? AND publisher_id=? AND audience=''", link.ProjectID, link.TestRunID, link.PublisherID).Updates(map[string]any{"working_evidence": "", "evidence_review": "", "reviewed": false}).Error
	})
}

// ShareLink returns a private record; callers must perform live access checks.
func (s *Store) ShareLink(ctx context.Context, id string) (biz.StoredShareLink, error) {
	var row shareLink
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error; err != nil {
		return biz.StoredShareLink{}, err
	}
	link := biz.StoredShareLink{ID: row.ID, SnapshotID: row.SnapshotID, ProjectID: row.ProjectID, TestRunID: row.TestRunID, PublisherID: row.PublisherID, InternalName: row.InternalName, Revision: row.Revision, ExpiresAt: row.ExpiresAt, Revoked: row.Revoked, ViewCount: row.ViewCount, FirstViewedAt: row.FirstViewedAt, LastViewedAt: row.LastViewedAt}
	if err := json.Unmarshal(row.Report, &link.Report); err != nil {
		return biz.StoredShareLink{}, err
	}
	return link, nil
}

// RecipientShareLink is the shared live access decision for a Snapshot.
// Only report views set recordView; previews and future media requests must not.
func (s *Store) RecipientShareLink(ctx context.Context, id string, now time.Time, recordView bool) (biz.StoredShareLink, error) {
	var row shareLink
	decision := `SELECT l.id FROM share_links l
 JOIN projects p ON p.id = l.project_id
 JOIN test_runs r ON r.id = l.test_run_id AND r.project_id = l.project_id
 JOIN users u ON u.id = l.publisher_id AND u.deactivated_at IS NULL
 WHERE l.id = ? AND NOT l.revoked AND (l.expires_at IS NULL OR l.expires_at > ?)
 AND p.sharing_enabled AND (NOT p.sharing_require_passwords OR l.password_digest <> '')
 AND (p.owner_id = u.id OR (p.sharing_qa_engineers AND EXISTS (SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.user_id = u.id)
 AND EXISTS (SELECT 1 FROM user_roles ur JOIN roles ro ON ro.id = ur.role_id WHERE ur.user_id = u.id AND ro.is_system AND ro.name = ?)))
 AND EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id = ur.role_id WHERE ur.user_id = u.id AND rp.permission = 'test_runs:read')
 AND (r.environment_id IS NULL OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id = ur.role_id WHERE ur.user_id = u.id AND rp.permission = 'target_environments:read'))`
	var decisionErr error
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT * FROM share_links WHERE id IN (`+decision+`) FOR UPDATE`, id, now, biz.RoleQAEngineer).Scan(&row).Error; err != nil {
			return err
		}
		if row.ID == "" {
			decisionErr = biz.NotFound
			return nil
		}
		decisionErr = checkSharePassword(tx, "share_links", row.ID, row.PasswordDigest, biz.SharePassword(ctx), row.PasswordAttempts, row.PasswordAttemptedAt, now)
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
		if recordView {
			return tx.Model(&shareLink{}).Where("id = ?", id).Updates(map[string]any{"view_count": gorm.Expr("view_count + 1"), "first_viewed_at": gorm.Expr("coalesce(first_viewed_at, ?)", now), "last_viewed_at": now}).Error
		}
		return nil
	})
	if err != nil {
		return biz.StoredShareLink{}, err
	}
	if decisionErr != nil {
		return biz.StoredShareLink{}, decisionErr
	}

	link := biz.StoredShareLink{ID: row.ID, SnapshotID: row.SnapshotID}
	if err := json.Unmarshal(row.Report, &link.Report); err != nil {
		return biz.StoredShareLink{}, err
	}
	return link, nil
}

// ChangeShareLinkExpiry changes the access of a link that belongs to actor or an owner.
func (s *Store) ChangeShareLinkExpiry(ctx context.Context, projectID, snapshotID, actorID string, days *int32, passwordDigest *string, now time.Time) (*time.Time, error) {
	var expiry *time.Time
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var p project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", projectID).Take(&p).Error; err != nil {
			return projectError(err)
		}
		var link shareLink
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND snapshot_id = ? AND revoked = false", projectID, snapshotID).Take(&link).Error; errors.Is(err, gorm.ErrRecordNotFound) {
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
		if err := lockSharePublisher(tx, actorID, !owner, false); err != nil {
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
		return tx.Model(&shareLink{}).Where("id = ?", link.ID).Updates(changes).Error
	})
	return expiry, err
}

// lockSharePublisher holds current grants until the publication transaction ends.
func lockSharePublisher(tx *gorm.DB, id string, needsQA, needsEnvironment bool) error {
	return lockPublisherPermissions(tx, id, needsQA, needsEnvironment, true, false)
}

func lockFindingSharePublisher(tx *gorm.DB, id string, needsQA, needsEnvironment, needsRun bool) error {
	return lockPublisherPermissions(tx, id, needsQA, needsEnvironment, needsRun, true)
}

func lockPublisherPermissions(tx *gorm.DB, id string, needsQA, needsEnvironment, needsRun, needsFinding bool) error {
	var account user
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ? AND deactivated_at IS NULL", id).Take(&account).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.Forbidden
	} else if err != nil {
		return err
	}
	var memberships []userRole
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("user_id = ?", id).Order("role_id").Find(&memberships).Error; err != nil {
		return err
	}
	ids := make([]string, 0, len(memberships))
	for _, membership := range memberships {
		ids = append(ids, membership.RoleID)
	}
	if len(ids) == 0 {
		return biz.Forbidden
	}
	var roles []role
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id IN ?", ids).Order("id").Find(&roles).Error; err != nil {
		return err
	}
	qa := false
	for _, r := range roles {
		if r.IsSystem && r.Name == biz.RoleQAEngineer {
			qa = true
		}
	}
	if needsQA && !qa {
		return biz.Forbidden
	}
	var grants []rolePermission
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("role_id IN ?", ids).Order("role_id, permission").Find(&grants).Error; err != nil {
		return err
	}
	run, environment, finding := !needsRun, !needsEnvironment, !needsFinding
	for _, grant := range grants {
		if grant.Permission == "test_runs:read" {
			run = true
		}
		if grant.Permission == "qa_findings:read" {
			finding = true
		}
		if grant.Permission == "target_environments:read" {
			environment = true
		}
	}
	if !run || !environment || !finding {
		return biz.Forbidden
	}
	return nil
}
