package biz

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// maxRemoteServers is how many Remote MCP servers one user can have. Each
// one adds a connection and its tools to every turn.
const maxRemoteServers = 20

// MCPTransport is how the agent talks to a Remote MCP server.
type MCPTransport string

// The transports users may choose. A stdio server runs a command, so it
// exists in the MCP Catalog only.
const (
	MCPTransportHTTP MCPTransport = "http" // Streamable HTTP
	MCPTransportSSE  MCPTransport = "sse"
)

// RemoteMCPServer is an MCP server a user reaches over the network.
type RemoteMCPServer struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	// Name differs from every other MCP server of the user's turns.
	Name      string
	Transport MCPTransport
	// URL follows the rules of parseEndpoint.
	URL         string
	HeaderNames []string
	// SealedHeaders are the headers encrypted for the row ID.
	SealedHeaders []byte
	Enabled       bool
}

// RemoteMCPHeader is a header as the user enters it, in clear text.
type RemoteMCPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// NewRemoteMCPServer holds the values of a Remote MCP server to create.
type NewRemoteMCPServer struct {
	Name      string
	Transport MCPTransport
	URL       string
	Headers   []RemoteMCPHeader
	Enabled   bool
}

// RemoteMCPServerPatch lists the changes to a Remote MCP server; nil keeps a
// value. Headers replaces all of them.
type RemoteMCPServerPatch struct {
	Name      *string
	Transport *MCPTransport
	URL       *string
	Headers   *[]RemoteMCPHeader
	Enabled   *bool
}

// CreateRemoteServer adds a Remote MCP server to the user's profile. It
// returns MCPServerNameTaken, AgentProfileLimitReached or an InvalidField.
func (uc AgentProfileUsecase) CreateRemoteServer(ctx context.Context, userID string, in NewRemoteMCPServer) (saved RemoteMCPServer, err error) {
	event := AuditEvent{Action: AuditRemoteServerCreate, TargetType: TargetRemoteServer, Details: map[string]any{"name": in.Name}}
	defer func() { uc.auditRemoteServer(ctx, event, saved, err) }()
	id, err := uuid.NewV7()
	if err != nil {
		return RemoteMCPServer{}, err
	}
	event.TargetID = id.String()
	created := RemoteMCPServer{ID: id.String()}
	patch := RemoteMCPServerPatch{Name: &in.Name, Transport: &in.Transport, URL: &in.URL, Headers: &in.Headers, Enabled: &in.Enabled}
	err = uc.Repo.ChangeAgentProfile(ctx, userID, func(p AgentProfile, w AgentProfileWriter) error {
		if len(p.RemoteServers) >= maxRemoteServers {
			return AgentProfileLimitReached
		}
		saved, err = uc.saveRemoteServer(p, w, created, patch)
		return err
	})
	return saved, err
}

// UpdateRemoteServer applies patch to the user's Remote MCP server. Besides
// the failures of CreateRemoteServer it returns NotFound, and an
// InvalidField when patch moves the server to another URL and leaves its
// stored headers unmentioned.
func (uc AgentProfileUsecase) UpdateRemoteServer(ctx context.Context, userID, id string, patch RemoteMCPServerPatch) (saved RemoteMCPServer, err error) {
	event := AuditEvent{Action: AuditRemoteServerUpdate, TargetType: TargetRemoteServer, TargetID: id, Details: map[string]any{
		"changed": setFields(patchField{"name", patch.Name != nil}, patchField{"transport", patch.Transport != nil}, patchField{"url", patch.URL != nil},
			patchField{"headers", patch.Headers != nil}, patchField{"enabled", patch.Enabled != nil})}}
	defer func() { uc.auditRemoteServer(ctx, event, saved, err) }()
	err = uc.Repo.ChangeAgentProfile(ctx, userID, func(p AgentProfile, w AgentProfileWriter) error {
		r, err := p.remoteServer(id)
		if err != nil {
			return err
		}
		saved, err = uc.saveRemoteServer(p, w, r, patch)
		return err
	})
	return saved, err
}

// DeleteRemoteServer removes the user's Remote MCP server with its headers,
// or returns NotFound.
func (uc AgentProfileUsecase) DeleteRemoteServer(ctx context.Context, userID, id string) (err error) {
	defer func() {
		uc.Audit.Result(ctx, AuditEvent{Action: AuditRemoteServerDelete, TargetType: TargetRemoteServer, TargetID: id}, err)
	}()
	return uc.Repo.ChangeAgentProfile(ctx, userID, func(p AgentProfile, w AgentProfileWriter) error {
		if _, err := p.remoteServer(id); err != nil {
			return err
		}
		return w.DeleteRemoteServer(id)
	})
}

