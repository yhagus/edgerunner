package biz

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// PermissionTakeover lets a user take control of live browsers.
const PermissionTakeover = "interactive_takeover:claim"

// ViewerTTL is how long a viewer ID opens a preview. It covers the life of
// the link that it is part of.
const ViewerTTL = ResourceTokenTTL + time.Minute

// Takeover says who controls the browser of a live run.
type Takeover struct {
	// Holder is nil when nobody does.
	Holder *TakeoverHolder
	// ExpiresAt is when the holder loses control without another sign of life.
	ExpiresAt time.Time
	// Paused tells that the automation has stopped for the holder.
	Paused bool
	// Ended is how the latest takeover ended, nil while there is a holder and
	// when nobody ever had control.
	Ended *TakeoverEnd
	// Closed is set once the browser can no longer be controlled.
	Closed bool
}

// TakeoverHolder is one user in one tab of a browser.
type TakeoverHolder struct {
	// ID names this takeover. Only its holder knows it.
	ID        string
	User      UserRef
	SessionID string // The Login Session.
	ViewerID  string // The preview whose keyboard and pointer count, or empty.
	ClaimedAt time.Time
}

// TakeoverEnd is how somebody lost control.
type TakeoverEnd struct {
	Reason TakeoverEndReason
	User   UserRef
}

// TakeoverEndReason says why control ended.
type TakeoverEndReason string

// The reasons.
const (
	TakeoverReleased TakeoverEndReason = "released"
	// TakeoverExpired means that the holder showed no sign of life.
	TakeoverExpired TakeoverEndReason = "expired"
	// TakeoverDisconnected means that the holder's preview closed and did not
	// come back in time.
	TakeoverDisconnected TakeoverEndReason = "disconnected"
	// TakeoverAccessLost means that the user signed out, was deactivated or may
	// not control the run any more: see TestRun.CheckControl.
	TakeoverAccessLost TakeoverEndReason = "access_lost"
	TakeoverRunEnded   TakeoverEndReason = "run_ended"
)

// ErrTakeoverClosed rejects a claim on a browser that is about to end.
var ErrTakeoverClosed = errors.New("the browser can no longer be controlled")

// TakeoverHeldError rejects a second holder. It matches TakeoverHeld.
type TakeoverHeldError struct{ Holder TakeoverHolder }

func (e *TakeoverHeldError) Error() string { return string(TakeoverHeld) }

// Unwrap returns the failure code.
func (e *TakeoverHeldError) Unwrap() error { return TakeoverHeld }

// Reason says who has control.
func (e *TakeoverHeldError) Reason() string {
	return e.Holder.User.Name + " has control of the browser"
}

// Takeovers grants control of live browsers across processes, to one holder at
// a time. A browser is named by the ID of its Test Run.
//
// Control ends by itself: some time after the last sign of life, and much
// sooner after Disconnect. Every method returns an error matching Unavailable
// within seconds when Redis cannot be reached.
type Takeovers interface {
	// Claim gives control to holder, or returns a *TakeoverHeldError or
	// ErrTakeoverClosed.
	Claim(ctx context.Context, run string, holder TakeoverHolder) (Takeover, error)
	// Renew is a sign of life of the holder with the ID. Another viewerID than
	// before moves control to that preview; an empty one keeps it. Without
	// another preview it does not save a holder whose preview closed. It returns
	// TakeoverLost when the takeover is over.
	Renew(ctx context.Context, run, id, viewerID string) (Takeover, error)
	// End takes control away from the holder with the ID. It does nothing when
	// that takeover is over.
	End(ctx context.Context, run, id string, reason TakeoverEndReason) error
	// SetPaused records whether the automation has stopped for the holder.
	SetPaused(ctx context.Context, run, id string, paused bool) error
	// Close ends the takeover with TakeoverRunEnded and refuses others.
	Close(ctx context.Context, run string) error
	// Current returns who has control.
	Current(ctx context.Context, run string) (Takeover, error)
	// Follow calls seen with the state at once, soon after every change, and
	// from time to time, until ctx ends. While Redis is away it does not call
	// seen: the takeover it reported last ends at its ExpiresAt all the same.
	Follow(ctx context.Context, run string, seen func(Takeover))

	// Attend admits a viewer with the ID once: a second preview from the same
	// link gets false, and can never have control.
	Attend(ctx context.Context, viewerID string) (bool, error)
	// Alive is a sign of life of a preview. It counts when that has control.
	Alive(ctx context.Context, run, viewerID string) error
	// Disconnect reports that a preview closed. When it has control, that ends
	// soon unless Renew moves it to another one.
	Disconnect(ctx context.Context, run, viewerID string) error
	// Beat is how often a preview has to show that it is alive.
	Beat() time.Duration
}

