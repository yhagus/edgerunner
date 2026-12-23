package biz

import "context"

// AgentProfile is what a user adds to every agent turn they start. The one
// of a user who never saved anything is empty.
type AgentProfile struct {
	UserID string
	// Instructions is Markdown added to the agent's instructions.
	Instructions string
	// Skills are in name order.
	Skills []Skill
	// RemoteServers are in name order.
	RemoteServers []RemoteMCPServer
	Selections    []CatalogSelection

	// Catalog is the whole MCP Catalog in name order.
	Catalog []MCPCatalogEntry
}

// AgentProfileRepo stores Agent Profiles.
type AgentProfileRepo interface {
	// AgentProfile returns the profile of the user as of one moment.
	AgentProfile(ctx context.Context, userID string) (AgentProfile, error)
	// ChangeAgentProfile runs change with the user's current profile and a
	// writer for it. Changes to one profile wait for each other, and nothing
	// is saved when change fails.
	ChangeAgentProfile(ctx context.Context, userID string, change func(AgentProfile, AgentProfileWriter) error) error
	// Profile returns the user with their current permissions.
	Profile(ctx context.Context, userID string) (Profile, error)
}

// AgentProfileWriter saves parts of one user's Agent Profile. The caller has
// found the parts it changes or deletes in that profile. Saving a part with
// a new ID adds it. The returned parts carry the times they were saved.
type AgentProfileWriter interface {
	SaveInstructions(instructions string) error
	SaveSkill(s Skill) (Skill, error)
	DeleteSkill(id string) error
	SaveRemoteServer(r RemoteMCPServer) (RemoteMCPServer, error)
	DeleteRemoteServer(id string) error
	// SaveSelection returns NotFound when the catalog entry is gone.
	SaveSelection(s CatalogSelection) error
	DeleteSelection(id string) error
}

// AgentProfileUsecase manages the Agent Profile of the user each operation
// names. The caller passes the signed-in user, so nobody reaches the profile
// of someone else.
type AgentProfileUsecase struct {
	Repo    AgentProfileRepo
	Secrets *SecretCipher
	Audit   *Auditor
}

// SetInstructions replaces the user's extra instructions.
func (uc AgentProfileUsecase) SetInstructions(ctx context.Context, userID, instructions string) (err error) {
	event := AuditEvent{Action: AuditAgentProfileUpdate, TargetType: TargetAgentProfile, TargetID: userID,
		Details: map[string]any{"changed": []string{"instructions"}}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.ChangeAgentProfile(ctx, userID, func(_ AgentProfile, w AgentProfileWriter) error {
		return w.SaveInstructions(instructions)
	})
}
