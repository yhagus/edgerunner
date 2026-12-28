package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

// maxTurnPageBytes bounds the activity in one page of turns.
const maxTurnPageBytes = 2 << 20

type chatThread struct {
	ID, ProjectID   string
	Title           string
	EnvironmentID   *string
	BranchOverrides map[string]string `gorm:"serializer:json"`
	SessionID       string
	TranscriptID    *string
	SavedTurn       int
	SessionCostUSD  float64 `gorm:"column:session_cost_usd"`
	CreatedBy       *string
	CreatedByName   string
	CreatedAt       time.Time
	UpdatedAt       time.Time `gorm:"autoUpdateTime:false"`
}

func (t chatThread) entity() biz.ChatThread {
	return biz.ChatThread{ID: t.ID, ProjectID: t.ProjectID, Title: t.Title, EnvironmentID: value(t.EnvironmentID), Overrides: t.BranchOverrides,
		Creator:      biz.UserRef{ID: value(t.CreatedBy), Name: t.CreatedByName},
		Conversation: biz.ChatConversation{SessionID: t.SessionID, TranscriptID: value(t.TranscriptID), SavedTurn: t.SavedTurn, CostUSD: t.SessionCostUSD},
		CreatedAt:    t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

type chatTurn struct {
	ID, ThreadID                string
	Number                      int
	Status                      biz.ChatTurnStatus
	FailureCode, FailureMessage string
	UserID                      *string
	UserName                    string
	Prompt                      string
	Attachments                 []biz.ChatAttachment `gorm:"serializer:json"`
	EnvironmentID               *string
	EnvironmentName             string
	Repositories                []chatRepository `gorm:"serializer:json"`
	AuthProfileID               *string
	Model                       string
	SlowMotionMs                int64
	Activity                    []biz.ChatItem `gorm:"serializer:json"`
	ActivitySeq                 int
	ActivityBytes               int
	ActivityTruncated           bool
	InputTokens, OutputTokens   int64
	CacheCreationTokens         int64
	CacheReadTokens             int64
	ModelCalls                  int64
	CostUSD                     float64 `gorm:"column:cost_usd"`
	CostKnown                   bool
	DurationMS                  int64      `gorm:"column:duration_ms"`
	ModelDurationMS             int64      `gorm:"column:model_duration_ms"`
	Assets                      chatAssets `gorm:"serializer:json"`
	WorkspaceID                 *string
	WorkspaceAssetsCommit       string
	CreatedAt                   time.Time
	WaitingSince                *time.Time
	StartedAt, EndedAt          *time.Time
	// ProjectID is that of the thread, for queries that join it.
	ProjectID string `gorm:"->;-:migration"`
}

// chatRepository, chatAssets and the types below are how turns store lists.
type chatRepository struct {
	RepositoryID   string        `json:"repositoryId"`
	RepositoryName string        `json:"repositoryName"`
	Folder         string        `json:"folder"`
	Ref            string        `json:"ref"`
	Source         biz.RefSource `json:"source"`
	Commit         string        `json:"commit"`
}

type chatAssets struct {
	Status         biz.ChatAssetsStatus `json:"status,omitempty"`
	CommitID       string               `json:"commitId,omitempty"`
	Conflicts      []chatConflict       `json:"conflicts,omitempty"`
	ConflictsTotal int                  `json:"conflictsTotal,omitempty"`
	Skipped        []chatSkipped        `json:"skipped,omitempty"`
	SkippedTotal   int                  `json:"skippedTotal,omitempty"`
	WorkspaceID    string               `json:"workspaceId,omitempty"`
}

type chatConflict struct {
	Path    string `json:"path"`
	SavedAs string `json:"savedAs,omitempty"`
}

type chatSkipped struct {
	Path   string              `json:"path"`
	Reason biz.AssetSkipReason `json:"reason"`
}

func chatRepositoryRows(repositories []biz.ChatRepository) []chatRepository {
	rows := make([]chatRepository, len(repositories))
	for i, r := range repositories {
		rows[i] = chatRepository{RepositoryID: r.RepositoryID, RepositoryName: r.RepositoryName, Folder: r.Folder, Ref: r.Ref, Source: r.Source, Commit: r.Commit}
	}
	return rows
}

func chatAssetsRow(a biz.ChatAssets) chatAssets {
	row := chatAssets{Status: a.Status, CommitID: a.CommitID, ConflictsTotal: a.ConflictsTotal, SkippedTotal: a.SkippedTotal, WorkspaceID: a.WorkspaceID}
	for _, c := range a.Conflicts {
		row.Conflicts = append(row.Conflicts, chatConflict(c))
	}
	for _, s := range a.Skipped {
		row.Skipped = append(row.Skipped, chatSkipped(s))
	}
	return row
}

func (a chatAssets) entity() biz.ChatAssets {
	out := biz.ChatAssets{Status: a.Status, CommitID: a.CommitID, ConflictsTotal: a.ConflictsTotal, SkippedTotal: a.SkippedTotal, WorkspaceID: a.WorkspaceID}
	for _, c := range a.Conflicts {
		out.Conflicts = append(out.Conflicts, biz.AssetConflict(c))
	}
	for _, s := range a.Skipped {
		out.Skipped = append(out.Skipped, biz.SkippedAsset(s))
	}
	return out
}

func (t chatTurn) entity() biz.ChatTurn {
	out := biz.ChatTurn{ID: t.ID, ThreadID: t.ThreadID, ProjectID: t.ProjectID, Number: t.Number, Status: t.Status,
		User: biz.UserRef{ID: value(t.UserID), Name: t.UserName}, Prompt: t.Prompt, Attachments: t.Attachments,
		EnvironmentID: value(t.EnvironmentID), EnvironmentName: t.EnvironmentName,
		AuthProfileID: value(t.AuthProfileID), Model: t.Model, SlowMotion: time.Duration(t.SlowMotionMs) * time.Millisecond,
		Activity: biz.ChatActivity{Items: t.Activity, Seq: t.ActivitySeq, Truncated: t.ActivityTruncated},
		Usage: biz.TurnUsage{InputTokens: t.InputTokens, OutputTokens: t.OutputTokens, CacheCreationTokens: t.CacheCreationTokens,
			CacheReadTokens: t.CacheReadTokens, ModelCalls: t.ModelCalls, CostUSD: t.CostUSD, CostKnown: t.CostKnown,
			Duration: time.Duration(t.DurationMS) * time.Millisecond, ModelDuration: time.Duration(t.ModelDurationMS) * time.Millisecond},
		Assets: t.Assets.entity(), WorkspaceID: value(t.WorkspaceID), AssetsCommit: t.WorkspaceAssetsCommit,
		CreatedAt: t.CreatedAt, WaitingSince: t.WaitingSince, StartedAt: t.StartedAt, EndedAt: t.EndedAt}
	if t.FailureCode != "" {
		out.Failure = &biz.ChatTurnFailure{Code: biz.ChatFailureCode(t.FailureCode), Message: t.FailureMessage}
	}
	for _, r := range t.Repositories {
		out.Repositories = append(out.Repositories, biz.ChatRepository{Folder: r.Folder, RepositoryRef: biz.RepositoryRef{
			RepositoryID: r.RepositoryID, RepositoryName: r.RepositoryName, Ref: r.Ref, Source: r.Source, Status: biz.RefResolved, Commit: r.Commit}})
	}
	return out
}

func chatError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, gorm.ErrForeignKeyViolated):
		return biz.NotFound
	default:
		return err
	}
}

