package service

import (
	"context"
	"encoding/base64"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/chat/v1"
	commonv1 "edgerunner/api/common/v1"
	"edgerunner/internal/biz"
)

// ChatThreadService serves the Chat Threads of Projects, each to its creator
// only.
type ChatThreadService struct {
	v1.UnimplementedChatThreadServiceServer
	Chats biz.ChatUsecase
	Auth  *biz.AuthUsecase
}

// thread returns a Chat Thread that the current user created, or NotFound.
func (s *ChatThreadService) thread(ctx context.Context, projectID, id string) (biz.ChatThread, error) {
	return s.Chats.Repo.ChatThread(ctx, projectID, Current(ctx).Profile.ID, id)
}

// ChatEventsPath returns the path of the live events of a Chat Thread.
func ChatEventsPath(projectID, threadID string) string {
	return APIPrefix + "projects/" + projectID + "/chat-threads/" + threadID + "/events"
}

func (s *ChatThreadService) ListChatThreads(ctx context.Context, in *v1.ListChatThreadsRequest) (*v1.ListChatThreadsResponse, error) {
	after, err := parseThreadCursor(in.PageToken)
	if err != nil {
		return nil, err
	}
	limit := int(in.GetLimit())
	threads, err := s.Chats.Repo.ChatThreads(ctx, in.ProjectId, Current(ctx).Profile.ID, after, limit+1)
	if err != nil {
		return nil, err
	}
	out := &v1.ListChatThreadsResponse{}
	if len(threads) > limit {
		threads = threads[:limit]
		out.NextPageToken = threadCursor(threads[limit-1])
	}
	for _, thread := range threads {
		out.Items = append(out.Items, chatThreadView(thread))
	}
	return out, nil
}

// threadCursor returns the page token for what follows thread.
func threadCursor(thread biz.ChatThread) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(thread.UpdatedAt.UnixMicro(), 10) + " " + thread.ID))
}

func parseThreadCursor(token string) (biz.ChatThreadCursor, error) {
	if token == "" {
		return biz.ChatThreadCursor{}, nil
	}
	invalid := &biz.InvalidField{Code: biz.InvalidChatRequest, Field: "pageToken", Reason: "Not a token of this list"}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return biz.ChatThreadCursor{}, invalid
	}
	at, id, _ := strings.Cut(string(decoded), " ")
	micros, err := strconv.ParseInt(at, 10, 64)
	if err != nil || uuid.Validate(id) != nil {
		return biz.ChatThreadCursor{}, invalid
	}
	return biz.ChatThreadCursor{UpdatedAt: time.UnixMicro(micros).UTC(), ID: id}, nil
}