// auditRemoteServer records event with what was saved unless it failed. The
// URL is reduced to its host because some services put a key in the path.
func (uc AgentProfileUsecase) auditRemoteServer(ctx context.Context, event AuditEvent, saved RemoteMCPServer, err error) {
	if err == nil {
		event.Details["name"], event.Details["header_names"] = saved.Name, saved.HeaderNames
		if u, ok := parseEndpoint(saved.URL); ok {
			event.Details["host"] = u.Host
		}
	}
	uc.Audit.Result(ctx, event, err)
}

func (p AgentProfile) remoteServer(id string) (RemoteMCPServer, error) {
	i := slices.IndexFunc(p.RemoteServers, func(r RemoteMCPServer) bool { return r.ID == id })
	if i < 0 {
		return RemoteMCPServer{}, NotFound
	}
	return p.RemoteServers[i], nil
}

// saveRemoteServer applies patch to r, which is part of p or new, validates
// what changed and saves the result.
func (uc AgentProfileUsecase) saveRemoteServer(p AgentProfile, w AgentProfileWriter, r RemoteMCPServer, patch RemoteMCPServerPatch) (RemoteMCPServer, error) {
	if patch.Name != nil && *patch.Name != r.Name {
		if err := p.checkFreeServerName(*patch.Name); err != nil {
			return RemoteMCPServer{}, err
		}
		r.Name = *patch.Name
	}
	if patch.Transport != nil {
		r.Transport = *patch.Transport
	}
	if patch.Enabled != nil {
		r.Enabled = *patch.Enabled
	}
	if patch.URL != nil {
		u, ok := parseEndpoint(*patch.URL)
		if !ok {
			return RemoteMCPServer{}, &InvalidField{Code: InvalidRemoteMCPURL, Field: "url", Reason: EndpointRules}
		}
		moved := u.String() != r.URL
		if moved && len(r.HeaderNames) > 0 && patch.Headers == nil {
			return RemoteMCPServer{}, &InvalidField{Code: RemoteMCPHeadersRequired, Field: "headers", Reason: "Enter the headers again to change the URL"}
		}
		r.URL = u.String()
	}
	if patch.Headers != nil {
		if err := checkRemoteHeaders(*patch.Headers); err != nil {
			return RemoteMCPServer{}, err
		}
		plain, err := json.Marshal(*patch.Headers)
		if err != nil {
			return RemoteMCPServer{}, err
		}
		r.SealedHeaders = uc.Secrets.Seal(r.ID, plain)
		r.HeaderNames = make([]string, len(*patch.Headers))
		for i, h := range *patch.Headers {
			r.HeaderNames[i] = h.Name
		}
	}
	return w.SaveRemoteServer(r)
}

// checkFreeServerName refuses a name for a Remote MCP server that any other
// server of the user's turns has or may get.
func (p AgentProfile) checkFreeServerName(name string) error {
	if err := checkMCPServerName(name); err != nil {
		return err
	}
	if slices.ContainsFunc(p.RemoteServers, func(r RemoteMCPServer) bool { return r.Name == name }) ||
		slices.ContainsFunc(p.Catalog, func(e MCPCatalogEntry) bool { return e.Name == name }) {
		return MCPServerNameTaken
	}
	return nil
}

// clientHeaders are the headers the HTTP client and the MCP protocol set
// themselves, in lower case.
var clientHeaders = []string{
	"accept", "connection", "content-length", "content-type", "expect", "host", "keep-alive", "last-event-id",
	"mcp-protocol-version", "mcp-session-id", "te", "trailer", "transfer-encoding", "upgrade",
}

// checkRemoteHeaders applies the rules that go beyond the syntax of a header,
// which the API declares.
func checkRemoteHeaders(headers []RemoteMCPHeader) error {
	invalid := func(reason string) error {
		return &InvalidField{Code: InvalidRemoteMCPHeaders, Field: "headers", Reason: reason}
	}
	names := make([]string, len(headers))
	for i, h := range headers {
		if expandsVariables(h.Value) {
			return invalid("The value of header " + h.Name + " cannot contain ${")
		}
		names[i] = h.Name
	}
	if reason := checkHeaderNames(names, "the agent"); reason != "" {
		return invalid(reason)
	}
	return nil
}

// checkHeaderNames returns why nobody can choose headers with these names for a
// request that sender makes, or empty.
func checkHeaderNames(names []string, sender string) string {
	seen := map[string]bool{}
	for _, name := range names {
		key := strings.ToLower(name)
		switch {
		case slices.Contains(clientHeaders, key) || strings.HasPrefix(key, "proxy-"):
			return "Header " + name + " is set by " + sender + " itself"
		case seen[key]:
			return "Header " + name + " is listed twice"
		}
		seen[key] = true
	}
	return ""
}
