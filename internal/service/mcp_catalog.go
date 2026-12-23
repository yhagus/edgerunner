package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/mcpcatalog/v1"
	"edgerunner/internal/biz"
)

// MCPCatalogService serves the MCP Catalog.
type MCPCatalogService struct {
	v1.UnimplementedMcpCatalogServiceServer
	Catalog biz.MCPCatalogUsecase
}

func (s *MCPCatalogService) ListMcpCatalogEntries(ctx context.Context, _ *v1.ListMcpCatalogEntriesRequest) (*v1.ListMcpCatalogEntriesResponse, error) {
	entries, err := s.Catalog.Repo.MCPCatalog(ctx)
	if err != nil {
		return nil, err
	}
	out := &v1.ListMcpCatalogEntriesResponse{}
	for _, e := range entries {
		out.Items = append(out.Items, mcpCatalogEntryView(e))
	}
	return out, nil
}

func (s *MCPCatalogService) CreateMcpCatalogEntry(ctx context.Context, in *v1.CreateMcpCatalogEntryRequest) (*v1.McpCatalogEntryView, error) {
	entry, err := s.Catalog.Create(ctx, biz.MCPCatalogEntry{Name: in.Name, Description: in.Description, Command: in.Command,
		Parameters: mcpParameters(in.Parameters), Enabled: enabledByDefault(in.Enabled)})
	if err != nil {
		return nil, err
	}
	return mcpCatalogEntryView(entry), nil
}

func (s *MCPCatalogService) UpdateMcpCatalogEntry(ctx context.Context, in *v1.UpdateMcpCatalogEntryRequest) (*v1.McpCatalogEntryView, error) {
	patch := biz.MCPCatalogPatch{Description: in.Description, Enabled: in.Enabled}
	if in.Parameters != nil {
		parameters := mcpParameters(in.Parameters)
		patch.Parameters = &parameters
	}
	entry, err := s.Catalog.Update(ctx, in.Id, patch)
	if err != nil {
		return nil, err
	}
	return mcpCatalogEntryView(entry), nil
}

func (s *MCPCatalogService) DeleteMcpCatalogEntry(ctx context.Context, in *v1.DeleteMcpCatalogEntryRequest) (*v1.DeleteMcpCatalogEntryResponse, error) {
	if err := s.Catalog.Delete(ctx, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteMcpCatalogEntryResponse{}, nil
}

func mcpParameters(in *v1.McpParameters) []biz.MCPParameter {
	parameters := make([]biz.MCPParameter, len(in.GetValues()))
	for i, p := range in.GetValues() {
		parameters[i] = biz.MCPParameter{Name: p.Name, Description: p.Description, Secret: p.Secret, Required: p.Required, DefaultValue: p.DefaultValue}
	}
	return parameters
}

func mcpCatalogEntryView(e biz.MCPCatalogEntry) *v1.McpCatalogEntryView {
	view := &v1.McpCatalogEntryView{Id: e.ID, Name: e.Name, Description: e.Description, Command: e.Command, Enabled: e.Enabled,
		CreatedAt: timestamppb.New(e.CreatedAt), UpdatedAt: timestamppb.New(e.UpdatedAt)}
	for _, p := range e.Parameters {
		view.Parameters = append(view.Parameters, &v1.McpParameter{Name: p.Name, Description: p.Description, Secret: p.Secret, Required: p.Required, DefaultValue: p.DefaultValue})
	}
	return view
}

// enabledByDefault reads the optional enabled field of a create request.
func enabledByDefault(enabled *bool) bool { return enabled == nil || *enabled }
