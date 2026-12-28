package biz

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"edgerunner/internal/redact"
)

const (
	// chatLeaseWait is how long a turn waits for the previous one of its thread
	// to let go of the lease, which it does right after its end is stored.
	chatLeaseWait = 20 * time.Second
	// chatPrepareTimeout bounds what comes before Claude Code starts.
	chatPrepareTimeout = 10 * time.Minute
	// chatDestroyTimeout and chatRecordTimeout bound what must happen after a
	// turn, also during a shutdown.
	chatDestroyTimeout = 45 * time.Second
	chatRecordTimeout  = 30 * time.Second
	// maxTranscript is far above what a runner returns.
	maxTranscript = 128 << 20
	// maxReportedAssets bounds the conflicts and the skipped files of a turn.
	maxReportedAssets = 100
	// ChatTranscriptOwner is the type of a transcript's owner.
	ChatTranscriptOwner = "chat_thread"
)

// chatTurnMargin is how much longer than its timeout a turn can take after it
// got a runner.
const chatTurnMargin = chatLeaseWait + chatPrepareTimeout + chatDestroyTimeout + 5*time.Minute

const (
	// chatRecoverInterval is how often turns are looked for whose worker died.
	chatRecoverInterval = 15 * time.Second
	// chatRecoverAge leaves alone what has only just been sent.
	chatRecoverAge = 30 * time.Second
	// chatCleanUpInterval is how often transcripts are deleted that no thread
	// refers to, and chatCleanUpAge how old they are at least: a turn stores its
	// transcript before it says so.
	chatCleanUpInterval = 10 * time.Minute
	chatCleanUpAge      = time.Hour
	chatCleanUpBatch    = 500
)

// ChatTurnJob names turns for a JobRecorder. Their outcomes are the final
// statuses, skipped (ended before a worker took it) and error (not recorded).
const ChatTurnJob = "chat_turn"

// WorkspaceStore creates and removes Workspaces, as workspace.Workspaces does.
type WorkspaceStore interface {
	Prepare(ctx context.Context, projectID string, refs []RepositoryRef) (Workspace, error)
	// Find returns the directories of an existing Workspace, or NotFound.
	Find(id string) (Workspace, error)
	Remove(workspace Workspace) error
}

// AssetTurnCommitter commits what a turn left, as gitstore.Assets does.
type AssetTurnCommitter interface {
	// CommitTurn calls allowed while nobody can be removed from the Project, and
	// commits nothing when that returns an error, which it passes on.
	CommitTurn(ctx context.Context, projectID string, turn AssetTurn, allowed func(context.Context) error) (AssetTurnResult, error)
}

// TurnScope is what the tools of one turn are bound to.
type TurnScope struct {
	ProjectID, ThreadID, TurnID string
	// User sent the prompt.
	User        UserRef
	Environment TargetEnvironment
	// SlowMotion is how slowly the user wants to see a browser act.
	SlowMotion time.Duration
	// AfterTurn registers a function to call when the agent has finished, for a
	// tool whose work goes on between its calls. It must not return before that
	// work has ended. Its ctx is that of the turn, which may have ended.
	AfterTurn func(finish func(ctx context.Context))
	// Preview tells the viewers of the Chat Thread about the live preview of a
	// Test Run that the turn started.
	Preview func(testRunID string, state PreviewState)
	// Takeover tells them who has control of the browser of that Test Run.
	Takeover func(testRunID string, event takeoverEvent)
	// Reservation is the slot of the turn's runner. A tool that needs a runner
	// of its own reserves it within this one, see LimitedRunners.
	Reservation *RunnerReservation
	// Workspace is that of the turn. Its AssetsDir holds what the agent has
	// written so far.
	Workspace Workspace
	// Hide removes the secrets that the turn could reveal from text. A tool that
	// stores what the agent wrote passes it through this first, and its strict
	// form is for what the agent reads.
	Hide *redact.Redactor
}

// TurnTools makes the Platform MCP tools of a feature for one turn. The tools
// see what the scope says and nothing else, whatever input the agent sends.
// They run while the turn does, which ends with their ctx.
type TurnTools func(scope TurnScope) []AgentTool