func (s *ChatThreadService) GetChatThread(ctx context.Context, in *v1.GetChatThreadRequest) (*v1.ChatThreadView, error) {
	thread, err := s.thread(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return chatThreadView(thread), nil
}

func (s *ChatThreadService) CreateChatThread(ctx context.Context, in *v1.CreateChatThreadRequest) (*v1.ChatThreadView, error) {
	overrides, err := branchOverrides(in.BranchOverrides)
	if err != nil {
		return nil, err
	}
	thread, err := s.Chats.Create(ctx, biz.ChatThread{ProjectID: in.ProjectId, Title: in.Title, EnvironmentID: in.TargetEnvironmentId,
		Overrides: overrides, Creator: Current(ctx).Profile.Ref()})
	if err != nil {
		return nil, err
	}
	return chatThreadView(thread), nil
}

func (s *ChatThreadService) UpdateChatThread(ctx context.Context, in *v1.UpdateChatThreadRequest) (*v1.ChatThreadView, error) {
	overrides, err := optionalOverrides(in.BranchOverrides)
	if err != nil {
		return nil, err
	}
	thread, err := s.Chats.Update(ctx, in.ProjectId, Current(ctx).Profile.ID, in.Id, biz.ChatThreadPatch{Title: in.Title, EnvironmentID: in.TargetEnvironmentId, Overrides: overrides})
	if err != nil {
		return nil, err
	}
	return chatThreadView(thread), nil
}

func (s *ChatThreadService) DeleteChatThread(ctx context.Context, in *v1.DeleteChatThreadRequest) (*v1.DeleteChatThreadResponse, error) {
	if err := s.Chats.Delete(ctx, in.ProjectId, Current(ctx).Profile.ID, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteChatThreadResponse{}, nil
}

func (s *ChatThreadService) CreateChatTurn(ctx context.Context, in *v1.CreateChatTurnRequest) (*v1.ChatTurnView, error) {
	overrides, err := optionalOverrides(in.BranchOverrides)
	if err != nil {
		return nil, err
	}
	var files []biz.ChatAttachment
	for _, file := range in.Attachments {
		files = append(files, biz.ChatAttachment{Name: file.GetName(), Data: file.GetData()})
	}
	turn, err := s.Chats.Send(ctx, in.ProjectId, in.ThreadId, Current(ctx).Profile.Ref(), biz.ChatPrompt{Text: in.Prompt, Attachments: files,
		AuthProfileID: in.AuthProfileId, Model: in.Model, EnvironmentID: in.TargetEnvironmentId, Overrides: overrides,
		SlowMotion: time.Duration(in.SlowMotionMs) * time.Millisecond})
	if err != nil {
		return nil, err
	}
	return chatTurnView(ctx, turn), nil
}

func (s *ChatThreadService) ListChatTurns(ctx context.Context, in *v1.ListChatTurnsRequest) (*v1.ListChatTurnsResponse, error) {
	before := 0
	if in.PageToken != "" {
		var err error
		if before, err = strconv.Atoi(in.PageToken); err != nil || before < 1 || before > math.MaxInt32 {
			return nil, &biz.InvalidField{Code: biz.InvalidChatRequest, Field: "pageToken", Reason: "Not a token of this list"}
		}
	}
	thread, err := s.thread(ctx, in.ProjectId, in.ThreadId)
	if err != nil {
		return nil, err
	}
	turns, err := s.Chats.Repo.ChatTurns(ctx, thread, before, int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListChatTurnsResponse{}
	for _, turn := range turns {
		out.Items = append(out.Items, chatTurnView(ctx, turn))
	}
	if len(turns) > 0 && turns[len(turns)-1].Number > 1 { // They count from 1 without gaps.
		out.NextPageToken = strconv.Itoa(turns[len(turns)-1].Number)
	}
	return out, nil
}

func (s *ChatThreadService) GetChatTurn(ctx context.Context, in *v1.GetChatTurnRequest) (*v1.ChatTurnView, error) {
	thread, err := s.thread(ctx, in.ProjectId, in.ThreadId)
	if err != nil {
		return nil, err
	}
	turn, err := s.Chats.Repo.ChatTurn(ctx, thread, in.Id)
	if err != nil {
		return nil, err
	}
	out := chatTurnView(ctx, turn)
	if in.IncludeAttachments && len(turn.Attachments) > 0 {
		if err := s.Chats.Repo.LoadChatAttachments(ctx, turn.ID, turn.Attachments); err != nil {
			return nil, err
		}
		for i, file := range turn.Attachments {
			out.Attachments[i].Data = file.Data
		}
	}
	return out, nil
}

func (s *ChatThreadService) CancelChatTurn(ctx context.Context, in *v1.CancelChatTurnRequest) (*v1.ChatTurnView, error) {
	turn, err := s.Chats.Cancel(ctx, in.ProjectId, Current(ctx).Profile.ID, in.Id, in.TurnId)
	if err != nil {
		return nil, err
	}
	return chatTurnView(ctx, turn), nil
}

func (s *ChatThreadService) CreateChatEventLink(ctx context.Context, in *v1.CreateChatEventLinkRequest) (*v1.CreateChatEventLinkResponse, error) {
	if _, err := s.thread(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	path := ChatEventsPath(in.ProjectId, in.Id)
	url, expiresAt, err := SignedURL(ctx, s.Auth, path, path)
	if err != nil {
		return nil, err
	}
	return &v1.CreateChatEventLinkResponse{Url: url, ExpiresAt: timestamppb.New(expiresAt)}, nil
}

// optionalOverrides returns nil when the request leaves the overrides out.
func optionalOverrides(in *commonv1.BranchOverrides) (*map[string]string, error) {
	if in == nil {
		return nil, nil
	}
	overrides, err := branchOverrides(in.Values)
	return &overrides, err
}

func chatThreadView(t biz.ChatThread) *v1.ChatThreadView {
	out := &v1.ChatThreadView{Id: t.ID, ProjectId: t.ProjectID, Title: t.Title, TargetEnvironmentId: t.EnvironmentID,
		CreatedBy: userRef(t.Creator), CreatedAt: timestamppb.New(t.CreatedAt), UpdatedAt: timestamppb.New(t.UpdatedAt)}
	for _, id := range slices.Sorted(maps.Keys(t.Overrides)) {
		out.BranchOverrides = append(out.BranchOverrides, &commonv1.BranchOverride{RepositoryId: id, Ref: t.Overrides[id]})
	}
	if active := t.Active; active != nil {
		out.ActiveTurn = &v1.ActiveChatTurn{Id: active.ID, Number: int32(active.Number), Status: string(active.Status), User: userRef(active.User)}
	}
	return out
}

// chatTurnView returns a turn as the current user may see it.
func chatTurnView(ctx context.Context, t biz.ChatTurn) *v1.ChatTurnView {
	out := &v1.ChatTurnView{Id: t.ID, ThreadId: t.ThreadID, Number: int32(t.Number), Status: string(t.Status), User: userRef(t.User),
		Prompt: t.Prompt, TargetEnvironmentId: t.EnvironmentID, TargetEnvironmentName: t.EnvironmentName, Model: t.Model,
		SlowMotionMs: int32(t.SlowMotion.Milliseconds()),
		ItemsSeq:     int32(t.Activity.Seq), ItemsTruncated: t.Activity.Truncated,
		Usage: chatUsageView(ctx, t.Usage), Assets: chatAssetsView(t.Assets),
		CreatedAt: timestamppb.New(t.CreatedAt), StartedAt: optionalTime(t.StartedAt), EndedAt: optionalTime(t.EndedAt),
		WaitingForRunnerSince: optionalTime(t.WaitingSince)}
	if t.User.ID == Current(ctx).Profile.ID {
		out.AuthProfileId = t.AuthProfileID
	}
	if t.Failure != nil {
		out.Failure = &v1.ChatTurnFailure{Code: string(t.Failure.Code), Message: t.Failure.Message}
	}
	for _, file := range t.Attachments {
		out.Attachments = append(out.Attachments, &v1.ChatAttachmentView{Name: file.Name, MediaType: file.MediaType, Size: int32(file.Size)})
	}
	for _, r := range t.Repositories {
		out.Repositories = append(out.Repositories, &v1.ChatTurnRepository{RepositoryId: r.RepositoryID, RepositoryName: r.RepositoryName,
			Folder: r.Folder, Ref: r.Ref, Source: string(r.Source), Commit: r.Commit})
	}
	for _, item := range t.Activity.Items {
		out.Items = append(out.Items, chatItemView(item))
	}
	return out
}

func chatItemView(item biz.ChatItem) *v1.ChatItem {
	out := &v1.ChatItem{Type: string(item.Type), Text: item.Text, Notice: string(item.Notice)}
	if tool := item.Tool; item.Type == biz.ChatItemTool {
		out.Tool = &v1.ChatToolUse{Name: tool.Name, Input: tool.Input, InputTruncated: tool.InputTruncated, Status: string(tool.Status),
			Output: tool.Output, OutputTruncated: tool.OutputTruncated}
	}
	return out
}

// chatUsageView leaves out the cost for users who may not see it.
func chatUsageView(ctx context.Context, u biz.TurnUsage) *v1.ChatTurnUsage {
	if !allowed(ctx, "usage:read") {
		u.CostUSD, u.CostKnown = 0, false
	}
	return &v1.ChatTurnUsage{InputTokens: clampInt32(u.InputTokens), OutputTokens: clampInt32(u.OutputTokens),
		CacheCreationTokens: clampInt32(u.CacheCreationTokens), CacheReadTokens: clampInt32(u.CacheReadTokens), ModelCalls: clampInt32(u.ModelCalls),
		CostUsd: u.CostUSD, CostKnown: u.CostKnown, DurationMs: clampInt32(u.Duration.Milliseconds()), ModelDurationMs: clampInt32(u.ModelDuration.Milliseconds())}
}

// clampInt32 fits a count into a field that JSON carries as a number.
func clampInt32(n int64) int32 { return int32(min(max(n, 0), math.MaxInt32)) }

func chatAssetsView(a biz.ChatAssets) *v1.ChatTurnAssets {
	out := &v1.ChatTurnAssets{Status: string(a.Status), CommitSha: a.CommitID, ConflictsTotal: int32(a.ConflictsTotal), SkippedTotal: int32(a.SkippedTotal),
		WorkspaceId: a.WorkspaceID}
	for _, c := range a.Conflicts {
		out.Conflicts = append(out.Conflicts, &v1.ChatAssetConflict{Path: c.Path, SavedAs: c.SavedAs})
	}
	for _, s := range a.Skipped {
		out.Skipped = append(out.Skipped, &v1.ChatSkippedAsset{Path: s.Path, Reason: string(s.Reason)})
	}
	return out
}
