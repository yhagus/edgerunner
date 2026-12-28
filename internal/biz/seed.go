package biz

import (
	"context"

	"github.com/alexedwards/argon2id"
	"github.com/google/uuid"
)

type SeedRepo interface {
	WithSeedTransaction(context.Context, func(SeedWriter) error) error
}

// SeedWriter changes roles and the administrator inside one transaction.
type SeedWriter interface {
	// EnsureSystemRole stores the role without its grants unless a system
	// role with its name exists. It returns the stored role's ID and whether
	// it was created, and fails when a custom role has the name.
	EnsureSystemRole(Role) (id string, created bool, err error)
	ReplaceGrants(string, []string) error
	EnsureAdministrator(User, string) error
}

// Seed ensures that the system roles and an administrator exist. Running it
// again restores every permission of the admin role and keeps the grants
// administrators chose for the other roles.
func Seed(ctx context.Context, repo SeedRepo, email, password string) error {
	digest, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	admin := User{ID: id.String(), Email: NormalizeEmail(email), Name: "Administrator", PasswordDigest: digest, EmailVerified: true}
	return repo.WithSeedTransaction(ctx, func(tx SeedWriter) error {
		adminRoleID, err := ensureSystemRoles(tx)
		if err != nil {
			return err
		}
		return tx.EnsureAdministrator(admin, adminRoleID)
	})
}

// SeedRoles does what Seed does for the system roles and leaves accounts alone.
func SeedRoles(ctx context.Context, repo SeedRepo) error {
	return repo.WithSeedTransaction(ctx, func(tx SeedWriter) error {
		_, err := ensureSystemRoles(tx)
		return err
	})
}

// ensureSystemRoles returns the ID of the admin role.
func ensureSystemRoles(tx SeedWriter) (string, error) {
	var adminRoleID string
	for _, role := range SystemRoles() {
		newID, err := uuid.NewV7()
		if err != nil {
			return "", err
		}
		role.ID = newID.String()
		id, created, err := tx.EnsureSystemRole(role)
		if err != nil {
			return "", err
		}
		if role.Name == RoleAdmin {
			adminRoleID = id
		}
		if created || role.Name == RoleAdmin {
			if err := tx.ReplaceGrants(id, role.Permissions); err != nil {
				return "", err
			}
		}
	}
	return adminRoleID, nil
}
