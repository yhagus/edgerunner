package service

import (
	"cmp"
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/usage/v1"
	"edgerunner/internal/biz"
)

// UsageService serves what Chat Thread turns consumed.
type UsageService struct {
	v1.UnimplementedUsageServiceServer
	Usage    biz.UsageRepo
	Projects biz.ProjectRepo
}

// usageNamePermissions says who may see the names of the groups. Users' names
// show up all over a Project.
var usageNamePermissions = map[biz.UsageGrouping]string{
	biz.UsageByProject:    "projects:read",
	biz.UsageByChatThread: "chat_threads:read", // A title quotes a prompt.
}

func (s *UsageService) ListUsage(ctx context.Context, in *v1.ListUsageRequest) (*v1.ListUsageResponse, error) {
	by := cmp.Or(biz.UsageGrouping(in.GroupBy), biz.UsageByProject)
	filter := biz.UsageFilter{ProjectIDs: in.ProjectIds, UserIDs: in.UserIds, ChatThreadIDs: in.ChatThreadIds}
	var err error
	if filter.From, err = usageTime("from", in.From); err != nil {
		return nil, err
	}
	if filter.To, err = usageTime("to", in.To); err != nil {
		return nil, err
	}
	user := Current(ctx).Profile
	if !user.Administrator() {
		filter.SharedWith = user.ID
	}
	report, err := s.Usage.Usage(ctx, by, filter, offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	named, err := s.namesFor(ctx, by)
	if err != nil {
		return nil, err
	}
	out := &v1.ListUsageResponse{Totals: usageTotalsView(report.Totals), Total: int32(report.Count), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, group := range report.Groups {
		item := &v1.UsageGroup{Id: group.ID, Deleted: group.Deleted, ProjectId: group.ProjectID, Totals: usageTotalsView(group.UsageTotals)}
		if named(group) {
			item.Name = group.Name
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// namesFor returns which groups of a report show their names to the current
// user.
func (s *UsageService) namesFor(ctx context.Context, by biz.UsageGrouping) (func(biz.UsageGroup) bool, error) {
	needed := usageNamePermissions[by]
	permitted := needed == "" || allowed(ctx, needed)
	if by != biz.UsageByChatThread || !permitted {
		return func(biz.UsageGroup) bool { return permitted }, nil
	}
	// Administrators see the usage of Projects whose Chat Threads they may not
	// read.
	user := Current(ctx).Profile
	projects, err := s.Projects.UserProjects(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	shared := make(map[string]bool, len(projects))
	for _, p := range projects {
		shared[p.ID] = true
	}
	return func(group biz.UsageGroup) bool { return shared[group.ProjectID] }, nil
}

// allowed reports whether the current user has the permission, in the
// Project of the request if there is one.
func allowed(ctx context.Context, permission string) bool {
	return Current(ctx).Profile.May(permission)
}

func usageTime(field string, at *timestamppb.Timestamp) (*time.Time, error) {
	if at == nil {
		return nil, nil
	}
	if err := at.CheckValid(); err != nil {
		return nil, &biz.InvalidField{Code: biz.InvalidUsagePeriod, Field: field, Reason: "Must be a date and time"}
	}
	return new(at.AsTime()), nil
}

func usageTotalsView(t biz.UsageTotals) *v1.UsageTotals {
	view := &v1.UsageTotals{Turns: float64(t.Turns), UnreportedTurns: float64(t.Unreported),
		InputTokens: float64(t.InputTokens), OutputTokens: float64(t.OutputTokens),
		CacheCreationTokens: float64(t.CacheCreationTokens), CacheReadTokens: float64(t.CacheReadTokens),
		TotalTokens: float64(t.InputTokens + t.OutputTokens + t.CacheCreationTokens + t.CacheReadTokens),
		ModelCalls:  float64(t.ModelCalls), UnknownCostTurns: float64(t.UnknownCost),
		DurationMs: float64(t.Duration.Milliseconds()), ModelDurationMs: float64(t.ModelDuration.Milliseconds())}
	if t.CostUSD != nil {
		view.Cost = &v1.UsageCost{Usd: *t.CostUSD}
	}
	return view
}
