package data

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

// ProjectMembers implements biz.ProjectMemberRepo.
func (s *Store) ProjectMembers(ctx context.Context, projectID string) ([]biz.ProjectMembership, error) {
	var rows []struct {
		ID, Name, Email string
		Owner           bool
	}
	err := s.db.WithContext(ctx).Raw(`SELECT users.id, users.name, users.email, participants.owner
		FROM (SELECT owner_id AS user_id, true AS owner FROM projects WHERE id = ? AND owner_id IS NOT NULL
			UNION ALL SELECT user_id, false FROM project_members WHERE project_id = ?) AS participants
		JOIN users ON users.id = participants.user_id
		ORDER BY participants.owner DESC, users.name, users.id`, projectID, projectID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	members := make([]biz.ProjectMembership, len(rows))
	for i, row := range rows {
		members[i] = biz.ProjectMembership{User: biz.UserRef{ID: row.ID, Name: row.Name}, Email: row.Email, Owner: row.Owner}
	}
	return members, nil
}

// AddProjectMember implements biz.ProjectMemberRepo.
func (s *Store) AddProjectMember(ctx context.Context, projectID, ownerID, userID string) (biz.ProjectMembership, error) {
	var member biz.ProjectMembership
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockOwnedProject(tx, "SHARE", projectID, ownerID); err != nil {
			return err
		}
		if userID == ownerID {
			return biz.ProjectMemberExists
		}
		// Holding the row keeps the account from being deactivated meanwhile.
		var invitee user
		err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id", "name", "email").
			Where("id = ? AND deactivated_at IS NULL", userID).Take(&invitee).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.UnknownUser
		}
		if err != nil {
			return err
		}
		err = tx.Create(&projectMember{ProjectID: projectID, UserID: userID}).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return biz.ProjectMemberExists
		}
		member = biz.ProjectMembership{User: biz.UserRef{ID: invitee.ID, Name: invitee.Name}, Email: invitee.Email}
		return err
	})
	return member, err
}

// RemoveProjectMember implements biz.ProjectMemberRepo.
func (s *Store) RemoveProjectMember(ctx context.Context, projectID, ownerID, userID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockOwnedProject(tx, "SHARE", projectID, ownerID); err != nil {
			return err
		}
		if userID == ownerID {
			return biz.ProjectOwnerNotRemovable
		}
		result := tx.Where("project_id = ? AND user_id = ?", projectID, userID).Delete(&projectMember{})
		if result.Error == nil && result.RowsAffected == 0 {
			return biz.NotFound
		}
		return result.Error
	})
}

// InvitableUsers implements biz.ProjectMemberRepo.
func (s *Store) InvitableUsers(ctx context.Context, projectID, search string, limit int) ([]biz.User, error) {
	return findUsers(s.db.WithContext(ctx).Model(&user{}).
		Where("deactivated_at IS NULL").
		Where("NOT EXISTS (SELECT FROM projects WHERE projects.id = ? AND owner_id = users.id)", projectID).
		Where("NOT EXISTS (SELECT FROM project_members WHERE project_id = ? AND user_id = users.id)", projectID), search, limit)
}

// findUsers returns the first of the users that q selects, by name, whose name or
// email address contains search. They have no more than their ID and those two.
func findUsers(q *gorm.DB, search string, limit int) ([]biz.User, error) {
	var rows []user
	if err := matchingUsers(q, search).Select("id", "name", "email").Order("name, id").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	users := make([]biz.User, len(rows))
	for i, row := range rows {
		users[i] = row.entity()
	}
	return users, nil
}

// lockOwnedProject keeps the Project and its owner as they are until tx ends. It
// returns Forbidden when the Project is not, or no longer, that of ownerID.
// Whatever changes the owner has to update the row, and so waits. It takes
// strength "NO KEY UPDATE" itself: two that shared the row would wait for each
// other.
func lockOwnedProject(tx *gorm.DB, strength, projectID, ownerID string) error {
	var row project
	if err := tx.Clauses(clause.Locking{Strength: strength}).Select("owner_id").Where("id = ?", projectID).Take(&row).Error; err != nil {
		return projectError(err)
	}
	if value(row.OwnerID) != ownerID {
		return biz.Forbidden
	}
	return nil
}
