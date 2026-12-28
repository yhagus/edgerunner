package biz

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"edgerunner/internal/redact"
)

const (
	// maxPreviewViewers is how many people can watch a run at the same time.
	// The runner sends the screen to each of them.
	maxPreviewViewers = 12
	// previewInterval is how often a viewer looks whether the browser is there.
	previewInterval = 500 * time.Millisecond
	// previewEndTimeout is how long a viewer whose connection ended waits for
	// the worker to record that the browser is gone.
	previewEndTimeout = 5 * time.Second
)

// PreviewState says whether the browser of a Test Run can be watched.
type PreviewState string

// The states of a live preview, in their order.
const (
	// PreviewNone is for a mode without a screen.
	PreviewNone     PreviewState = "none"
	PreviewStarting PreviewState = "starting"
	PreviewLive     PreviewState = "live"
	PreviewEnded    PreviewState = "ended"
)

// ErrPreviewEnded reports that the browser of a run is gone for good.
var ErrPreviewEnded = errors.New("the live preview has ended")

// eventPreview tells the viewers of a run about a new PreviewState.
const eventPreview = "preview"

type previewEvent struct {
	State PreviewState `json:"state"`
}

// showScreen lets viewers watch the live run that runner is about to execute.
// Their input goes through control, and what they type is a secret. The
// returned function ends that when the browser is gone.
func (w TestRunWorker) showScreen(ctx context.Context, run TestRun, runner Runner, control *browserControl, hide *redact.Redactor, changed func(PreviewState)) (stop func()) {
	set := func(state PreviewState) {
		ctx := context.WithoutCancel(ctx)
		if err := retry(ctx, func(ctx context.Context) error { return w.Repo.SetTestRunPreview(ctx, run.ID, state) }); err != nil {
			w.Logger.ErrorContext(ctx, "state of a live preview not recorded", "test_run_id", run.ID, "state", string(state), "error", err)
		}
		if err := w.Events.Publish(ctx, testRunKey(run.ID), eventPreview, previewEvent{State: state}); err != nil {
			w.Logger.WarnContext(ctx, "progress of a test run not published", "test_run_id", run.ID, "error", err)
		}
		if changed != nil {
			changed(state)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	var showing sync.WaitGroup
	showing.Go(func() {
		// This waits for the screen; every viewer gets a connection of their own.
		screen, err := runner.Display(ctx)
		if err != nil {
			if ctx.Err() == nil {
				w.Logger.WarnContext(ctx, "screen of a test run not reachable", "test_run_id", run.ID, "error", err)
			}
			return
		}
		screen.Close()
		set(PreviewLive)
		w.Screens.Offer(ctx, run.ID, maxPreviewViewers, func(ctx context.Context, viewer io.ReadWriter) {
			if err := connectViewer(ctx, runner, control, hide, viewer); err != nil && ctx.Err() == nil {
				w.Logger.InfoContext(ctx, "viewer of a live preview disconnected", "test_run_id", run.ID, "error", err)
			}
		})
	})
	return func() {
		cancel()
		showing.Wait()
		set(PreviewEnded)
	}
}

// connectViewer carries bytes between a viewer and the screen of runner until
// either side ends.
func connectViewer(ctx context.Context, runner Runner, control *browserControl, hide *redact.Redactor, viewer io.ReadWriter) error {
	screen, err := runner.Display(ctx)
	if err != nil {
		return err
	}
	// Closing the screen ends both directions, and the runner lets go of what
	// the viewer still presses. The caller hangs up on the viewer, which ends the
	// reading from it.
	input := control.connect(screen, hide)
	leave := sync.OnceFunc(func() {
		control.leave(input)
		screen.Close()
	})
	defer leave()
	go func() {
		defer leave()
		_, _ = io.Copy(input, viewer) // Either the viewer left or the screen is gone.
	}()
	_, err = io.Copy(viewer, screen)
	return err
}

// Previewed returns a run of the Project whose browser has a screen, now or at
// some time. It returns NotFound or TestRunHasNoPreview.
func (uc TestRunUsecase) Previewed(ctx context.Context, projectID, id string) (TestRun, error) {
	run, err := uc.Find(ctx, projectID, id)
	if err != nil {
		return TestRun{}, err
	}
	if err := run.checkPreviewed(); err != nil {
		return TestRun{}, err
	}
	return run, nil
}

// checkPreviewed returns TestRunHasNoPreview for a run without a screen.
func (r TestRun) checkPreviewed() error {
	if r.Preview == PreviewNone {
		return TestRunHasNoPreview
	}
	return nil
}

// ConnectScreen returns a connection to the screen of a run, which gives full
// control over the browser: see Runner.Display. It waits as long as the preview
// is starting. The connection ends with ctx, and the caller closes it. The
// errors are those of Previewed, ErrPreviewEnded and those of Screens.Connect.
func (uc TestRunUsecase) ConnectScreen(ctx context.Context, projectID, id string) (io.ReadWriteCloser, error) {
	for {
		run, err := uc.Previewed(ctx, projectID, id)
		if err != nil {
			return nil, err
		}
		if run.Preview == PreviewEnded {
			return nil, ErrPreviewEnded
		}
		if run.Preview == PreviewLive {
			screen, err := uc.Worker.Screens.Connect(ctx, id)
			if !errors.Is(err, ErrNoScreen) { // Its worker may just have died.
				return screen, err
			}
		}
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-time.After(previewInterval):
		}
	}
}

// PreviewEnds reports whether the preview of a run is over, for a viewer whose
// connection ended. That can be a moment before the worker says so.
func (uc TestRunUsecase) PreviewEnds(ctx context.Context, projectID, id string) bool {
	ctx, cancel := context.WithTimeout(ctx, previewEndTimeout)
	defer cancel()
	for {
		run, err := uc.Previewed(ctx, projectID, id)
		if errors.Is(err, NotFound) || err == nil && run.Preview == PreviewEnded {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(previewInterval / 5):
		}
	}
}
