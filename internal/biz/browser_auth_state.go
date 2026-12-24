package biz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"edgerunner/internal/redact"
)

// captureTimeout is how long saving a browser session may take. It is shorter
// than the default REQUEST_TIMEOUT, so that the user learns the outcome.
const captureTimeout = 8 * time.Second

// PermissionUseAuthState lets a user see the labels of Browser Auth States and,
// if they may launch Test Runs, start those with one.
const PermissionUseAuthState = "browser_auth_states:read"

// BrowserAuthState is a browser session that was saved under a label, with
// which Test Runs of its Target Environment start signed in.
type BrowserAuthState struct {
	ID, ProjectID, EnvironmentID string
	// Label is unique in the Target Environment.
	Label string
	// Cookies and Origins count what is in it.
	Cookies, Origins int
	// CapturedBy is zero after the account was deleted.
	CapturedBy UserRef
	CapturedAt time.Time
	// SealedState is the storageState of Playwright, encrypted for the row ID.
	// Lists leave it out.
	SealedState []byte
}

// BrowserAuthStateRepo stores Browser Auth States.
type BrowserAuthStateRepo interface {
	// BrowserAuthStates returns those of a Target Environment ordered by label,
	// or NotFound when the Project has no such environment.
	BrowserAuthStates(ctx context.Context, projectID, environmentID string) ([]BrowserAuthState, error)
	// BrowserAuthState returns one with its SealedState, or NotFound.
	BrowserAuthState(ctx context.Context, projectID, environmentID, id string) (BrowserAuthState, error)
	// SaveBrowserAuthState stores s, whose state seal encrypts for the ID of the
	// row. When the label is taken, it returns BrowserAuthStateLabelTaken or,
	// with replace set, overwrites the state and keeps the ID.
	SaveBrowserAuthState(ctx context.Context, s BrowserAuthState, seal func(id string) []byte, replace bool) (id string, err error)
	DeleteBrowserAuthState(ctx context.Context, projectID, environmentID, id string) error
}

// BrowserAuthStateUsecase manages the Browser Auth States of a Target
// Environment and hands them to test processes.
type BrowserAuthStateUsecase struct {
	Repo   BrowserAuthStateRepo
	Cipher *SecretCipher
	Audit  *Auditor
}

// Delete removes a state. Test Runs that wait with it fail.
func (uc BrowserAuthStateUsecase) Delete(ctx context.Context, projectID, environmentID, id string) (err error) {
	defer func() {
		event := projectEvent(AuditBrowserAuthStateDelete, TargetTargetEnvironment, projectID, environmentID)
		event.Details["auth_state_id"] = id
		uc.Audit.Result(ctx, event, err)
	}()
	if uuid.Validate(id) != nil {
		return NotFound
	}
	return uc.Repo.DeleteBrowserAuthState(ctx, projectID, environmentID, id)
}

// Find returns a state of the Target Environment without its content. It
// returns UnknownBrowserAuthState, as an *InvalidField, when there is none: use
// it for a reference in a request.
func (uc BrowserAuthStateUsecase) Find(ctx context.Context, projectID, environmentID, id string) (BrowserAuthState, error) {
	state, err := BrowserAuthState{}, error(NotFound)
	if uuid.Validate(id) == nil {
		state, err = uc.Repo.BrowserAuthState(ctx, projectID, environmentID, id)
	}
	if errors.Is(err, NotFound) {
		err = &InvalidField{Code: UnknownBrowserAuthState, Field: "authStateId", Reason: "The Target Environment has no such Browser Auth State"}
	}
	state.SealedState = nil
	return state, err
}

// ForPlaywright returns the decrypted state for a Playwright process, and
// everything in it that must be hidden from the output. It belongs nowhere
// else. It returns NotFound after the state was deleted.
func (uc BrowserAuthStateUsecase) ForPlaywright(ctx context.Context, projectID, environmentID, id string) (state Secret, hidden []string, err error) {
	stored, err := uc.Repo.BrowserAuthState(ctx, projectID, environmentID, id)
	if err != nil {
		return Secret{}, nil, err
	}
	content, err := uc.Cipher.Open(stored.ID, stored.SealedState)
	if err != nil {
		return Secret{}, nil, fmt.Errorf("browser auth state %s: %w", id, err)
	}
	parsed, err := parseBrowserSession(content)
	if err != nil {
		return Secret{}, nil, err
	}
	return NewSecret(string(content)), parsed.secrets(), nil
}

