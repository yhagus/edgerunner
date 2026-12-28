package biz

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ChatUsecase manages Chat Threads and sends turns, which ChatTurnRunner
// executes in a worker. Each operation acts for one user and returns NotFound
// for a thread that they did not create.
type ChatUsecase struct {
	Repo         ChatRepo
	Refs         BranchMappingUsecase
	AuthProfiles AuthProfileUsecase
	Queue        ChatTurnQueue
	Leases       Leases
	Events       LiveEvents
	Transcripts  *ArtifactStore
	Audit        *Auditor
	Logger       *slog.Logger
}

// Create adds a Chat Thread to its Project. It sets the ID, the times and the
// conversation of t.
func (uc ChatUsecase) Create(ctx context.Context, t ChatThread) (_ ChatThread, err error) {
	event := projectEvent(AuditChatThreadCreate, TargetChatThread, t.ProjectID, "")
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if err := uc.checkTargets(ctx, t.ProjectID, &t.EnvironmentID, &t.Overrides); err != nil {
		return ChatThread{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return ChatThread{}, err
	}
	t.ID, event.TargetID, t.Title = id.String(), id.String(), strings.TrimSpace(t.Title)
	t.Conversation = ChatConversation{SessionID: uuid.NewString()}
	t.CreatedAt = databaseNow()
	t.UpdatedAt = t.CreatedAt
	if err := uc.Repo.InsertChatThread(ctx, t); err != nil {
		return ChatThread{}, err
	}
	return t, nil
}

// Update applies patch to a Chat Thread of the user. An active turn goes on as it was
// sent.
func (uc ChatUsecase) Update(ctx context.Context, projectID, userID, id string, patch ChatThreadPatch) (_ ChatThread, err error) {
	event := projectEvent(AuditChatThreadUpdate, TargetChatThread, projectID, id)
	event.Details["changed"] = setFields(patchField{"title", patch.Title != nil}, patchField{"target_environment_id", patch.EnvironmentID != nil},
		patchField{"branch_overrides", patch.Overrides != nil})
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if patch.Title != nil {
		if *patch.Title = strings.TrimSpace(*patch.Title); *patch.Title == "" {
			return ChatThread{}, &InvalidField{Code: InvalidChatRequest, Field: "title", Reason: "Must not be blank"}
		}
	}
	if err := uc.checkTargets(ctx, projectID, patch.EnvironmentID, patch.Overrides); err != nil {
		return ChatThread{}, err
	}
	if err := uc.Repo.UpdateChatThread(ctx, projectID, userID, id, patch, databaseNow()); err != nil {
		return ChatThread{}, err
	}
	uc.publish(ctx, id, chatEventThread, chatThreadEvent{ThreadID: id})
	return uc.Repo.ChatThread(ctx, projectID, userID, id)
}

// Delete removes a Chat Thread of the user with its turns.
func (uc ChatUsecase) Delete(ctx context.Context, projectID, userID, id string) (err error) {
	event := projectEvent(AuditChatThreadDelete, TargetChatThread, projectID, id)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	thread, err := uc.Repo.ChatThread(ctx, projectID, userID, id)
	if err != nil {
		return err
	}
	if err := uc.Repo.DeleteChatThread(ctx, projectID, userID, id); err != nil {
		return err
	}
	if transcript := thread.Conversation.TranscriptID; transcript != "" {
		if err := uc.Transcripts.Delete(ctx, transcript); err != nil { // ChatTurnRunner.CleanUpJob tries again.
			uc.Logger.WarnContext(ctx, "transcript of a deleted chat thread not removed", "thread_id", id, "error", err)
		}
	}
	if err := uc.Events.Finish(ctx, ChatSubject(id), chatEventDeleted, chatThreadEvent{ThreadID: id}); err != nil {
		uc.Logger.WarnContext(ctx, "viewers not told about a deleted chat thread", "thread_id", id, "error", err)
	}
	return nil
}

// ChatPrompt is a request for a turn.
type ChatPrompt struct {
	Attachments []ChatAttachment
	Text        string
	// AuthProfileID is a shared Auth Profile or a personal one of the user. An
	// empty Model selects its default.
	AuthProfileID, Model string
	SlowMotion           time.Duration
	// EnvironmentID and Overrides replace those of the thread unless nil.
	EnvironmentID *string
	Overrides     *map[string]string
}

// Send queues a turn. It pins the commits the agent will see and checks
// everything that a user can put right.
//
// It returns a *ChatThreadBusyError, an *UnresolvedRefsError, an
// *InvalidField, or Unavailable when the queue is down.
func (uc ChatUsecase) Send(ctx context.Context, projectID, threadID string, user UserRef, prompt ChatPrompt) (_ ChatTurn, err error) {
	event := projectEvent(AuditChatTurnSend, TargetChatThread, projectID, threadID)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	thread, err := uc.Repo.ChatThread(ctx, projectID, user.ID, threadID)
	if err != nil {
		return ChatTurn{}, err
	}
	if thread.Active != nil { // InsertChatTurn makes sure of it.
		return ChatTurn{}, &ChatThreadBusyError{Turn: *thread.Active}
	}
	if err := validateAttachments(prompt.Attachments); err != nil {
		return ChatTurn{}, err
	}
	if strings.TrimSpace(prompt.Text) == "" {
		return ChatTurn{}, &InvalidField{Code: InvalidChatRequest, Field: "prompt", Reason: "Must not be blank"}
	}
	auth, err := uc.AuthProfiles.Resolve(ctx, user.ID, prompt.AuthProfileID, prompt.Model)
	switch {
	case errors.Is(err, NotFound):
		return ChatTurn{}, &InvalidField{Code: InvalidChatRequest, Field: "authProfileId", Reason: "Unknown Auth Profile"}
	case errors.Is(err, ModelNotAllowed):
		return ChatTurn{}, &InvalidField{Code: ModelNotAllowed, Field: "model", Reason: "The Auth Profile does not offer this model"}
	case err != nil:
		return ChatTurn{}, err
	}
	target, err := uc.target(ctx, thread, prompt)
	if err != nil {
		return ChatTurn{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return ChatTurn{}, err
	}
	turn := ChatTurn{ID: id.String(), ThreadID: threadID, ProjectID: projectID, Status: ChatTurnQueued, User: user, Prompt: prompt.Text, Attachments: prompt.Attachments,
		EnvironmentID: target.Environment.ID, EnvironmentName: target.Environment.Name,
		AuthProfileID: auth.ProfileID, Model: auth.Model, SlowMotion: prompt.SlowMotion, CreatedAt: databaseNow()}
	for _, ref := range target.Repositories {
		turn.Repositories = append(turn.Repositories, ChatRepository{RepositoryRef: ref})
	}
	event.Details["turn_id"], event.Details["model"] = turn.ID, turn.Model
	title := firstLine(prompt.Text, maxChatTitle)
	turn.Number, err = uc.Repo.InsertChatTurn(ctx, turn, ChatThreadPatch{Title: &title, EnvironmentID: prompt.EnvironmentID, Overrides: prompt.Overrides})
	if err != nil {
		return ChatTurn{}, err
	}
	// Before a worker can publish more.
	uc.publish(ctx, threadID, chatEventTurn, newChatTurnEvent(turn))
	if err := uc.Queue.EnqueueTurn(ctx, turn.ID); err != nil {
		err = errors.Join(Unavailable, err, uc.Repo.DeleteQueuedChatTurn(context.WithoutCancel(ctx), turn.ID))
		uc.publish(ctx, threadID, chatEventThread, chatThreadEvent{ThreadID: threadID})
		return ChatTurn{}, err
	}
	return turn, nil
}

// target resolves the Target Environment and the commits of a turn.
func (uc ChatUsecase) target(ctx context.Context, thread ChatThread, prompt ChatPrompt) (ResolvedEnvironment, error) {
	if err := uc.checkTargets(ctx, thread.ProjectID, prompt.EnvironmentID, prompt.Overrides); err != nil {
		return ResolvedEnvironment{}, err
	}
	environmentID, overrides := thread.EnvironmentID, thread.Overrides
	if prompt.EnvironmentID != nil {
		environmentID = *prompt.EnvironmentID
	}
	if environmentID == "" {
		return ResolvedEnvironment{}, &InvalidField{Code: InvalidChatRequest, Field: "targetEnvironmentId", Reason: "Choose a Target Environment"}
	}
	if prompt.Overrides != nil {
		overrides = *prompt.Overrides
	} else {
		repositories, err := uc.Repo.TrackedRepositories(ctx, thread.ProjectID, "")
		if err != nil {
			return ResolvedEnvironment{}, err
		}
		overrides = knownOverrides(overrides, repositories)
	}
	return uc.Refs.Resolve(ctx, thread.ProjectID, environmentID, overrides)
}

// checkTargets requires that the environment and the overridden repositories
// belong to the Project. nil values are not checked.
func (uc ChatUsecase) checkTargets(ctx context.Context, projectID string, environmentID *string, overrides *map[string]string) error {
	repositories, err := uc.Repo.TrackedRepositories(ctx, projectID, "")
	if err != nil {
		return err // NotFound for an unknown Project.
	}
	if environmentID != nil {
		_, err := uc.Refs.Repo.TargetEnvironments(ctx, projectID, *environmentID)
		if errors.Is(err, NotFound) {
			return &InvalidField{Code: InvalidChatRequest, Field: "targetEnvironmentId", Reason: "Unknown Target Environment"}
		}
		if err != nil {
			return err
		}
	}
	if overrides != nil && len(knownOverrides(*overrides, repositories)) < len(*overrides) {
		return &InvalidField{Code: InvalidChatRequest, Field: "branchOverrides", Reason: "Names an unknown Tracked Repository"}
	}
	return nil
}

// Cancel ends the active turn of a thread of the user, or only the one with turnID unless
// that is empty. It returns the turn, which goes on for a moment when it was
// running, or ChatThreadIdle.
func (uc ChatUsecase) Cancel(ctx context.Context, projectID, userID, threadID, turnID string) (_ ChatTurn, err error) {
	event := projectEvent(AuditChatTurnCancel, TargetChatThread, projectID, threadID)
	event.Details["turn_id"] = turnID
	defer func() { uc.Audit.Result(ctx, event, err) }()
	thread, err := uc.Repo.ChatThread(ctx, projectID, userID, threadID)
	if err != nil {
		return ChatTurn{}, err
	}
	if thread.Active == nil || turnID != "" && thread.Active.ID != turnID {
		return ChatTurn{}, ChatThreadIdle
	}
	turnID = thread.Active.ID
	event.Details["turn_id"] = turnID
	if err := uc.stopTurn(ctx, *thread.Active); err != nil {
		return ChatTurn{}, err
	}
	return uc.Repo.ChatTurn(ctx, thread, turnID)
}

// stopTurn cancels an active turn if it is queued, and asks its worker to stop it
// otherwise.
func (uc ChatUsecase) stopTurn(ctx context.Context, turn ChatTurn) error {
	cancelled, err := uc.Repo.CancelQueuedChatTurn(ctx, turn.ID, databaseNow())
	if err != nil {
		return err
	}
	if cancelled {
		turn.Status = ChatTurnCancelled
		uc.publish(ctx, turn.ThreadID, chatEventTurn, newChatTurnEvent(turn))
		return nil
	}
	// Without a holder the turn has just ended, or its worker died: then
	// ChatTurnRunner.RecoverJob ends it soon.
	if err := uc.Leases.Stop(ctx, chatTurnLease(turn.ThreadID), turn.ID); err != nil && !errors.Is(err, ErrLeaseNotHeld) {
		return err
	}
	return nil
}

// publish tells the viewers of a thread. They learn from the API what they
// miss here.
func (uc ChatUsecase) publish(ctx context.Context, threadID, eventType string, data any) {
	if err := uc.Events.Publish(ctx, ChatSubject(threadID), eventType, data); err != nil {
		uc.Logger.WarnContext(ctx, "live event of a chat thread lost", "thread_id", threadID, "event", eventType, "error", err)
	}
}