// ForScope is the TurnTools of the reading tools.
func (p PlatformTools) ForScope(scope TurnScope) []AgentTool {
	return p.ForTurn(scope.ProjectID, scope.Environment.ID, scope.Workspace.Repositories)
}

// ChatTurnRepo is what a worker needs of the stored turns.
type ChatTurnRepo interface {
	LoadChatAttachments(ctx context.Context, turnID string, files []ChatAttachment) error
	// UnfinishedChatTurn returns an active turn, or NotFound.
	UnfinishedChatTurn(ctx context.Context, id string) (ChatTurn, error)
	// SetChatTurnWaiting records that a queued turn waits for a runner.
	SetChatTurnWaiting(ctx context.Context, id string, since time.Time) error
	// StartChatTurn makes a queued turn running and returns the conversation it
	// continues. started is false when it is not queued any more.
	StartChatTurn(ctx context.Context, id string, now time.Time) (c ChatConversation, started bool, err error)
	// SetChatTurnWorkspace records where a running turn works and the folders
	// of its repositories.
	SetChatTurnWorkspace(ctx context.Context, id string, w Workspace, repositories []ChatRepository) error
	// SaveChatActivity stores the activity of a turn. running is false, and
	// nothing stored, when the turn ended or was deleted elsewhere.
	SaveChatActivity(ctx context.Context, id string, activity ChatActivity) (running bool, err error)
	// FinishChatTurn stores the end of a running turn. finished is false when
	// the turn ended or was deleted elsewhere. Then only its usage is stored,
	// unless that is known already.
	FinishChatTurn(ctx context.Context, turn ChatTurn, end ChatTurnEnd) (finished bool, err error)
	// UnfinishedChatTurns lists the active turns sent before the given time.
	UnfinishedChatTurns(ctx context.Context, before time.Time) ([]ChatTurn, error)
	// UnusedTranscripts lists artifacts of owner type ChatTranscriptOwner from
	// before the given time that no Chat Thread refers to.
	UnusedTranscripts(ctx context.Context, before time.Time, limit int) ([]string, error)
	// ChatConversation returns what the next turn of a thread continues from,
	// whoever created the thread, or NotFound.
	ChatConversation(ctx context.Context, threadID string) (ChatConversation, error)
	TargetEnvironments(ctx context.Context, projectID, id string) ([]TargetEnvironment, error)
	ProjectAccessReader
}

// ChatTurnRunner executes the turns that ChatUsecase queues. A turn never runs
// twice: when its worker dies, the turn ends as interrupted.
type ChatTurnRunner struct {
	Repo          ChatTurnRepo
	Runners       *LimitedRunners
	Workspaces    WorkspaceStore
	Assets        AssetTurnCommitter
	AuthProfiles  AuthProfileUsecase
	AgentProfiles AgentProfileUsecase
	Secrets       EnvironmentSecretUsecase
	Transcripts   *ArtifactStore
	Queue         ChatTurnQueue
	Leases        Leases
	Events        LiveEvents
	// Tools lists where the Platform MCP tools of a turn come from. A feature
	// adds its own here.
	Tools  []TurnTools
	Logger *slog.Logger
	Jobs   JobRecorder // Optional.
}

// errNotQueued ends the wait for a runner of work that was cancelled, deleted
// or started elsewhere.
var errNotQueued = errors.New("no longer queued")