// browserSession is what counts of a storageState of Playwright.
type browserSession struct {
	Cookies []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"cookies"`
	Origins []struct {
		Origin       string `json:"origin"`
		LocalStorage []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"localStorage"`
		IndexedDB any `json:"indexedDB"`
	} `json:"origins"`
}

// parseBrowserSession reads what a runner returned. The error quotes nothing.
func parseBrowserSession(content []byte) (browserSession, error) {
	var s browserSession
	if json.Unmarshal(content, &s) != nil {
		return browserSession{}, errors.New("the state of the browser is not one of Playwright")
	}
	return s, nil
}

// A text in the storage of a page counts as a credential from minToken bytes,
// unless it has spaces. Shorter ones are settings such as a language, and
// longer than maxToken are caches.
const (
	minToken = 16
	maxToken = 8 << 10
)

// secrets returns the values of all cookies, and what looks like a token in
// the storage.
func (s browserSession) secrets() []string {
	var out []string
	add := func(value string) {
		out = append(out, value)
		if decoded, err := url.PathUnescape(value); err == nil && decoded != value {
			out = append(out, decoded) // Servers show it that way.
		}
	}
	var stored func(value any)
	stored = func(value any) {
		switch v := value.(type) {
		case string:
			var inner any
			if json.Unmarshal([]byte(v), &inner) == nil {
				if _, isText := inner.(string); isText || strings.HasPrefix(strings.TrimSpace(v), "{") || strings.HasPrefix(strings.TrimSpace(v), "[") {
					stored(inner)
					return
				}
			}
			if len(v) >= minToken && len(v) <= maxToken && !strings.ContainsFunc(v, unicode.IsSpace) {
				add(v)
			}
		case []any:
			for _, item := range v {
				stored(item)
			}
		case map[string]any:
			for _, item := range v {
				stored(item)
			}
		}
	}
	for _, cookie := range s.Cookies {
		add(cookie.Value)
	}
	for _, origin := range s.Origins {
		for _, entry := range origin.LocalStorage {
			stored(entry.Value)
		}
		stored(origin.IndexedDB)
	}
	return out
}

// AuthStateRequest asks the worker with a browser to save its session.
type AuthStateRequest struct {
	Label   string `json:"label"`
	Replace bool   `json:"replace"`
	UserID  string `json:"userId"`
	// TakeoverID is that of the user's takeover, or empty.
	TakeoverID string `json:"takeoverId"`
}

// AuthStateAnswer is what became of an AuthStateRequest. The session itself
// never leaves the worker except encrypted.
type AuthStateAnswer struct {
	// ID is that of the saved BrowserAuthState, or empty.
	ID string `json:"id,omitempty"`
	// Failure says why there is none, and is empty for an internal error, which
	// the worker logged. HeldBy goes with TakeoverHeld.
	Failure Failure `json:"failure,omitempty"`
	HeldBy  string  `json:"heldBy,omitempty"`
}

// AuthStateRequests carries requests to the worker that has the browser of a
// run, named by the ID of the run.
type AuthStateRequests interface {
	// Send waits for the answer. It returns the error of ctx, and one matching
	// Unavailable when Redis cannot be reached.
	Send(ctx context.Context, run string, request AuthStateRequest) (AuthStateAnswer, error)
	// Serve answers the requests, one after the other, until ctx ends. The ctx
	// of a call of answer ends when nobody waits for it any more.
	Serve(ctx context.Context, run string, answer func(ctx context.Context, request AuthStateRequest) AuthStateAnswer)
}

// NewBrowserAuthState says how to save the session of a live browser.
type NewBrowserAuthState struct {
	Label string
	// Replace overwrites the state that has the label.
	Replace bool
	// TakeoverID is that of the caller's takeover. Without one, nobody may have
	// control: the session could be somebody else's.
	TakeoverID string
}