// withActiveTurns completes threads with their queued or running turns.
func withActiveTurns(db *gorm.DB, threads []biz.ChatThread) error {
	if len(threads) == 0 {
		return nil
	}
	ids := make([]string, len(threads))
	index := make(map[string]int, len(threads))
	for i, thread := range threads {
		ids[i], index[thread.ID] = thread.ID, i
	}
	var rows []chatTurn
	if err := db.Omit("activity", "project_id").Where("thread_id IN ? AND ended_at IS NULL", ids).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		turn := row.entity()
		threads[index[row.ThreadID]].Active = &turn
	}
	return nil
}

// ownChatThread selects the thread of the Project with the given creator. It
// finds none without a creator, who is NULL in threads that lost theirs.
func ownChatThread(db *gorm.DB, projectID, creatorID, id string) *gorm.DB {
	return db.Where("project_id = ? AND created_by = ? AND id = ?", projectID, optional(creatorID), id)
}

// ChatThreads implements biz.ChatRepo.
func (s *Store) ChatThreads(ctx context.Context, projectID, creatorID string, after biz.ChatThreadCursor, limit int) ([]biz.ChatThread, error) {
	db := s.db.WithContext(ctx)
	q := db.Where("project_id = ? AND created_by = ?", projectID, optional(creatorID)).Order("updated_at DESC, id DESC").Limit(limit)
	if after.ID != "" {
		q = q.Where("(updated_at, id) < (?, ?)", after.UpdatedAt, after.ID)
	}
	var rows []chatThread
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if _, err := s.Projects(ctx, projectID); err != nil {
			return nil, err
		}
	}
	threads := make([]biz.ChatThread, len(rows))
	for i, row := range rows {
		threads[i] = row.entity()
	}
	return threads, withActiveTurns(db, threads)
}

