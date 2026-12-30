package data

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type project struct {
	CreatedAt, UpdatedAt    time.Time
	ID                      string
	Slug, Name, Description string
	OwnerID                 *string
	// These come from the users table.
	OwnerName                                                                                          *string `gorm:"->"`
	OwnerDeactivated                                                                                   bool    `gorm:"->"`
	BrandOrganizationName, BrandAccentColor, BrandFooter, BrandConfidentialityNotice, BrandLogoDataURL string
	SharingEnabled                                                                                     bool
	SharingQAEngineers                                                                                 bool `gorm:"default:true"`
	SharingRequirePasswords                                                                            bool
	SharingDefaultExpiryDays                                                                           int32 `gorm:"default:7"`
	SharingMaxExpiryDays                                                                               int32 `gorm:"default:90"`
	SharingAllowPermanent                                                                              bool
	SharingAllowEvidence                                                                               bool `gorm:"default:true"`
	SharingAllowDownloads                                                                              bool `gorm:"default:true"`
}

// projectMember is a user that a Project is shared with, never its owner.
type projectMember struct{ ProjectID, UserID string }

func (p project) entity() biz.Project {
	return biz.Project{ID: p.ID, Slug: p.Slug, Name: p.Name, Description: p.Description, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		Owner: biz.UserRef{ID: value(p.OwnerID), Name: value(p.OwnerName)}, OwnerDeactivated: p.OwnerDeactivated,
		ReportBranding:  biz.ReportBranding{OrganizationName: p.BrandOrganizationName, AccentColor: p.BrandAccentColor, Footer: p.BrandFooter, ConfidentialityNotice: p.BrandConfidentialityNotice, LogoDataURL: p.BrandLogoDataURL},
		SharingSettings: biz.SharingSettings{Enabled: p.SharingEnabled, QAEngineersMayPublish: p.SharingQAEngineers, RequirePasswords: p.SharingRequirePasswords, DefaultExpiryDays: p.SharingDefaultExpiryDays, MaxExpiryDays: p.SharingMaxExpiryDays, AllowPermanent: p.SharingAllowPermanent, AllowEvidence: p.SharingAllowEvidence, AllowDownloads: p.SharingAllowDownloads}}
}

func projectError(err error) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return biz.ProjectSlugTaken
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.NotFound
	}
	return err
}

// projectColumns are those of a Project with what is known of its owner, for
// queries that start with projectsWithOwners.
const projectColumns = "projects.*, users.name AS owner_name, users.deactivated_at IS NOT NULL AS owner_deactivated"

// projectsWithOwners selects Projects with what is known of their owners.
func projectsWithOwners(db *gorm.DB) *gorm.DB {
	return db.Model(&project{}).Select(projectColumns).
		Joins("LEFT JOIN users ON users.id = projects.owner_id")
}

// sharedProjects selects the IDs of the Projects that the user owns or is a
// member of.
func sharedProjects(db *gorm.DB, userID string) *gorm.DB {
	return db.Raw("SELECT id FROM projects WHERE owner_id = ? UNION SELECT project_id FROM project_members WHERE user_id = ?", userID, userID)
}

// Projects implements biz.ProjectRepo.
func (s *Store) Projects(ctx context.Context, id string) ([]biz.Project, error) {
	q := projectsWithOwners(s.db.WithContext(ctx))
	if id != "" {
		q = q.Where("projects.id = ?", id)
	}
	var rows []project
	if err := q.Order("projects.name, projects.id").Find(&rows).Error; err != nil {
		return nil, err
	}
	if id != "" && len(rows) == 0 {
		return nil, biz.NotFound
	}
	projects := make([]biz.Project, len(rows))
	for i, row := range rows {
		projects[i] = row.entity()
	}
	return projects, nil
}

