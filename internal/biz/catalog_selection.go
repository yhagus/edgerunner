package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// CatalogSelection is a user's choice about one MCP Catalog entry.
type CatalogSelection struct {
	CreatedAt, UpdatedAt time.Time
	ID, EntryID          string
	// SealedValues are the parameter values encrypted for the row ID.
	SealedValues []byte
	Enabled      bool
}

// selectionValue is a parameter value in the encrypted JSON object of a
// CatalogSelection, keyed by parameter name.
type selectionValue struct {
	Value string `json:"value"`
	// Secret records that the parameter was secret when the user entered the
	// value, so that it stays hidden when an administrator makes the
	// parameter public.
	Secret bool `json:"secret"`
}

// CatalogServer is an MCP Catalog entry as one user has it. It follows the
// current definition of the entry:
//
//   - A disabled entry keeps its selections but does not run. Enabling it
//     again brings them back.
//   - Values of parameters the entry no longer has are ignored, and dropped
//     when the user next saves the selection.
//   - A new required parameter without a default keeps the server from
//     running for a user until they fill it in.
//
// Deleting an entry deletes its selections.
type CatalogServer struct {
	Entry MCPCatalogEntry
	// Enabled reports that the user switched the server on.
	Enabled    bool
	Parameters []CatalogParameter
}

// CatalogParameter is a parameter of an entry with a user's value for it.
type CatalogParameter struct {
	MCPParameter
	// HasValue reports that the user entered a value of their own.
	HasValue bool
	// VisibleValue is that value unless it is or was secret.
	VisibleValue string
	own          Secret
}

// value returns what the server receives, empty for nothing.
func (p CatalogParameter) value() Secret {
	if p.HasValue {
		return p.own
	}
	return newSecret(p.DefaultValue)
}

// MissingParameters names the required parameters without any value.
func (s CatalogServer) MissingParameters() []string {
	var missing []string
	for _, p := range s.Parameters {
		if p.Required && p.value().Reveal() == "" {
			missing = append(missing, p.Name)
		}
	}
	return missing
}

// CatalogSelectionPatch lists the changes to a selection. Values it does not
// mention stay as they are.
type CatalogSelectionPatch struct {
	Enabled *bool
	Values  []CatalogValuePatch
}

// CatalogValuePatch sets the value of a parameter, or deletes it when Value
// is nil.
type CatalogValuePatch struct {
	Name  string
	Value *string
}

// names lists the parameters patch mentions.
func (patch CatalogSelectionPatch) names() []string {
	names := make([]string, len(patch.Values))
	for i, v := range patch.Values {
		names[i] = v.Name
	}
	return names
}

// CatalogServers lists the entries p's user may enable, and the disabled
// ones they selected before.
func (uc AgentProfileUsecase) CatalogServers(p AgentProfile) ([]CatalogServer, error) {
	var servers []CatalogServer
	for _, entry := range p.Catalog {
		selection, selected := p.selection(entry.ID)
		if !entry.Enabled && !selected {
			continue
		}
		values, err := uc.selectionValues(entry, selection)
		if err != nil {
			return nil, err
		}
		servers = append(servers, newCatalogServer(entry, selection, values))
	}
	return servers, nil
}

// UpdateSelection changes the user's selection of the entry, which it starts
// when there is none. It returns NotFound for an unknown entry,
// MCPCatalogEntryDisabled when the user opts in to a disabled one,
// MCPServerNameTaken when a Remote MCP server of the user has the entry's
// name, and an InvalidField for invalid values or an enabled selection that
// lacks a required one.
func (uc AgentProfileUsecase) UpdateSelection(ctx context.Context, userID, entryID string, patch CatalogSelectionPatch) (saved CatalogServer, err error) {
	event := AuditEvent{Action: AuditMCPSelectionUpdate, TargetType: TargetMCPCatalog, TargetID: entryID, Details: map[string]any{}}
	defer func() {
		// Until the names are validated they may be anything, a secret included.
		if err == nil {
			event.Details["enabled"], event.Details["parameters"] = saved.Enabled, patch.names()
		}
		uc.Audit.Result(ctx, event, err)
	}()
	id, err := uuid.NewV7()
	if err != nil {
		return CatalogServer{}, err
	}
	err = uc.Repo.ChangeAgentProfile(ctx, userID, func(p AgentProfile, w AgentProfileWriter) error {
		i := slices.IndexFunc(p.Catalog, func(e MCPCatalogEntry) bool { return e.ID == entryID })
		if i < 0 {
			return NotFound
		}
		entry := p.Catalog[i]
		selection, selected := p.selection(entryID)
		if !selected {
			selection = CatalogSelection{ID: id.String(), EntryID: entryID}
			if slices.ContainsFunc(p.RemoteServers, func(r RemoteMCPServer) bool { return r.Name == entry.Name }) {
				return MCPServerNameTaken
			}
		}
		switchedOn := patch.Enabled != nil && *patch.Enabled && !selection.Enabled
		if !entry.Enabled && (!selected || switchedOn) {
			return MCPCatalogEntryDisabled
		}
		if patch.Enabled != nil {
			selection.Enabled = *patch.Enabled
		}
		values, err := uc.selectionValues(entry, selection)
		if err != nil {
			return err
		}
		if err := setValues(entry, values, patch.Values); err != nil {
			return err
		}
		saved = newCatalogServer(entry, selection, values)
		if missing := saved.MissingParameters(); selection.Enabled && len(missing) > 0 {
			return &InvalidField{Code: InvalidMCPParameters, Field: "parameters", Reason: "Enter a value for " + strings.Join(missing, ", ")}
		}
		plain, err := json.Marshal(values)
		if err != nil {
			return err
		}
		selection.SealedValues = uc.Secrets.Seal(selection.ID, plain)
		return w.SaveSelection(selection)
	})
	if err != nil {
		return CatalogServer{}, err
	}
	return saved, nil
}

