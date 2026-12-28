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
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return biz.NotFound
		}
		if err := tx.Model(&shareLink{}).Where("project_id = ? AND publisher_id = ?", projectID, userID).Update("revoked", true).Error; err != nil {
			return err
		}
		if err := tx.Model(&findingShareLink{}).Where("project_id = ? AND publisher_id = ?", projectID, userID).Update("revoked", true).Error; err != nil {
			return err
		}
		return suspendScheduledRuns(tx, projectID, userID)
	})
}

// SuspendOutsiderSchedules implements biz.OutsiderWorkRepo.
func (s *Store) SuspendOutsiderSchedules(ctx context.Context, projectID, userID string) error {
	return suspendScheduledRuns(s.db.WithContext(ctx), projectID, userID)
}

// OutsiderWork implements biz.OutsiderWorkRepo.
func (s *Store) OutsiderWork(ctx context.Context, projectID, userID string) (biz.ActiveWork, error) {
	db := s.db.WithContext(ctx)
	var active []chatTurn
	err := outsiders(turns(db), "chat_threads.project_id", "chat_turns.user_id", projectID, userID).
		Where("chat_turns.ended_at IS NULL").Order("chat_turns.created_at").Find(&active).Error
	if err != nil {
		return biz.ActiveWork{}, err
	}
	var runs []testRun
	err = outsiders(db.Model(&testRun{}), "test_runs.project_id", "test_runs.launched_by", projectID, userID).
		Where("test_runs.finished_at IS NULL").Order("test_runs.created_at").Find(&runs).Error
	if err != nil {
		return biz.ActiveWork{}, err
	}
	work := biz.ActiveWork{Runs: testRunsToBiz(runs)}
	for _, turn := range active {
		work.Turns = append(work.Turns, turn.entity())
	}
	return work, nil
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

// lockParticipant reports whether the user owns the Project or is a member of it,
// and keeps that so until tx ends.
func lockParticipant(tx *gorm.DB, projectID, userID string) (bool, error) {
	var row project
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("owner_id").Where("id = ?", projectID).Take(&row).Error; err != nil {
		return false, projectError(err)
	}
	if value(row.OwnerID) == userID {
		return true, nil
	}
	var members []projectMember
	err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("project_id = ? AND user_id = ?", projectID, userID).Find(&members).Error
	return len(members) > 0, err
}

// outsiders narrows q to what belongs to a user who neither owns its Project nor
// is a member of it. The columns hold the IDs of the two. An empty projectID or
// userID stands for all. What belongs to nobody is left out.
func outsiders(q *gorm.DB, projectColumn, userColumn, projectID, userID string) *gorm.DB {
	if projectID != "" {
		q = q.Where(projectColumn+" = ?", projectID)
	}
	if userID != "" {
		q = q.Where(userColumn+" = ?", userID)
	}
	return q.Where(userColumn + " IS NOT NULL").
		Where("NOT EXISTS (SELECT FROM projects WHERE projects.id = " + projectColumn + " AND projects.owner_id = " + userColumn + ")").
		Where("NOT EXISTS (SELECT FROM project_members WHERE project_members.project_id = " + projectColumn + " AND project_members.user_id = " + userColumn + ")")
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