// projectsInScope selects the Projects of scope for the user. One that it does
// not know is like biz.ProjectsAccessible, so a mistake shows no other Projects.
func projectsInScope(db *gorm.DB, userID string, scope biz.ProjectScope) *gorm.DB {
	projects := db.Model(&project{})
	switch scope {
	case biz.ProjectsAll:
		return projects
	case biz.ProjectsOwned:
		return projects.Where("projects.owner_id = ?", userID)
	case biz.ProjectsShared:
		return projects.Where("projects.owner_id IS DISTINCT FROM ? AND projects.id IN (SELECT project_id FROM project_members WHERE user_id = ?)",
			userID, userID)
	default:
		return projects.Where("projects.id IN (?)", sharedProjects(db, userID))
	}
}

// ListProjects implements biz.ProjectRepo.
func (s *Store) ListProjects(ctx context.Context, userID string, filter biz.ProjectFilter, offset, limit int) ([]biz.RelatedProject, int, error) {
	db := s.db.WithContext(ctx)
	matching := projectsInScope(db, userID, filter.Scope)
	if filter.Search != "" {
		matching = matching.Where("POSITION(LOWER(?) IN LOWER(projects.name)) > 0 OR POSITION(LOWER(?) IN LOWER(projects.slug)) > 0", filter.Search, filter.Search)
	}
	matching = matching.Session(&gorm.Session{})
	var total int64
	if err := matching.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []struct {
		Project      project `gorm:"embedded"`
		Relationship string
	}
	err := projectsWithOwners(matching).
		Select(projectColumns+`, CASE
			WHEN projects.owner_id = ? THEN 'owner'
			WHEN EXISTS (SELECT FROM project_members WHERE project_id = projects.id AND user_id = ?) THEN 'member'
			ELSE '' END AS relationship`, userID, userID).
		Order("projects.name, projects.id").Offset(offset).Limit(limit).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	projects := make([]biz.RelatedProject, len(rows))
	for i, row := range rows {
		projects[i] = biz.RelatedProject{Project: row.Project.entity(), Relationship: biz.ProjectRelationship(row.Relationship)}
	}
	return projects, int(total), nil
}

// ProjectRelationship implements biz.ProjectAccessReader.
func (s *Store) ProjectRelationship(ctx context.Context, projectID, userID string) (biz.ProjectRelationship, error) {
	db := s.db.WithContext(ctx)
	var row project
	if err := db.Select("owner_id").Where("id = ?", projectID).Take(&row).Error; err != nil {
		return "", projectError(err)
	}
	if value(row.OwnerID) == userID {
		return biz.ProjectOwner, nil
	}
	var memberships int64
	err := db.Model(&projectMember{}).Where("project_id = ? AND user_id = ?", projectID, userID).Count(&memberships).Error
	if err != nil || memberships == 0 {
		return "", err
	}
	return biz.ProjectMember, nil
}

func (s *Store) InsertProject(ctx context.Context, p biz.Project, provision func() error) (biz.Project, error) {
	row := project{ID: p.ID, Slug: p.Slug, Name: p.Name, Description: p.Description, OwnerID: optional(p.Owner.ID)}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return projectError(err)
		}
		return provision()
	})
	if err != nil {
		return biz.Project{}, err
	}
	row.OwnerName = &p.Owner.Name
	return row.entity(), nil
}