// Run executes a queued turn to its end. It first waits for a runner, for any
// length of time. It does nothing when the turn has ended or is gone. An error
// means that it should be called again.
func (uc *ChatTurnRunner) Run(ctx context.Context, id string) error {
	started, outcome := time.Now(), "error"
	defer func() {
		if uc.Jobs != nil {
			uc.Jobs.RecordJob(ctx, ChatTurnJob, outcome, time.Since(started))
		}
	}()
	turn, err := uc.Repo.UnfinishedChatTurn(ctx, id)
	if errors.Is(err, NotFound) {
		outcome = "skipped"
		return nil
	}
	if err != nil {
		return fmt.Errorf("read chat turn: %w", err)
	}
	var reservation *RunnerReservation
	if turn.Status == ChatTurnQueued {
		reservation, err = uc.Runners.Reserve(ctx, RunnerRequest{Since: turn.CreatedAt, Waiting: func(ctx context.Context) error { return uc.waiting(ctx, &turn) }})
		if errors.Is(err, errNotQueued) {
			outcome = "skipped"
			return nil
		}
		if err != nil {
			return fmt.Errorf("reserve a runner: %w", err)
		}
		defer reservation.Release(ctx)
		started = time.Now()
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, reservation.Settings.TurnTimeout+chatTurnMargin)
		defer cancel()
	}
	lease, err := uc.acquire(ctx, turn)
	if err != nil {
		return err
	}
	defer uc.release(ctx, lease, turn)
	conversation, ok, err := uc.Repo.StartChatTurn(lease.Work(), id, databaseNow())
	if err != nil {
		return fmt.Errorf("start chat turn: %w", err)
	}
	if !ok || reservation == nil {
		outcome = "skipped"
		return uc.abandon(ctx, id)
	}
	turn.Status = ChatTurnRunning
	uc.publish(ctx, turn.ThreadID, chatEventTurn, newChatTurnEvent(turn))
	end := uc.execute(lease.Work(), turn, conversation, reservation)
	finished, err := uc.finish(ctx, turn, end)
	if err != nil {
		return err
	}
	outcome = string(end.Status)
	if finished && end.Conversation != nil && conversation.TranscriptID != "" {
		if err := uc.Transcripts.Delete(context.WithoutCancel(ctx), conversation.TranscriptID); err != nil { // CleanUpJob tries again.
			uc.Logger.WarnContext(ctx, "replaced transcript not removed", "turn_id", id, "error", err)
		}
	}
	return nil
}

// waiting tells the viewers once that a turn waits for a runner, and notes it
// in turn. It returns errNotQueued when nobody wants the turn any more.
func (uc *ChatTurnRunner) waiting(ctx context.Context, turn *ChatTurn) error {
	stored, err := uc.Repo.UnfinishedChatTurn(ctx, turn.ID)
	if errors.Is(err, NotFound) || err == nil && stored.Status != ChatTurnQueued {
		return errNotQueued
	}
	if err != nil {
		return fmt.Errorf("read chat turn: %w", err)
	}
	if turn.WaitingSince = stored.WaitingSince; turn.WaitingSince != nil {
		return nil
	}
	since := databaseNow()
	if err := uc.Repo.SetChatTurnWaiting(ctx, turn.ID, since); err != nil {
		return fmt.Errorf("record waiting chat turn: %w", err)
	}
	turn.WaitingSince = &since
	uc.publish(ctx, turn.ThreadID, chatEventTurn, newChatTurnEvent(*turn))
	return nil
}

