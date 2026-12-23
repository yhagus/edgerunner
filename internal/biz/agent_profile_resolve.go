package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// ResolvedAgentProfile is what a user's Agent Profile adds to one agent turn:
// only what is enabled, complete and still in the MCP Catalog. The names of
// all servers differ from each other and from PlatformMCPServer. No URL,
// header or parameter value contains ${, so Claude Code expands nothing when
// they are written to its MCP configuration.
type ResolvedAgentProfile struct {
	Instructions   string
	Skills         []ResolvedSkill
	RemoteServers  []ResolvedRemoteServer
	CatalogServers []ResolvedCatalogServer
}

// ResolvedSkill is a Skill to write to skills/<Name>/SKILL.md.
type ResolvedSkill struct{ Name, Content string }

// ResolvedRemoteServer is a Remote MCP server to connect to.
type ResolvedRemoteServer struct {
	Name      string
	Transport MCPTransport
	URL       string
	Headers   map[string]Secret
}

// ResolvedCatalogServer is a local MCP server to start. Command identifies
// the executable, see MCPCatalogEntry. Environment is all the server may
// receive: the runner must not pass on its own environment, which holds the
// token of the Auth Profile.
type ResolvedCatalogServer struct {
	Name, Command string
	// Environment holds a value for each parameter that has one, secret or
	// not, by variable name.
	Environment map[string]Secret
}

// Resolve returns the Agent Profile userID prompts with. Like
// AuthProfileUsecase.Resolve it reads current data, so call it when the turn
// starts and never store or queue the result. A user without the permission
// to read their profile gets an empty one, a deactivated user
// AccountDeactivated.
func (uc AgentProfileUsecase) Resolve(ctx context.Context, userID string) (ResolvedAgentProfile, error) {
	user, err := uc.Repo.Profile(ctx, userID)
	if err != nil {
		return ResolvedAgentProfile{}, err
	}
	if !user.Active() {
		return ResolvedAgentProfile{}, AccountDeactivated
	}
	if !slices.Contains(user.Permissions, "agent_profiles:read") {
		return ResolvedAgentProfile{}, nil
	}
	profile, err := uc.Repo.AgentProfile(ctx, userID)
	if err != nil {
		return ResolvedAgentProfile{}, err
	}
	resolved := ResolvedAgentProfile{Instructions: profile.Instructions}
	for _, s := range profile.Skills {
		if s.Enabled {
			resolved.Skills = append(resolved.Skills, ResolvedSkill{Name: s.Name, Content: s.Content})
		}
	}
	for _, r := range profile.RemoteServers {
		if !r.Enabled {
			continue
		}
		headers, err := uc.openHeaders(r)
		if err != nil {
			return ResolvedAgentProfile{}, err
		}
		resolved.RemoteServers = append(resolved.RemoteServers, ResolvedRemoteServer{Name: r.Name, Transport: r.Transport, URL: r.URL, Headers: headers})
	}
	catalog, err := uc.CatalogServers(profile)
	if err != nil {
		return ResolvedAgentProfile{}, err
	}
	for _, c := range catalog {
		if !c.Entry.Enabled || !c.Enabled || len(c.MissingParameters()) > 0 {
			continue
		}
		server := ResolvedCatalogServer{Name: c.Entry.Name, Command: c.Entry.Command, Environment: map[string]Secret{}}
		for _, p := range c.Parameters {
			if value := p.value(); value.Reveal() != "" {
				server.Environment[p.EnvironmentName()] = value
			}
		}
		resolved.CatalogServers = append(resolved.CatalogServers, server)
	}
	return resolved, nil
}

func (uc AgentProfileUsecase) openHeaders(r RemoteMCPServer) (map[string]Secret, error) {
	plain, err := uc.Secrets.Open(r.ID, r.SealedHeaders)
	if err != nil {
		return nil, fmt.Errorf("remote MCP server %s: %w", r.ID, err)
	}
	var headers []RemoteMCPHeader
	if err := json.Unmarshal(plain, &headers); err != nil {
		// The cause may quote a value.
		return nil, fmt.Errorf("remote MCP server %s: malformed headers", r.ID)
	}
	out := make(map[string]Secret, len(headers))
	for _, h := range headers {
		out[h.Name] = newSecret(h.Value)
	}
	return out, nil
}