// UpdateProject implements biz.ProjectRepo.
func (s *Store) UpdateProject(ctx context.Context, id, ownerID string, patch biz.ProjectPatch) (biz.Project, error) {
	changes := map[string]any{"updated_at": time.Now().UTC()}
	for column, value := range map[string]*string{"slug": patch.Slug, "name": patch.Name, "description": patch.Description} {
		if value != nil {
			changes[column] = *value
		}
	}
	if v := patch.SharingSettings; v != nil {
		changes["sharing_enabled"] = v.Enabled
		changes["sharing_qa_engineers"] = v.QAEngineersMayPublish
		changes["sharing_require_passwords"] = v.RequirePasswords
		changes["sharing_default_expiry_days"] = v.DefaultExpiryDays
		changes["sharing_max_expiry_days"] = v.MaxExpiryDays
		changes["sharing_allow_permanent"] = v.AllowPermanent
		changes["sharing_allow_evidence"] = v.AllowEvidence
		changes["sharing_allow_downloads"] = v.AllowDownloads
	}
	if v := patch.ReportBranding; v != nil {
		changes["brand_organization_name"] = v.OrganizationName
		changes["brand_accent_color"] = v.AccentColor
		changes["brand_footer"] = v.Footer
		changes["brand_confidentiality_notice"] = v.ConfidentialityNotice
		changes["brand_logo_data_url"] = v.LogoDataURL
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A new slug needs this strength, which must not be raised later: another
		// transaction could wait for it meanwhile.
		if err := lockOwnedProject(tx, "UPDATE", id, ownerID); err != nil {
			return err
		}
		if v := patch.ReportBranding; v != nil {
			var current project
			if err := tx.Where("id = ?", id).Take(&current).Error; err != nil {
				return err
			}
			if current.entity().ReportBranding != *v {
				revision := uuid.NewString()
				for _, table := range []string{"publication_drafts", "finding_publication_drafts"} {
					if err := tx.Table(table).Where("project_id = ?", id).Updates(map[string]any{"revision": revision, "reviewed": false}).Error; err != nil {
						return err
					}
				}
			}
		}
		if patch.SharingSettings != nil && !patch.SharingSettings.Enabled {
			for _, table := range []string{"share_links", "finding_share_links"} {
				if err := withdrawShares(tx, table, "project_id = ?", "sharing_disabled", id); err != nil {
					return err
				}
			}
		}
		return projectError(tx.Model(&project{}).Where("id = ?", id).Updates(changes).Error)
	})
	if err != nil {
		return biz.Project{}, err
	}
	updated, err := s.Projects(ctx, id)
	if err != nil {
		return biz.Project{}, err
	}
	return updated[0], nil
}

// DeleteProject implements biz.ProjectRepo.
func (s *Store) DeleteProject(ctx context.Context, id, ownerID string) ([]string, error) {
	var repositoryIDs []string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Holding the row keeps a Tracked Repository from being added after
		// the list below.
		if err := lockOwnedProject(tx, "UPDATE", id, ownerID); err != nil {
			return err
		}
		if err := tx.Model(&trackedRepository{}).Where("project_id = ?", id).Pluck("id", &repositoryIDs).Error; err != nil {
			return err
		}
		for _, table := range []string{"share_links", "finding_share_links"} {
			if err := withdrawShares(tx, table, "project_id = ?", "project_deleted", id); err != nil {
				return err
			}
		}
		if err := expireTestRunArtifacts(tx, id); err != nil {
			return err
		}
		if err := expireReportEditionArtifacts(tx, id); err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&project{}).Error
	})
	return repositoryIDs, err
}

// projectLockTimeout bounds how long one change may hold a Project.
const projectLockTimeout = time.Minute

// LockProject runs critical while no other process changes the QA Assets of
// the Project or deletes it. It returns NotFound when the Project is gone.
// Once started, critical gets a context that outlives ctx, because its work
// must not go on after the lock is lost.
func (s *Store) LockProject(ctx context.Context, id string, critical func(ctx context.Context) error) error {
	held, cancel := context.WithTimeout(context.WithoutCancel(ctx), projectLockTimeout)
	defer cancel()
	finished := false
	err := s.db.WithContext(held).Transaction(func(tx *gorm.DB) error {
		// This strength lets others add records that reference the Project.
		var row project
		err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Select("id").Where("id = ?", id).Take(&row).Error
		if err != nil {
			return projectError(err)
		}
		if err := critical(held); err != nil {
			return err
		}
		finished = true
		return nil
	})
	if finished {
		return nil // The transaction wrote nothing, so its end cannot undo critical.
	}
	return err
}
