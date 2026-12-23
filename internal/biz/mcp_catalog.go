package biz

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// MCPCatalogEntry is a local stdio MCP server that users may enable.
//
// Command identifies an executable of the runner image: lower-case letters,
// digits and hyphens, so it can hold neither a path nor arguments. The
// runner starts /opt/runner/mcp/<Command> directly, without a shell and
// without arguments, and passes every parameter as the environment variable
// EnvironmentName returns. Name and Command never change, because users gave
// their parameter values to this server.
type MCPCatalogEntry struct {
	CreatedAt, UpdatedAt       time.Time
	ID                         string
	Name, Description, Command string
	Parameters                 []MCPParameter
	// Enabled entries are open for selection and started for who selected
	// them.
	Enabled bool
}

// MCPParameter is a setting users fill in for a catalog entry.
type MCPParameter struct {
	Name, Description string
	Secret, Required  bool
	// DefaultValue applies when the user gave no value. It is public, so a
	// secret parameter has none.
	DefaultValue string
}

// EnvironmentName is the variable that carries the parameter. The fixed
// prefix keeps every catalog entry, however it is written, from setting a
// variable that changes how a program runs, such as NODE_OPTIONS or PATH.
func (p MCPParameter) EnvironmentName() string { return "MCP_PARAM_" + p.Name }

// MCPCatalogRepo stores the MCP Catalog.
type MCPCatalogRepo interface {
	// MCPCatalog lists all entries by name.
	MCPCatalog(ctx context.Context) ([]MCPCatalogEntry, error)
	// InsertCatalogEntry returns MCPServerNameTaken when another entry has
	// the name.
	InsertCatalogEntry(ctx context.Context, e MCPCatalogEntry) (MCPCatalogEntry, error)
	// UpdateCatalogEntry locks the entry, lets change edit it and saves the
	// result, or nothing when change fails.
	UpdateCatalogEntry(ctx context.Context, id string, change func(*MCPCatalogEntry) error) (MCPCatalogEntry, error)
	// DeleteCatalogEntry removes the entry and all selections of it.
	DeleteCatalogEntry(ctx context.Context, id string) error
}

// MCPCatalogPatch lists the changes to a catalog entry; nil keeps a value.
type MCPCatalogPatch struct {
	Description *string
	Parameters  *[]MCPParameter
	Enabled     *bool
}

// MCPCatalogUsecase manages the MCP Catalog.
type MCPCatalogUsecase struct {
	Repo  MCPCatalogRepo
	Audit *Auditor
}

// Create adds e, whose ID and times it sets.
func (uc MCPCatalogUsecase) Create(ctx context.Context, e MCPCatalogEntry) (_ MCPCatalogEntry, err error) {
	event := AuditEvent{Action: AuditMCPCatalogCreate, TargetType: TargetMCPCatalog, Details: map[string]any{
		"name": e.Name, "command": e.Command, "parameters": parameterNames(e.Parameters), "enabled": e.Enabled}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	id, err := uuid.NewV7()
	if err != nil {
		return MCPCatalogEntry{}, err
	}
	e.ID, event.TargetID = id.String(), id.String()
	if err := checkMCPServerName(e.Name); err != nil {
		return MCPCatalogEntry{}, err
	}
	if err := checkMCPParameters(e.Parameters); err != nil {
		return MCPCatalogEntry{}, err
	}
	return uc.Repo.InsertCatalogEntry(ctx, e)
}

// Update applies patch to the entry. Users' selections stay as they are and
// follow the new definition, see CatalogServer.
func (uc MCPCatalogUsecase) Update(ctx context.Context, id string, patch MCPCatalogPatch) (_ MCPCatalogEntry, err error) {
	event := AuditEvent{Action: AuditMCPCatalogUpdate, TargetType: TargetMCPCatalog, TargetID: id, Details: map[string]any{
		"changed": setFields(patchField{"description", patch.Description != nil}, patchField{"parameters", patch.Parameters != nil}, patchField{"enabled", patch.Enabled != nil})}}
	if patch.Parameters != nil {
		event.Details["parameters"] = parameterNames(*patch.Parameters)
	}
	if patch.Enabled != nil {
		event.Details["enabled"] = *patch.Enabled
	}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.UpdateCatalogEntry(ctx, id, patch.apply)
}

// Delete removes the entry and all selections of it.
func (uc MCPCatalogUsecase) Delete(ctx context.Context, id string) (err error) {
	defer func() {
		uc.Audit.Result(ctx, AuditEvent{Action: AuditMCPCatalogDelete, TargetType: TargetMCPCatalog, TargetID: id}, err)
	}()
	return uc.Repo.DeleteCatalogEntry(ctx, id)
}

func (patch MCPCatalogPatch) apply(e *MCPCatalogEntry) error {
	if patch.Description != nil {
		e.Description = *patch.Description
	}
	if patch.Enabled != nil {
		e.Enabled = *patch.Enabled
	}
	if patch.Parameters != nil {
		e.Parameters = *patch.Parameters
	}
	return checkMCPParameters(e.Parameters)
}

func parameterNames(parameters []MCPParameter) []string {
	names := make([]string, len(parameters))
	for i, p := range parameters {
		names[i] = p.Name
	}
	return names
}

func checkMCPParameters(parameters []MCPParameter) error {
	invalid := func(reason string) error {
		return &InvalidField{Code: InvalidMCPParameters, Field: "parameters", Reason: reason}
	}
	for i, p := range parameters {
		switch {
		case slices.ContainsFunc(parameters[:i], func(other MCPParameter) bool { return other.Name == p.Name }):
			return invalid("Parameter " + p.Name + " is listed twice")
		case p.Secret && p.DefaultValue != "":
			return invalid("Secret parameter " + p.Name + " cannot have a default value, which every user would see")
		case expandsVariables(p.DefaultValue):
			return invalid("The default value of " + p.Name + " cannot contain ${")
		}
	}
	return nil
}

// PlatformMCPServer is the name of the built-in Platform MCP server.
const PlatformMCPServer = "platform"

// runtimeMCPServers are names Claude Code reserves for its own servers. It
// skips a configured server with such a name.
var runtimeMCPServers = []string{"workspace", "computer-use", "ide"}

// checkMCPServerName refuses names that belong to servers every agent turn
// may have.
func checkMCPServerName(name string) error {
	if name == PlatformMCPServer || slices.Contains(runtimeMCPServers, name) ||
		strings.HasPrefix(name, "claude") || strings.HasPrefix(name, "anthropic") {
		return &InvalidField{Code: MCPServerNameReserved, Field: "name", Reason: "This name is reserved for a built-in server"}
	}
	return nil
}

// expandsVariables reports whether Claude Code would replace part of an MCP
// configuration value with a variable of its environment, which holds the
// credentials of the turn's Auth Profile. It knows no way to escape ${.
func expandsVariables(value string) bool { return strings.Contains(value, "${") }