// DeleteSelection removes the user's selection of the entry with its values,
// or returns NotFound.
func (uc AgentProfileUsecase) DeleteSelection(ctx context.Context, userID, entryID string) (err error) {
	defer func() {
		uc.Audit.Result(ctx, AuditEvent{Action: AuditMCPSelectionDelete, TargetType: TargetMCPCatalog, TargetID: entryID}, err)
	}()
	return uc.Repo.ChangeAgentProfile(ctx, userID, func(p AgentProfile, w AgentProfileWriter) error {
		selection, selected := p.selection(entryID)
		if !selected {
			return NotFound
		}
		return w.DeleteSelection(selection.ID)
	})
}

func (p AgentProfile) selection(entryID string) (CatalogSelection, bool) {
	i := slices.IndexFunc(p.Selections, func(s CatalogSelection) bool { return s.EntryID == entryID })
	if i < 0 {
		return CatalogSelection{}, false
	}
	return p.Selections[i], true
}

// selectionValues decrypts the values of s that entry still has parameters
// for. A new selection has none.
func (uc AgentProfileUsecase) selectionValues(entry MCPCatalogEntry, s CatalogSelection) (map[string]selectionValue, error) {
	stored := map[string]selectionValue{}
	if len(s.SealedValues) > 0 {
		plain, err := uc.Secrets.Open(s.ID, s.SealedValues)
		if err != nil {
			return nil, fmt.Errorf("catalog selection %s: %w", s.ID, err)
		}
		if err := json.Unmarshal(plain, &stored); err != nil {
			// The cause may quote a value.
			return nil, fmt.Errorf("catalog selection %s: malformed values", s.ID)
		}
	}
	values := map[string]selectionValue{}
	for _, p := range entry.Parameters {
		if value, ok := stored[p.Name]; ok {
			values[p.Name] = value
		}
	}
	return values, nil
}

// setValues applies changes to values, the values of a selection of entry.
func setValues(entry MCPCatalogEntry, values map[string]selectionValue, changes []CatalogValuePatch) error {
	invalid := func(reason string) error {
		return &InvalidField{Code: InvalidMCPParameters, Field: "parameters", Reason: reason}
	}
	for i, change := range changes {
		at := slices.IndexFunc(entry.Parameters, func(p MCPParameter) bool { return p.Name == change.Name })
		switch {
		case at < 0:
			return invalid("The entry has no parameter " + change.Name)
		case slices.ContainsFunc(changes[:i], func(other CatalogValuePatch) bool { return other.Name == change.Name }):
			return invalid("Parameter " + change.Name + " is listed twice")
		case change.Value == nil:
			delete(values, change.Name)
		case expandsVariables(*change.Value):
			return invalid("The value of " + change.Name + " cannot contain ${")
		default:
			values[change.Name] = selectionValue{Value: *change.Value, Secret: entry.Parameters[at].Secret}
		}
	}
	return nil
}

func newCatalogServer(entry MCPCatalogEntry, s CatalogSelection, values map[string]selectionValue) CatalogServer {
	server := CatalogServer{Entry: entry, Enabled: s.Enabled}
	for _, p := range entry.Parameters {
		value, ok := values[p.Name]
		parameter := CatalogParameter{MCPParameter: p, HasValue: ok, own: newSecret(value.Value)}
		if !p.Secret && !value.Secret {
			parameter.VisibleValue = value.Value
		}
		server.Parameters = append(server.Parameters, parameter)
	}
	return server
}