// ClaimTakeover gives by control of the browser of their live run. viewerID is
// the preview that gets the keyboard and the pointer, from its link. Without one
// the automation only pauses. The errors are those of controlledScreen,
// TestRunNotLive and *TakeoverHeldError.
func (uc TestRunUsecase) ClaimTakeover(ctx context.Context, by Identity, projectID, id, viewerID string) (run TestRun, takeover Takeover, err error) {
	defer func() { uc.auditTakeover(ctx, AuditTakeoverClaim, projectID, id, err) }()
	if run, err = uc.controllable(ctx, by.Profile, projectID, id); err != nil {
		return TestRun{}, Takeover{}, err
	}
	takeover, err = uc.Takeovers.Claim(ctx, id, TakeoverHolder{ID: uuid.NewString(), User: by.Profile.Ref(),
		SessionID: by.SessionID, ViewerID: viewerID, ClaimedAt: time.Now().UTC()})
	if errors.Is(err, ErrTakeoverClosed) {
		err = TestRunNotLive
	}
	return run, takeover, err
}

// controlledScreen returns a run of the Project that has a screen and that by may
// take over. It returns NotFound, Forbidden or TestRunHasNoPreview.
func (uc TestRunUsecase) controlledScreen(ctx context.Context, by Profile, projectID, id string) (TestRun, error) {
	run, err := uc.findControlled(ctx, by, projectID, id, PermissionTakeover)
	if err != nil {
		return TestRun{}, err
	}
	return run, run.checkPreviewed()
}

// controllable returns the run of controlledScreen if its browser is there right
// now, and TestRunNotLive otherwise.
func (uc TestRunUsecase) controllable(ctx context.Context, by Profile, projectID, id string) (TestRun, error) {
	run, err := uc.controlledScreen(ctx, by, projectID, id)
	if err == nil && (run.Status != TestRunRunning || run.Preview != PreviewLive) {
		err = TestRunNotLive
	}
	return run, err
}

// RenewTakeover keeps control, and moves it to the preview viewerID after a
// reconnect. It returns TakeoverLost when by no longer has the takeover.
func (uc TestRunUsecase) RenewTakeover(ctx context.Context, by Identity, projectID, id, takeoverID, viewerID string) (TestRun, Takeover, error) {
	run, err := uc.ownTakeover(ctx, by, projectID, id, takeoverID)
	if err != nil {
		return TestRun{}, Takeover{}, err
	}
	takeover, err := uc.Takeovers.Renew(ctx, id, takeoverID, viewerID)
	return run, takeover, err
}

// ReleaseTakeover gives control back. A takeover that is over is no error.
func (uc TestRunUsecase) ReleaseTakeover(ctx context.Context, by Identity, projectID, id, takeoverID string) (err error) {
	defer func() { uc.auditTakeover(ctx, AuditTakeoverRelease, projectID, id, err) }()
	if _, err := uc.ownTakeover(ctx, by, projectID, id, takeoverID); errors.Is(err, TakeoverLost) {
		return nil
	} else if err != nil {
		return err
	}
	return uc.Takeovers.End(ctx, id, takeoverID, TakeoverReleased)
}

// endTakeover takes control of the browser away from whoever has it.
func (uc TestRunUsecase) endTakeover(ctx context.Context, id string, reason TakeoverEndReason) error {
	takeover, err := uc.Takeovers.Current(ctx, id)
	if err != nil || takeover.Holder == nil {
		return err
	}
	return uc.Takeovers.End(ctx, id, takeover.Holder.ID, reason)
}

// ownTakeover returns the run if by has the takeover with the ID, or
// TakeoverLost. The ID alone is not enough: control belongs to one Login
// Session. The other errors are those of controlledScreen.
func (uc TestRunUsecase) ownTakeover(ctx context.Context, by Identity, projectID, id, takeoverID string) (TestRun, error) {
	run, err := uc.controlledScreen(ctx, by.Profile, projectID, id)
	if err != nil {
		return TestRun{}, err
	}
	takeover, err := uc.Takeovers.Current(ctx, id)
	if err != nil {
		return TestRun{}, err
	}
	if h := takeover.Holder; h == nil || h.ID != takeoverID || !h.is(by) {
		return TestRun{}, TakeoverLost
	}
	return run, nil
}

// is reports whether by is the holder, in the same Login Session.
func (h TakeoverHolder) is(by Identity) bool {
	return h.User.ID == by.Profile.ID && h.SessionID == by.SessionID
}

// ControlsUntil returns until when the input of a preview counts, as long as
// nothing else becomes known. It is the zero time when it does not count.
func (t Takeover) ControlsUntil(by Identity, viewerID string) time.Time {
	if h := t.Holder; h == nil || viewerID == "" || h.ViewerID != viewerID || !h.is(by) {
		return time.Time{}
	}
	return t.ExpiresAt
}

// Takeover returns the run with who controls its browser. It returns the
// errors of Previewed.
func (uc TestRunUsecase) Takeover(ctx context.Context, projectID, id string) (TestRun, Takeover, error) {
	run, err := uc.Previewed(ctx, projectID, id)
	if err != nil {
		return TestRun{}, Takeover{}, err
	}
	takeover, err := uc.Takeovers.Current(ctx, id)
	return run, takeover, err
}

func (uc TestRunUsecase) auditTakeover(ctx context.Context, action AuditAction, projectID, id string, err error) {
	uc.Audit.Result(ctx, projectEvent(action, TargetTestRun, projectID, id), err)
}