// ChatThread implements biz.ChatRepo.
func (s *Store) ChatThread(ctx context.Context, projectID, creatorID, id string) (biz.ChatThread, error) {
	db := s.db.WithContext(ctx)
	var row chatThread
	if err := ownChatThread(db, projectID, creatorID, id).Take(&row).Error; err != nil {
		return biz.ChatThread{}, chatError(err)
	}
	threads := []biz.ChatThread{row.entity()}
	if err := withActiveTurns(db, threads); err != nil {
		return biz.ChatThread{}, err
	}
	return threads[0], nil
}

// InsertChatThread implements biz.ChatRepo.
func (s *Store) InsertChatThread(ctx context.Context, t biz.ChatThread) error {
	row := chatThread{ID: t.ID, ProjectID: t.ProjectID, Title: t.Title, EnvironmentID: optional(t.EnvironmentID), BranchOverrides: overridesRow(t.Overrides),
		SessionID: t.Conversation.SessionID, CreatedBy: optional(t.Creator.ID), CreatedByName: t.Creator.Name, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
	return chatError(s.db.WithContext(ctx).Create(&row).Error)
}

// overridesRow stores no overrides as an empty object.
func overridesRow(overrides map[string]string) map[string]string {
	if overrides == nil {
		return map[string]string{}
	}
	return overrides
}

// threadChanges returns the columns that patch sets, except for the title.
func threadChanges(patch biz.ChatThreadPatch, now time.Time) (map[string]any, error) {
	changes := map[string]any{"updated_at": now}
	if patch.EnvironmentID != nil {
		changes["environment_id"] = optional(*patch.EnvironmentID)
	}
	if patch.Overrides != nil {
		encoded, err := json.Marshal(overridesRow(*patch.Overrides))
		if err != nil {
			return nil, err
		}
		changes["branch_overrides"] = string(encoded)
	}
	return changes, nil
}

// UpdateChatThread implements biz.ChatRepo.
func (s *Store) UpdateChatThread(ctx context.Context, projectID, creatorID, id string, patch biz.ChatThreadPatch, now time.Time) error {
	changes, err := threadChanges(patch, now)
	if err != nil {
		return err
	}
	if patch.Title != nil {
		changes["title"] = *patch.Title
	}
	result := ownChatThread(s.db.WithContext(ctx).Table("chat_threads"), projectID, creatorID, id).Updates(changes)
	if result.Error != nil {
		return chatError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.NotFound
	}
	return nil
}

// lockChatThread holds a thread of the creator until tx ends and returns its active turn as
// a *biz.ChatThreadBusyError.
func lockChatThread(tx *gorm.DB, projectID, creatorID, id string) (chatThread, error) {
	var row chatThread
	if err := ownChatThread(tx.Clauses(clause.Locking{Strength: "UPDATE"}), projectID, creatorID, id).Take(&row).Error; err != nil {
		return chatThread{}, chatError(err)
	}
	threads := []biz.ChatThread{row.entity()}
	if err := withActiveTurns(tx, threads); err != nil {
		return chatThread{}, err
	}
	if active := threads[0].Active; active != nil {
		return chatThread{}, &biz.ChatThreadBusyError{Turn: *active}
	}
	return row, nil
}

// DeleteChatThread implements biz.ChatRepo.
func (s *Store) DeleteChatThread(ctx context.Context, projectID, creatorID, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockChatThread(tx, projectID, creatorID, id)
		if err != nil {
			return err
		}
		return tx.Delete(&chatThread{}, "id = ?", row.ID).Error
	})
}

