package biz

import (
	"context"
	"slices"
	"strings"
)

// ProjectRelationship is what a user is to a Project. The empty one is an
// outsider, for whom the Project does not exist.
type ProjectRelationship string

// The relationships a user can have to a Project.
const (
	ProjectOwner  ProjectRelationship = "owner"
	ProjectMember ProjectRelationship = "member" // The Project is shared with them.
	// ProjectAdministrator is an administrator who is neither of the others.
	ProjectAdministrator ProjectRelationship = "administrator"
)

// ProjectAccess is what a user may do in one Project.
type ProjectAccess struct {
	Relationship ProjectRelationship
	// Permissions are those of the user's roles that hold in the Project.
	Permissions []string
}

// May reports whether the user has permission in the Project.
func (a ProjectAccess) May(permission string) bool { return slices.Contains(a.Permissions, permission) }

// Owner reports whether the Project belongs to the user. Operations declare that
// only the owner may call them with owner_only in their access policy.
func (a ProjectAccess) Owner() bool { return a.Relationship == ProjectOwner }

// NewProjectAccess decides what user may do in a Project they are related to
// as stored: the owner, a member or nothing. Every check of a Project permission
// goes through here. A relationship can only take away from what the roles of
// the user grant.
func NewProjectAccess(user Profile, stored ProjectRelationship) ProjectAccess {
	switch {
	case stored == ProjectOwner:
		return ProjectAccess{Relationship: ProjectOwner, Permissions: slices.Clone(user.Permissions)}
	case stored == ProjectMember:
		return ProjectAccess{Relationship: ProjectMember, Permissions: collaborating(user.Permissions)}
	case user.Administrator():
		return ProjectAccess{Relationship: ProjectAdministrator, Permissions: overseeing(user.Permissions)}
	default:
		return ProjectAccess{}
	}
}

// MayRecoverProjects reports whether user may give a Project whose ownership is
// unresolved to another user, whatever their relationship to it. Administrators
// only read the Projects of others; this is the one exception. Operations
// declare it with recovery in their access policy.
func MayRecoverProjects(user Profile) bool { return user.Administrator() }

// collaborating returns those of permissions that hold in Projects that are
// shared with the user, administrators included: all but the ones of the owner.
func collaborating(permissions []string) []string {
	return slices.DeleteFunc(slices.Clone(permissions), func(p string) bool { return slices.Contains(ownerPermissions, p) })
}

// overseeing returns those of permissions that administrators have in Projects
// that are not shared with them: they inspect all but the Chat Threads.
func overseeing(permissions []string) []string {
	return slices.DeleteFunc(slices.Clone(permissions), func(p string) bool {
		return !slices.Contains(readOnlyPermissions, p) || strings.HasPrefix(p, "chat_threads:")
	})
}

// InProject reports whether permission is about what belongs to one Project,
// so that it means nothing without knowing which.
func InProject(permission string) bool {
	resource, _, _ := strings.Cut(permission, ":")
	return resource == "interactive_takeover" ||
		slices.ContainsFunc(readOnlyPermissions, func(p string) bool { return strings.HasPrefix(p, resource+":") })
}

// ProjectAccessReader reads what access to a Project depends on.
type ProjectAccessReader interface {
	// Profile returns the user with their current permissions, or NotFound.
	Profile(ctx context.Context, userID string) (Profile, error)
	// ProjectRelationship returns ProjectOwner, ProjectMember or, for anybody
	// else, empty. It returns NotFound when there is no such Project.
	ProjectRelationship(ctx context.Context, projectID, userID string) (ProjectRelationship, error)
}

// FindProjectAccess returns what user may do in the Project. It returns NotFound
// to an outsider, as for a Project that does not exist.
func FindProjectAccess(ctx context.Context, repo ProjectAccessReader, user Profile, projectID string) (ProjectAccess, error) {
	stored, err := repo.ProjectRelationship(ctx, projectID, user.ID)
	if err != nil {
		return ProjectAccess{}, err
	}
	access := NewProjectAccess(user, stored)
	if access.Relationship == "" {
		return ProjectAccess{}, NotFound
	}
	return access, nil
}

// RequireProjectPermission is FindProjectAccess for what needs permission in the
// Project. It returns Forbidden to a user who has access without it.
func RequireProjectPermission(ctx context.Context, repo ProjectAccessReader, user Profile, projectID, permission string) (ProjectAccess, error) {
	access, err := FindProjectAccess(ctx, repo, user, projectID)
	if err != nil {
		return ProjectAccess{}, err
	}
	if !access.May(permission) {
		return ProjectAccess{}, Forbidden
	}
	return access, nil
}

// ProjectProfile returns the user with the permissions they have now in the
// Project, for work that goes on without them. It returns NotFound when the
// user or the Project is gone, the user is deactivated or has no access.
func ProjectProfile(ctx context.Context, repo ProjectAccessReader, projectID, userID string) (Profile, error) {
	user, err := repo.Profile(ctx, userID)
	if err != nil {
		return Profile{}, err
	}
	if !user.Active() {
		return Profile{}, NotFound
	}
	access, err := FindProjectAccess(ctx, repo, user, projectID)
	if err != nil {
		return Profile{}, err
	}
	user.Permissions = access.Permissions
	return user, nil
}