// acquire takes the lease of the thread for turn.
func (uc *ChatTurnRunner) acquire(ctx context.Context, turn ChatTurn) (Lease, error) {
	for deadline := time.Now().Add(chatLeaseWait); ; {
		lease, err := uc.Leases.Acquire(ctx, chatTurnLease(turn.ThreadID), turn.ID)
		held, isHeld := errors.AsType[*LeaseHeldError](err)
		if !isHeld {
			return lease, err
		}
		// Its own ID means that another worker runs the turn, or has just died.
		if held.Owner == turn.ID || time.Now().After(deadline) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (uc *ChatTurnRunner) release(ctx context.Context, lease Lease, turn ChatTurn) {
	if err := lease.Release(context.WithoutCancel(ctx)); err != nil { // It ends by itself.
		uc.Logger.WarnContext(ctx, "lease of a chat turn not released", "turn_id", turn.ID, "error", err)
	}
}

// unspent is the usage of a turn that ended before the agent did anything.
var unspent = TurnUsage{CostKnown: true}

// failed ends a turn with nothing to show.
func failed(code ChatFailureCode) ChatTurnEnd {
	return ChatTurnEnd{Status: ChatTurnFailed, Failure: newChatFailure(code), Assets: ChatAssets{Status: ChatAssetsUnchanged}}
}

// stopped says how a turn ended whose ctx did, and false when it did not.
func stopped(ctx context.Context) (ChatTurnEnd, bool) {
	switch {
	case ctx.Err() == nil:
		return ChatTurnEnd{}, false
	case errors.Is(context.Cause(ctx), ErrStopRequested):
		end := failed("")
		end.Status, end.Failure = ChatTurnCancelled, nil
		return end, true
	case errors.Is(context.Cause(ctx), context.DeadlineExceeded):
		end := failed(ChatTimedOut)
		end.Status = ChatTurnTimedOut
		return end, true
	default: // The worker stops, or lost the lease.
		return failed(ChatInterrupted), true
	}
}

// failure ends a turn that err kept from starting. It logs what only an
// operator can put right.
func (uc *ChatTurnRunner) failure(ctx context.Context, turn ChatTurn, err error) ChatTurnEnd {
	if end, ok := stopped(ctx); ok {
		end.Usage = unspent
		return end
	}
	code := ChatInternal
	for _, known := range []struct {
		err  error
		code ChatFailureCode
	}{
		{Forbidden, ChatNotAllowed}, {AccountDeactivated, ChatNotAllowed},
		{errAuthProfileGone, ChatAuthProfileUnavailable}, {ModelNotAllowed, ChatModelNotAllowed},
		{errEnvironmentGone, ChatEnvironmentGone},
		{ErrUnknownRevision, ChatRepositoryUnavailable}, {TrackedRepositoryNotSynced, ChatRepositoryUnavailable},
		{ErrRepositoryTooLarge, ChatRepositoryTooLarge},
		{errConversationLost, ChatConversationLost}, {ErrRunnerUnavailable, ChatRunnerUnavailable},
		{context.DeadlineExceeded, ChatTimedOut},
	} {
		if errors.Is(err, known.err) {
			code = known.code
			break
		}
	}
	level := slog.LevelWarn
	if code == ChatInternal || code == ChatRunnerUnavailable || code == ChatConversationLost {
		level = slog.LevelError
	}
	uc.Logger.Log(ctx, level, "chat turn not started", "turn_id", turn.ID, "code", string(code), "error", err)
	end := failed(code)
	end.Usage = unspent
	if code == ChatTimedOut {
		end.Status = ChatTurnTimedOut
	}
	return end
}

// What keeps a turn from starting, besides failures of other use cases.
var (
	errAuthProfileGone  = errors.New("the auth profile is not available")
	errEnvironmentGone  = errors.New("the target environment is gone")
	errConversationLost = errors.New("the transcript cannot be read")
)

// preparation is all that a turn needs besides its Workspace.
type preparation struct {
	turn        AgentTurn
	environment TargetEnvironment
	redact      *redact.Redactor
}

// execute runs a turn and cleans up after it. ctx ends when the turn has to
// stop; what must happen afterwards goes on without it. That is safe even
// when the lease was lost: QA Assets merge, and FinishChatTurn stores only
// the first end.
func (uc *ChatTurnRunner) execute(ctx context.Context, turn ChatTurn, conversation ChatConversation, reservation *RunnerReservation) ChatTurnEnd {
	prepareCtx, cancel := context.WithTimeout(ctx, chatPrepareTimeout)
	defer cancel()
	prepared, err := uc.prepare(prepareCtx, turn, conversation, reservation.Settings)
	if err != nil {
		return uc.failure(ctx, turn, err)
	}
	refs := make([]RepositoryRef, len(turn.Repositories))
	for i, r := range turn.Repositories {
		refs[i] = r.RepositoryRef
	}
	workspace, err := uc.Workspaces.Prepare(prepareCtx, turn.ProjectID, refs)
	if err != nil {
		return uc.failure(ctx, turn, err)
	}
	folders := make([]ChatRepository, len(workspace.Repositories))
	for i, r := range workspace.Repositories {
		folders[i] = ChatRepository{RepositoryRef: r.RepositoryRef, Folder: r.Name}
	}
	if err := uc.Repo.SetChatTurnWorkspace(prepareCtx, turn.ID, workspace, folders); err != nil {
		uc.removeWorkspace(ctx, turn, workspace)
		return uc.failure(ctx, turn, err)
	}
	runner, err := uc.Runners.Create(prepareCtx, RunnerSpec{Reservation: reservation, Workspace: workspace, Labels: map[string]string{"chat_thread": turn.ThreadID, "chat_turn": turn.ID}})
	if err != nil {
		uc.removeWorkspace(ctx, turn, workspace)
		return uc.failure(ctx, turn, err)
	}

	scope := TurnScope{ProjectID: turn.ProjectID, ThreadID: turn.ThreadID, TurnID: turn.ID, User: turn.User,
		Environment: prepared.environment, Workspace: workspace, Reservation: reservation, Hide: prepared.redact, SlowMotion: turn.SlowMotion}
	var afterTurn []func(context.Context)
	scope.AfterTurn = func(finish func(context.Context)) { afterTurn = append(afterTurn, finish) }
	scope.Preview = func(testRunID string, state PreviewState) {
		uc.publish(context.WithoutCancel(ctx), turn.ThreadID, chatEventPreview, chatPreviewEvent{TurnID: turn.ID, TestRunID: testRunID, State: state})
	}
	scope.Takeover = func(testRunID string, event takeoverEvent) {
		uc.publish(context.WithoutCancel(ctx), turn.ThreadID, eventTakeover, chatTakeoverEvent{TurnID: turn.ID, TestRunID: testRunID, takeoverEvent: event})
	}
	for _, tools := range uc.Tools {
		prepared.turn.Tools = append(prepared.turn.Tools, tools(scope)...)
	}
	end := uc.converse(ctx, turn, runner, prepared, conversation)
	for _, finish := range afterTurn {
		finish(ctx)
	}

	destroyCtx, stopWaiting := context.WithTimeout(context.WithoutCancel(ctx), chatDestroyTimeout)
	defer stopWaiting()
	destroyErr := runner.Destroy(destroyCtx)
	if destroyErr != nil {
		uc.Logger.ErrorContext(ctx, "runner of a chat turn not removed", "turn_id", turn.ID, "runner", runner.ID(), "error", destroyErr)
	}
	end.Assets = uc.commit(ctx, turn, workspace)
	// A runner that may still exist uses the Workspace, which is cleaned up
	// later, like one that keeps files.
	if destroyErr == nil && end.Assets.WorkspaceID == "" {
		uc.removeWorkspace(ctx, turn, workspace)
	}
	return end
}

// checkUser returns Forbidden unless the user who sent the turn may still prompt
// in its Project.
func (uc *ChatTurnRunner) checkUser(ctx context.Context, turn ChatTurn) error {
	if turn.User.ID == "" { // The account was deleted.
		return Forbidden
	}
	user, err := ProjectProfile(ctx, uc.Repo, turn.ProjectID, turn.User.ID)
	if errors.Is(err, NotFound) || err == nil && !user.May("chat_threads:prompt") {
		return Forbidden
	}
	return err
}

// prepare resolves everything with the current permissions of the user who
// sent the turn.
func (uc *ChatTurnRunner) prepare(ctx context.Context, turn ChatTurn, conversation ChatConversation, settings RunnerSettings) (preparation, error) {
	if err := uc.checkUser(ctx, turn); err != nil {
		return preparation{}, err
	}
	auth, err := uc.AuthProfiles.Resolve(ctx, turn.User.ID, turn.AuthProfileID, turn.Model)
	if errors.Is(err, NotFound) {
		return preparation{}, errAuthProfileGone
	}
	if err != nil {
		return preparation{}, err
	}
	profile, err := uc.AgentProfiles.Resolve(ctx, turn.User.ID)
	if err != nil {
		return preparation{}, err
	}
	if turn.EnvironmentID == "" {
		return preparation{}, errEnvironmentGone
	}
	environments, err := uc.Repo.TargetEnvironments(ctx, turn.ProjectID, turn.EnvironmentID)
	if errors.Is(err, NotFound) {
		return preparation{}, errEnvironmentGone
	}
	if err != nil {
		return preparation{}, err
	}
	// The agent never gets these. They are read to hide them, should a test
	// or a file reveal one.
	secrets, err := uc.Secrets.ForPlaywright(ctx, turn.ProjectID, turn.EnvironmentID)
	if err != nil {
		return preparation{}, err
	}
	if len(turn.Attachments) > 0 {
		if err := uc.Repo.LoadChatAttachments(ctx, turn.ID, turn.Attachments); err != nil {
			return preparation{}, err
		}
	}
	transcript, err := uc.transcript(ctx, conversation)
	if err != nil {
		return preparation{}, err
	}
	hide := newRedactor(append([]Secret{auth.Token}, slices.Collect(maps.Values(secrets))...)...)
	hideValues := func(values map[string]Secret) { // Many are settings.
		for _, value := range values {
			hide.ExtendTokens(value.Reveal())
		}
	}
	for _, server := range profile.RemoteServers {
		hideValues(server.Headers)
	}
	for _, server := range profile.CatalogServers {
		hideValues(server.Environment)
	}
	return preparation{
		turn: AgentTurn{Prompt: turn.Prompt, Attachments: turn.Attachments, SessionID: conversation.SessionID, Transcript: transcript, SessionCostUSD: conversation.CostUSD,
			Auth: auth, Profile: profile, Timeout: settings.TurnTimeout, MaxTurns: settings.MaxPromptTurns,
			MaxBudgetUSD: settings.MaxPromptBudgetUSD},
		environment: environments[0], redact: hide,
	}, nil
}

// transcript reads the transcript of the previous turn; empty when there was
// none.
func (uc *ChatTurnRunner) transcript(ctx context.Context, conversation ChatConversation) ([]byte, error) {
	if conversation.TranscriptID == "" {
		return nil, nil
	}
	_, content, err := uc.Transcripts.Open(ctx, conversation.TranscriptID, transcriptName)
	if errors.Is(err, NotFound) || errors.Is(err, ErrBlobMissing) {
		return nil, fmt.Errorf("%w: %w", errConversationLost, err)
	}
	if err != nil {
		return nil, err
	}
	defer content.Close()
	data, err := io.ReadAll(io.LimitReader(content, maxTranscript+1))
	if err != nil {
		return nil, fmt.Errorf("read transcript: %w", err)
	}
	if len(data) == 0 || len(data) > maxTranscript {
		return nil, fmt.Errorf("%w: it has %d bytes", errConversationLost, len(data))
	}
	return data, nil
}

// transcriptName is the file name of every transcript.
const transcriptName = "transcript.jsonl"

// converse runs the agent, records what it shows and stores the transcript.
func (uc *ChatTurnRunner) converse(ctx context.Context, turn ChatTurn, runner Runner, prepared preparation, conversation ChatConversation) ChatTurnEnd {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	after := context.WithoutCancel(ctx)
	recorder := newChatRecorder(turn.ID, prepared.redact, func(eventType string, data any) {
		uc.publish(after, turn.ThreadID, eventType, data)
	})
	recording, endRecording := context.WithCancel(after)
	defer endRecording()
	var background sync.WaitGroup
	background.Go(func() {
		save := func(ctx context.Context, activity ChatActivity) (bool, error) {
			return uc.Repo.SaveChatActivity(ctx, turn.ID, activity)
		}
		recorder.run(recording, uc.Logger, save, func() { stop(errChatTurnGone) })
	})
	result, err := runner.Turn(ctx, prepared.turn, recorder.handle)
	endRecording()
	background.Wait()

	end := uc.ending(ctx, turn, result, err, prepared.redact)
	end.Usage = result.Usage
	if end.Conversation = uc.keepTranscript(after, turn, result, conversation); end.Conversation == nil {
		end.Activity = recorder.finish(result.Text, notSaved(conversation))
	} else {
		end.Activity = recorder.finish(result.Text)
	}
	return end
}

// ending says how a turn ended that the runner carried out.
func (uc *ChatTurnRunner) ending(ctx context.Context, turn ChatTurn, result TurnResult, err error, hide *redact.Redactor) ChatTurnEnd {
	log := func(message string, args ...any) {
		uc.Logger.WarnContext(ctx, message, append([]any{"turn_id", turn.ID}, args...)...)
	}
	if err == nil && result.Outcome == RunCompleted {
		return ChatTurnEnd{Status: ChatTurnCompleted}
	}
	if end, ok := stopped(ctx); ok {
		return end
	}
	switch {
	case errors.Is(err, ErrRunnerLost):
		log("runner lost during a chat turn", "error", err)
		return failed(ChatRunnerLost)
	case err != nil:
		uc.Logger.ErrorContext(ctx, "chat turn failed", "turn_id", turn.ID, "error", err)
		return failed(ChatInternal)
	case result.Outcome == RunTimedOut:
		end := failed(ChatTimedOut)
		end.Status = ChatTurnTimedOut
		return end
	default:
		end := failed("")
		end.Failure = turnFailure(result.Failure)
		// The address may be that of a personal Auth Profile, which is no
		// secret to operators.
		log("chat turn failed", "code", string(end.Failure.Code), "detail", hide.String(result.Detail))
		return end
	}
}

// keepTranscript stores the transcript for the next turn. It returns nil when
// there is none or that fails: then the next turn continues from the previous
// one.
func (uc *ChatTurnRunner) keepTranscript(ctx context.Context, turn ChatTurn, result TurnResult, conversation ChatConversation) *ChatConversation {
	if len(result.Transcript) == 0 {
		uc.Logger.WarnContext(ctx, "chat turn left no transcript that could be kept", "turn_id", turn.ID)
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, chatRecordTimeout)
	defer cancel()
	stored, err := uc.Transcripts.Put(ctx, NewArtifact{Kind: ArtifactThreadTranscript, Name: transcriptName, Keep: true,
		Owner: ArtifactOwner{Type: ChatTranscriptOwner, ID: turn.ThreadID}}, bytes.NewReader(result.Transcript))
	if err != nil {
		uc.Logger.ErrorContext(ctx, "transcript of a chat turn not stored", "turn_id", turn.ID, "error", err)
		return nil
	}
	return &ChatConversation{SessionID: conversation.SessionID, TranscriptID: stored.ID, SavedTurn: turn.Number, CostUSD: result.Usage.SessionCostUSD}
}

// commit commits the QA Assets that a turn changed, unless its user may not
// prompt in the Project any more, and reports what happened. How the turn ended
// does not matter.
func (uc *ChatTurnRunner) commit(ctx context.Context, turn ChatTurn, workspace Workspace) ChatAssets {
	result, err := uc.Assets.CommitTurn(ctx, turn.ProjectID, AssetTurn{Dir: workspace.AssetsDir, Base: workspace.AssetsCommit,
		Author: AssetAuthor{UserID: turn.User.ID, Name: turn.User.Name}},
		func(ctx context.Context) error { return uc.checkUser(ctx, turn) })
	if errors.Is(err, Forbidden) {
		uc.Logger.InfoContext(ctx, "QA Assets of a chat turn left out, because its user lost access", "turn_id", turn.ID, "workspace_id", workspace.ID)
		return ChatAssets{Status: ChatAssetsFailed, WorkspaceID: workspace.ID}
	}
	if err != nil {
		uc.Logger.ErrorContext(ctx, "QA Assets of a chat turn not committed", "turn_id", turn.ID, "workspace_id", workspace.ID, "error", err)
		status := ChatAssetsFailed
		if errors.Is(err, AssetLimitReached) {
			status = ChatAssetsOverLimit
		}
		return ChatAssets{Status: status, WorkspaceID: workspace.ID}
	}
	report := ChatAssets{Status: ChatAssetsUnchanged, CommitID: result.CommitID,
		ConflictsTotal: len(result.Conflicts), SkippedTotal: len(result.Skipped),
		Conflicts: result.Conflicts[:min(len(result.Conflicts), maxReportedAssets)], Skipped: result.Skipped[:min(len(result.Skipped), maxReportedAssets)]}
	if result.CommitID != "" {
		report.Status = ChatAssetsCommitted
	}
	return report
}

func (uc *ChatTurnRunner) removeWorkspace(ctx context.Context, turn ChatTurn, workspace Workspace) {
	if err := uc.Workspaces.Remove(workspace); err != nil { // Workspaces are cleaned up again later.
		uc.Logger.WarnContext(ctx, "Workspace of a chat turn not removed", "turn_id", turn.ID, "workspace_id", workspace.ID, "error", err)
	}
}

// finish stores the end of a turn and tells the viewers. finished is false
// when the turn had ended or was deleted: CleanUpJob then deletes the
// transcript of end.
func (uc *ChatTurnRunner) finish(ctx context.Context, turn ChatTurn, end ChatTurnEnd) (finished bool, err error) {
	end.At = databaseNow()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), chatRecordTimeout)
	defer cancel()
	if finished, err = uc.Repo.FinishChatTurn(ctx, turn, end); err != nil {
		return false, fmt.Errorf("record chat turn: %w", err)
	}
	if !finished {
		return false, nil
	}
	turn.Status = end.Status
	uc.publish(ctx, turn.ThreadID, chatEventTurn, newChatTurnEvent(turn))
	return true, nil
}