// SaveAuthState saves the session of the browser of a live run as a Browser
// Auth State of the run's Target Environment. The caller also needs
// PermissionTakeover, because whoever can use the session controls the
// browser. It returns the errors of ClaimTakeover, TakeoverLost,
// BrowserAuthStateLabelTaken, BrowserNotOpen, BrowserAuthStateEmpty and
// BrowserAuthStateTooLarge.
func (uc TestRunUsecase) SaveAuthState(ctx context.Context, by Identity, projectID, id string, in NewBrowserAuthState) (_ BrowserAuthState, err error) {
	event := AuditEvent{Action: AuditBrowserAuthStateSave, TargetType: TargetTestRun, TargetID: id,
		Details: map[string]any{"project_id": projectID, "label": in.Label, "replace": in.Replace}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if !by.Profile.May(PermissionTakeover) {
		return BrowserAuthState{}, Forbidden
	}
	run, err := uc.controllable(ctx, projectID, id)
	if err != nil {
		return BrowserAuthState{}, err
	}
	if in.TakeoverID != "" {
		if _, err := uc.ownTakeover(ctx, by, projectID, id, in.TakeoverID); err != nil {
			return BrowserAuthState{}, err
		}
	}
	waiting, cancel := context.WithTimeoutCause(ctx, captureTimeout, Unavailable)
	defer cancel()
	answer, err := uc.AuthStateRequests.Send(waiting, id, AuthStateRequest{Label: in.Label, Replace: in.Replace, UserID: by.Profile.ID, TakeoverID: in.TakeoverID})
	switch {
	case err != nil && waiting.Err() != nil:
		return BrowserAuthState{}, context.Cause(waiting)
	case err != nil:
		return BrowserAuthState{}, err
	case answer.Failure == TakeoverHeld:
		return BrowserAuthState{}, &TakeoverHeldError{Holder: TakeoverHolder{User: UserRef{Name: answer.HeldBy}}}
	case answer.Failure != "":
		return BrowserAuthState{}, answer.Failure
	case answer.ID == "":
		return BrowserAuthState{}, errors.New("the worker could not save the browser auth state")
	}
	event.Details["auth_state_id"] = answer.ID
	return uc.AuthStates.Find(ctx, projectID, run.Environment.ID, answer.ID)
}

// captureAuthState answers one request. The worker does it, so that the session
// passes neither Redis nor an API process in clear text.
func (w TestRunWorker) captureAuthState(ctx context.Context, run TestRun, runner Runner, hide *redact.Redactor, request AuthStateRequest) AuthStateAnswer {
	id, err := w.saveAuthState(ctx, run, runner, hide, request)
	if held, ok := errors.AsType[*TakeoverHeldError](err); ok {
		return AuthStateAnswer{Failure: TakeoverHeld, HeldBy: held.Holder.User.Name}
	}
	if failure, ok := errors.AsType[Failure](err); ok {
		return AuthStateAnswer{Failure: failure}
	}
	if err != nil {
		w.Logger.ErrorContext(ctx, "browser auth state not saved", "test_run_id", run.ID, "error", hide.String(err.Error()))
	}
	return AuthStateAnswer{ID: id}
}

func (w TestRunWorker) saveAuthState(ctx context.Context, run TestRun, runner Runner, hide *redact.Redactor, request AuthStateRequest) (string, error) {
	takeover, err := w.Takeovers.Current(ctx, run.ID)
	if err != nil {
		return "", err
	}
	if h := takeover.Holder; h != nil && h.ID != request.TakeoverID {
		return "", &TakeoverHeldError{Holder: *h}
	}
	content, err := runner.AuthState(ctx)
	if err != nil {
		return "", err
	}
	session, err := parseBrowserSession(content)
	if err != nil {
		return "", err
	}
	if len(session.Cookies) == 0 && len(session.Origins) == 0 {
		return "", BrowserAuthStateEmpty
	}
	// The trace of this run has the same session.
	hide.ExtendTokens(session.secrets()...)
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	state := BrowserAuthState{ID: id.String(), ProjectID: run.ProjectID, EnvironmentID: run.Environment.ID, Label: request.Label,
		Cookies: len(session.Cookies), Origins: len(session.Origins), CapturedBy: UserRef{ID: request.UserID}, CapturedAt: time.Now().UTC()}
	return w.AuthStates.Repo.SaveBrowserAuthState(ctx, state, func(id string) []byte { return w.AuthStates.Cipher.Seal(id, content) }, request.Replace)
}