// InsertChatTurn implements biz.ChatRepo.
func (s *Store) InsertChatTurn(ctx context.Context, t biz.ChatTurn, patch biz.ChatThreadPatch) (number int, err error) {
	changes, err := threadChanges(patch, t.CreatedAt)
	if err != nil {
		return 0, err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		thread, err := lockChatThread(tx, t.ProjectID, t.User.ID, t.ThreadID)
		if err != nil {
			return err
		}
		if thread.Title == "" && patch.Title != nil {
			changes["title"] = *patch.Title
		}
		if err := tx.Table("chat_threads").Where("id = ?", t.ThreadID).Updates(changes).Error; err != nil {
			return err
		}
		if err := tx.Model(&chatTurn{}).Where("thread_id = ?", t.ThreadID).Select("COALESCE(MAX(number), 0) + 1").Scan(&number).Error; err != nil {
			return err
		}
		row := chatTurn{ID: t.ID, ThreadID: t.ThreadID, Number: number, Status: t.Status, UserID: optional(t.User.ID), UserName: t.User.Name,
			Prompt: t.Prompt, Attachments: t.Attachments, EnvironmentID: optional(t.EnvironmentID), EnvironmentName: t.EnvironmentName, Repositories: chatRepositoryRows(t.Repositories),
			AuthProfileID: optional(t.AuthProfileID), Model: t.Model, SlowMotionMs: t.SlowMotion.Milliseconds(), Activity: []biz.ChatItem{}, CreatedAt: t.CreatedAt}
		if err := tx.Omit("project_id").Create(&row).Error; err != nil || len(t.Attachments) == 0 {
			return err
		}
		data := chatAttachmentData{TurnID: t.ID}
		for _, file := range t.Attachments {
			data.Contents = append(data.Contents, file.Data)
		}
		return tx.Table("chat_attachment_data").Create(&data).Error
	})
	return number, chatError(err)
}

type chatAttachmentData struct {
	TurnID   string
	Contents [][]byte `gorm:"serializer:json"`
}

// LoadChatAttachments fills an already authorized turn in its original file order.
func (s *Store) LoadChatAttachments(ctx context.Context, turnID string, files []biz.ChatAttachment) error {
	var data chatAttachmentData
	if err := s.db.WithContext(ctx).Table("chat_attachment_data").Where("turn_id = ?", turnID).Take(&data).Error; err != nil {
		return chatError(err)
	}
	if len(files) != len(data.Contents) {
		return errors.New("chat attachment count mismatch")
	}
	for i := range files {
		files[i].Data = data.Contents[i]
	}
	return nil
}

// DeleteQueuedChatTurn implements biz.ChatRepo.
func (s *Store) DeleteQueuedChatTurn(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Delete(&chatTurn{}, "id = ? AND status = ?", id, biz.ChatTurnQueued).Error
}

// CancelQueuedChatTurn implements biz.ChatRepo.
func (s *Store) CancelQueuedChatTurn(ctx context.Context, id string, now time.Time) (bool, error) {
	result := s.db.WithContext(ctx).Table("chat_turns").Where("id = ? AND status = ?", id, biz.ChatTurnQueued).
		Updates(map[string]any{"status": biz.ChatTurnCancelled, "ended_at": now, "assets": `{"status":"` + string(biz.ChatAssetsUnchanged) + `"}`})
	return result.RowsAffected > 0, result.Error
}

// turns selects turns together with the Project of their thread.
func turns(db *gorm.DB) *gorm.DB {
	return db.Table("chat_turns").Select("chat_turns.*, chat_threads.project_id").Joins("JOIN chat_threads ON chat_threads.id = chat_turns.thread_id")
}