// abandon ends a running turn whose worker died. The caller holds the lease.
func (uc *ChatTurnRunner) abandon(ctx context.Context, id string) error {
	turn, err := uc.Repo.UnfinishedChatTurn(ctx, id)
	if errors.Is(err, NotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read chat turn: %w", err)
	}
	uc.Logger.WarnContext(ctx, "chat turn interrupted by the end of its worker", "turn_id", turn.ID)
	conversation, err := uc.Repo.ChatConversation(ctx, turn.ThreadID)
	if err != nil && !errors.Is(err, NotFound) { // finish finds out that it was deleted.
		return fmt.Errorf("read conversation of chat thread: %w", err)
	}
	end := failed(ChatInterrupted)
	end.Activity = turn.Activity
	end.Activity.Items = append(end.Activity.Items, notSaved(conversation))
	end.Activity.Seq++
	if turn.StartedAt != nil {
		end.Usage.Duration = time.Since(*turn.StartedAt)
	}
	workspace, err := uc.Workspaces.Find(turn.WorkspaceID)
	if err == nil {
		workspace.AssetsCommit = turn.AssetsCommit
		if end.Assets = uc.commit(ctx, turn, workspace); end.Assets.WorkspaceID == "" {
			uc.removeWorkspace(ctx, turn, workspace)
		}
	} else if !errors.Is(err, NotFound) {
		uc.Logger.ErrorContext(ctx, "Workspace of an interrupted chat turn not found", "turn_id", turn.ID, "error", err)
		end.Assets = ChatAssets{Status: ChatAssetsFailed, WorkspaceID: turn.WorkspaceID}
	}
	_, err = uc.finish(ctx, turn, end)
	return err
}