// ChatTurns implements biz.ChatRepo.
func (s *Store) ChatTurns(ctx context.Context, thread biz.ChatThread, before, limit int) ([]biz.ChatTurn, error) {
	db := s.db.WithContext(ctx)
	q := db.Model(&chatTurn{}).Where("thread_id = ?", thread.ID).Order("number DESC").Limit(limit)
	if before > 0 {
		q = q.Where("number < ?", before)
	}
	var sizes []struct{ Number, ActivityBytes int }
	if err := q.Select("number", "activity_bytes").Find(&sizes).Error; err != nil {
		return nil, err
	}
	if len(sizes) == 0 {
		return nil, nil
	}
	newest, oldest, total := sizes[0].Number, sizes[0].Number, 0
	for i, size := range sizes {
		if total += size.ActivityBytes; i > 0 && total > maxTurnPageBytes {
			break
		}
		oldest = size.Number
	}
	var rows []chatTurn
	if err := turns(db).Where("thread_id = ? AND number BETWEEN ? AND ?", thread.ID, oldest, newest).Order("number DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]biz.ChatTurn, len(rows))
	for i, row := range rows {
		out[i] = row.entity()
	}
	return out, nil
}

// ChatTurn implements biz.ChatRepo.
func (s *Store) ChatTurn(ctx context.Context, thread biz.ChatThread, id string) (biz.ChatTurn, error) {
	var row chatTurn
	if err := turns(s.db.WithContext(ctx)).Where("thread_id = ? AND chat_turns.id = ?", thread.ID, id).Take(&row).Error; err != nil {
		return biz.ChatTurn{}, chatError(err)
	}
	return row.entity(), nil
}

// ChatConversation implements biz.ChatTurnRepo.
func (s *Store) ChatConversation(ctx context.Context, threadID string) (biz.ChatConversation, error) {
	var row chatThread
	if err := s.db.WithContext(ctx).Where("id = ?", threadID).Take(&row).Error; err != nil {
		return biz.ChatConversation{}, chatError(err)
	}
	return row.entity().Conversation, nil
}

// UnfinishedChatTurn implements biz.ChatTurnRepo.
func (s *Store) UnfinishedChatTurn(ctx context.Context, id string) (biz.ChatTurn, error) {
	var row chatTurn
	if err := turns(s.db.WithContext(ctx)).Where("chat_turns.id = ? AND ended_at IS NULL", id).Take(&row).Error; err != nil {
		return biz.ChatTurn{}, chatError(err)
	}
	return row.entity(), nil
}

// SetChatTurnWaiting implements biz.ChatTurnRepo.
func (s *Store) SetChatTurnWaiting(ctx context.Context, id string, since time.Time) error {
	return s.db.WithContext(ctx).Table("chat_turns").Where("id = ? AND status = ?", id, biz.ChatTurnQueued).Update("waiting_since", since).Error
}

// StartChatTurn implements biz.ChatTurnRepo.
func (s *Store) StartChatTurn(ctx context.Context, id string, now time.Time) (biz.ChatConversation, bool, error) {
	var thread chatThread
	started := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Table("chat_turns").Where("id = ? AND status = ?", id, biz.ChatTurnQueued).
			Updates(map[string]any{"status": biz.ChatTurnRunning, "started_at": now})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		started = true
		return tx.Where("id = (SELECT thread_id FROM chat_turns WHERE id = ?)", id).Take(&thread).Error
	})
	if err != nil {
		return biz.ChatConversation{}, false, err
	}
	return thread.entity().Conversation, started, nil
}

// runningTurn selects a turn that nobody ended.
func (s *Store) runningTurn(ctx context.Context, id string) *gorm.DB {
	return s.db.WithContext(ctx).Table("chat_turns").Where("id = ? AND status = ?", id, biz.ChatTurnRunning)
}

// SetChatTurnWorkspace implements biz.ChatTurnRepo.
func (s *Store) SetChatTurnWorkspace(ctx context.Context, id string, w biz.Workspace, repositories []biz.ChatRepository) error {
	encoded, err := json.Marshal(chatRepositoryRows(repositories))
	if err != nil {
		return err
	}
	return s.runningTurn(ctx, id).Updates(map[string]any{"workspace_id": w.ID, "workspace_assets_commit": w.AssetsCommit, "repositories": string(encoded)}).Error
}

// activityChanges returns the columns that hold an activity.
func activityChanges(activity biz.ChatActivity) (map[string]any, error) {
	if activity.Items == nil {
		activity.Items = []biz.ChatItem{}
	}
	encoded, err := json.Marshal(activity.Items)
	if err != nil {
		return nil, err
	}
	return map[string]any{"activity": string(encoded), "activity_bytes": len(encoded), "activity_seq": activity.Seq, "activity_truncated": activity.Truncated}, nil
}

// SaveChatActivity implements biz.ChatTurnRepo.
func (s *Store) SaveChatActivity(ctx context.Context, id string, activity biz.ChatActivity) (bool, error) {
	changes, err := activityChanges(activity)
	if err != nil {
		return false, err
	}
	result := s.runningTurn(ctx, id).Updates(changes)
	return result.RowsAffected > 0, result.Error
}