// RecoverJob ends the turns whose worker died and queues again what the queue
// lost.
func (uc *ChatTurnRunner) RecoverJob() PeriodicJob {
	return PeriodicJob{Name: "chat_turns.recover", Every: chatRecoverInterval, Run: uc.recover}
}

func (uc *ChatTurnRunner) recover(ctx context.Context) error {
	turns, err := uc.Repo.UnfinishedChatTurns(ctx, databaseNow().Add(-chatRecoverAge))
	if err != nil {
		return fmt.Errorf("list unfinished chat turns: %w", err)
	}
	var errs []error
	for _, turn := range turns {
		if turn.Status == ChatTurnQueued {
			errs = append(errs, uc.Queue.EnqueueTurn(ctx, turn.ID))
			continue
		}
		lease, err := uc.Leases.Acquire(ctx, chatTurnLease(turn.ThreadID), turn.ID)
		if _, held := errors.AsType[*LeaseHeldError](err); held {
			continue // It has a worker.
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		errs = append(errs, uc.abandon(lease.Held(), turn.ID))
		uc.release(ctx, lease, turn)
	}
	return errors.Join(errs...)
}

// CleanUpJob deletes the transcripts that no Chat Thread refers to: replaced
// ones and those of deleted threads and Projects.
func (uc *ChatTurnRunner) CleanUpJob() PeriodicJob {
	return PeriodicJob{Name: "chat_transcripts.clean_up", Every: chatCleanUpInterval, Run: uc.cleanUp}
}

func (uc *ChatTurnRunner) cleanUp(ctx context.Context) error {
	unused, err := uc.Repo.UnusedTranscripts(ctx, time.Now().Add(-chatCleanUpAge), chatCleanUpBatch)
	if err != nil {
		return fmt.Errorf("list unused transcripts: %w", err)
	}
	var errs []error
	for _, id := range unused {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		errs = append(errs, uc.Transcripts.Delete(ctx, id))
	}
	return errors.Join(errs...)
}

// publish tells the viewers of a thread. They learn from the API what they
// miss here.
func (uc *ChatTurnRunner) publish(ctx context.Context, threadID, eventType string, data any) {
	if err := uc.Events.Publish(ctx, ChatSubject(threadID), eventType, data); err != nil {
		uc.Logger.WarnContext(ctx, "live event of a chat turn lost", "thread_id", threadID, "event", eventType, "error", err)
	}
}