// FinishChatTurn implements biz.ChatTurnRepo.
func (s *Store) FinishChatTurn(ctx context.Context, turn biz.ChatTurn, end biz.ChatTurnEnd) (bool, error) {
	changes, err := activityChanges(end.Activity)
	if err != nil {
		return false, err
	}
	assets, err := json.Marshal(chatAssetsRow(end.Assets))
	if err != nil {
		return false, err
	}
	changes["status"], changes["ended_at"], changes["assets"] = end.Status, end.At, string(assets)
	if end.Failure != nil {
		changes["failure_code"], changes["failure_message"] = string(end.Failure.Code), end.Failure.Message
	}
	u := end.Usage
	changes["input_tokens"], changes["output_tokens"] = u.InputTokens, u.OutputTokens
	changes["cache_creation_tokens"], changes["cache_read_tokens"] = u.CacheCreationTokens, u.CacheReadTokens
	changes["model_calls"], changes["cost_usd"], changes["cost_known"] = u.ModelCalls, u.CostUSD, u.CostKnown
	changes["duration_ms"], changes["model_duration_ms"] = u.Duration.Milliseconds(), u.ModelDuration.Milliseconds()

	thread := map[string]any{"updated_at": end.At}
	if c := end.Conversation; c != nil {
		thread["transcript_id"], thread["saved_turn"], thread["session_cost_usd"] = optional(c.TranscriptID), c.SavedTurn, c.CostUSD
	}
	finished := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Also for a turn that was deleted with its Project.
		if err := recordUsage(tx, turn, end); err != nil {
			return err
		}
		// The thread first, in the order of InsertChatTurn and DeleteChatThread.
		var row chatThread
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = (SELECT thread_id FROM chat_turns WHERE id = ?)", turn.ID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		result := tx.Table("chat_turns").Where("id = ? AND status = ?", turn.ID, biz.ChatTurnRunning).Updates(changes)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		finished = true
		return tx.Table("chat_threads").Where("id = ?", row.ID).Updates(thread).Error
	})
	return finished && err == nil, err
}

// UnfinishedChatTurns implements biz.ChatTurnRepo.
func (s *Store) UnfinishedChatTurns(ctx context.Context, before time.Time) ([]biz.ChatTurn, error) {
	var rows []chatTurn
	err := s.db.WithContext(ctx).Omit("activity", "project_id").Where("ended_at IS NULL AND created_at < ?", before).Order("created_at").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]biz.ChatTurn, len(rows))
	for i, row := range rows {
		out[i] = row.entity()
	}
	return out, nil
}

// UnusedTranscripts implements biz.ChatTurnRepo.
func (s *Store) UnusedTranscripts(ctx context.Context, before time.Time, limit int) ([]string, error) {
	var ids []string
	err := s.db.WithContext(ctx).Model(&artifact{}).
		Where("owner_type = ? AND created_at < ? AND expires_at IS NULL", biz.ChatTranscriptOwner, before).
		Where("NOT EXISTS (SELECT 1 FROM chat_threads WHERE chat_threads.transcript_id = artifacts.id)").
		Order("created_at").Limit(limit).Pluck("id", &ids).Error
	return ids, err
}

// OwnChatThreads implements biz.ChatThreadOwners.
func (s *Store) OwnChatThreads(ctx context.Context, creatorID string, threadIDs []string) ([]string, error) {
	var own []string
	err := s.db.WithContext(ctx).Model(&chatThread{}).Where("created_by = ? AND id IN ?", optional(creatorID), threadIDs).Pluck("id", &own).Error
	return own, err
}

// OwnAssetCommits implements biz.ChatThreadOwners.
func (s *Store) OwnAssetCommits(ctx context.Context, projectID, creatorID string, commitIDs []string) (map[string]string, error) {
	var rows []struct{ CommitID, ThreadID string }
	err := s.db.WithContext(ctx).Table("chat_turns").Select("chat_turns.assets->>'commitId' AS commit_id, chat_turns.thread_id").
		Joins("JOIN chat_threads ON chat_threads.id = chat_turns.thread_id").
		Where("chat_threads.project_id = ? AND chat_threads.created_by = ? AND chat_turns.assets->>'commitId' IN ?", projectID, optional(creatorID), commitIDs).Scan(&rows).Error
	threads := make(map[string]string, len(rows))
	for _, row := range rows {
		threads[row.CommitID] = row.ThreadID
	}
	return threads, err
}
