package biz

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"edgerunner/internal/redact"
	"edgerunner/internal/rfb"
)

// accessInterval is how soon a user who may no longer have control loses it.
const accessInterval = 2 * time.Second

// expiryMargin is how much later than Redis the worker ends a takeover by its
// own clock, which only counts while Redis is away.
const expiryMargin = time.Second

// learnTimeout bounds reading the sessions of a browser after a takeover.
const learnTimeout = 10 * time.Second

// eventTakeover tells the viewers of a run who has control of its browser.
const eventTakeover = "takeover"

// Automation says what Playwright does while somebody may have control.
type Automation string

// The states of the automation.
const (
	// AutomationNone means that there is no browser to control.
	AutomationNone    Automation = "none"
	AutomationRunning Automation = "running"
	// AutomationPausing means that an action is under way that began before the
	// takeover. The holder has control all the same: it may wait for them.
	AutomationPausing Automation = "pausing"
	AutomationPaused  Automation = "paused"
)

// Automation returns what Playwright does in the browser of run.
func (t Takeover) Automation(run TestRun) Automation {
	switch {
	case t.Closed || run.Status != TestRunRunning || run.Preview != PreviewLive:
		return AutomationNone
	case t.Holder == nil:
		return AutomationRunning
	case t.Paused:
		return AutomationPaused
	default:
		return AutomationPausing
	}
}

type takeoverEvent struct {
	Holder     *takeoverHolderEvent `json:"holder"`
	Automation Automation           `json:"automation"`
	// Ended is how the latest takeover ended, or nil.
	Ended *takeoverEndEvent `json:"ended"`
}

type takeoverHolderEvent struct {
	User      UserRef   `json:"user"`
	ClaimedAt time.Time `json:"claimedAt"`
}

type takeoverEndEvent struct {
	Reason TakeoverEndReason `json:"reason"`
	User   UserRef           `json:"user"`
}

func newTakeoverEvent(t Takeover, automation Automation) takeoverEvent {
	event := takeoverEvent{Automation: automation}
	if h := t.Holder; h != nil {
		event.Holder = &takeoverHolderEvent{User: h.User, ClaimedAt: h.ClaimedAt}
	}
	if t.Ended != nil {
		event.Ended = &takeoverEndEvent{Reason: t.Ended.Reason, User: t.Ended.User}
	}
	return event
}

// same reports whether two events tell the same.
func (e takeoverEvent) same(other takeoverEvent) bool {
	return e.Automation == other.Automation && equalValues(e.Holder, other.Holder) && equalValues(e.Ended, other.Ended)
}

func equalValues[T comparable](a, b *T) bool { return a == b || a != nil && b != nil && *a == *b }

// AccessChecker tells what a user may still do, as AuthUsecase does.
type AccessChecker interface {
	CurrentProfile(ctx context.Context, id Identity, projectID string) (Profile, error)
}

// browserControl decides whether people or the automation use the browser of
// one run, in the process that has it. The keyboards and pointers of all
// viewers pass here. The API lets through only what the holder sends; this
// makes sure that nothing arrives after the automation went on.
type browserControl struct {
	mu sync.Mutex
	// holder is the ID of the takeover, or empty.
	holder string
	// takeovers counts them.
	takeovers int
	// settling is set after somebody lost control, until the platform knows what
	// they typed and what their session is: see settle.
	settling bool
	// sessionUnknown is set for good once the session that somebody left in the
	// browser could not be read.
	sessionUnknown bool
	// exploring is set while an agent uses the browser.
	exploring bool
	// changed is closed and replaced when any of these changes.
	changed chan struct{}
	inputs  map[*viewerInput]bool
}

func newBrowserControl() *browserControl {
	return &browserControl{changed: make(chan struct{}), inputs: map[*viewerInput]bool{}}
}

// update applies change and tells everybody who waits.
func (c *browserControl) update(change func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change()
	close(c.changed)
	c.changed = make(chan struct{})
}

func (c *browserControl) held() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.holder != ""
}

// count returns how often somebody had control.
func (c *browserControl) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.takeovers
}

// forgot returns whether what the run leaves may have a session that nobody
// could hide.
func (c *browserControl) forgot() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessionUnknown
}

// give passes control to the takeover with the ID, or to nobody. It lets go of
// what the last holder still pressed. The agent waits until settle.
func (c *browserControl) give(holder string) {
	var inputs []*viewerInput
	c.update(func() {
		c.settling = c.settling || c.holder != ""
		c.holder = holder
		if holder != "" {
			c.takeovers++
		}
		for input := range c.inputs {
			inputs = append(inputs, input)
		}
	})
	for _, input := range inputs {
		input.letGo()
	}
}

// settle says that everything is hidden that the last holder left behind.
func (c *browserControl) settle() { c.update(func() { c.settling = false }) }

// explore waits until nobody has control, and what the last holder left behind
// is hidden. It notes that an agent uses the browser until done. It also
// returns the count, for the agent to know that people changed the page. A
// takeover in between does not wait for the agent.
func (c *browserControl) explore(ctx context.Context) (takeovers int, done func(), err error) {
	for {
		c.mu.Lock()
		if c.holder == "" && !c.settling {
			c.exploring = true
			defer c.mu.Unlock()
			return c.takeovers, func() { c.update(func() { c.exploring = false }) }, nil
		}
		changed := c.changed
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return 0, nil, ctx.Err()
		case <-changed:
		}
	}
}

// look returns whether an agent uses the browser, and whether a person does,
// with a channel that is closed when that may have changed.
func (c *browserControl) look() (exploring, held bool, changed <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.exploring, c.holder != "" || c.settling, c.changed
}

// viewerInput passes on what one viewer sends to a screen, and lets go of what
// is pressed when control ends. A key that stays down would reach the
// automation. What the viewer types is a secret.
type viewerInput struct {
	mu     sync.Mutex
	filter rfb.Filter
	screen io.Writer
	hide   *redact.Redactor
	// left is set when nothing may follow.
	left bool
}

// connect returns the way of a viewer to screen. The caller calls leave.
func (c *browserControl) connect(screen io.Writer, hide *redact.Redactor) *viewerInput {
	input := &viewerInput{screen: screen, hide: hide}
	input.filter.Control, input.filter.RecordTyping = c.held, true
	c.mu.Lock()
	defer c.mu.Unlock()
	c.inputs[input] = true
	return input
}

// leave ends the input of a viewer.
func (c *browserControl) leave(input *viewerInput) {
	input.leave() // First, for give to wait until what they typed is hidden.
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.inputs, input)
}

// learn hides texts that the viewer typed. A single character is none: hiding
// it would leave nothing of a page for the agent to read.
func (v *viewerInput) learn(texts []string) {
	if len(texts) == 0 { // As for nearly every event of a pointer.
		return
	}
	v.hide.Extend(slices.DeleteFunc(texts, func(text string) bool { return utf8.RuneCountInString(text) < 2 })...)
}

func (v *viewerInput) leave() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.left = true
	v.learn(v.filter.Typed())
}

func (v *viewerInput) Write(data []byte) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.left {
		return 0, io.ErrClosedPipe
	}
	passed, err := v.filter.Pass(data)
	v.learn(v.filter.Completed()) // Before the page can do anything with it.
	if len(passed) > 0 {
		if _, err := v.screen.Write(passed); err != nil {
			return 0, err
		}
	}
	return len(data), err
}

func (v *viewerInput) letGo() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.left {
		return
	}
	if release := v.filter.Release(); len(release) > 0 {
		_, _ = v.screen.Write(release) // Otherwise the screen is gone.
	}
	v.learn(v.filter.Typed())
}

// steering pauses the automation of one live run while somebody has control,
// and tells the viewers.
type steering struct {
	worker  TestRunWorker
	run     TestRun
	runner  Runner
	control *browserControl
	// controlled is that of the execution.
	controlled func(takeoverEvent)
	hide       *redact.Redactor
	logger     *slog.Logger

	// takeover is the latest state, and holder the ID that has control here.
	takeover Takeover
	holder   string
	// pausing is the pause of the automation, or nil.
	pausing *pause
	// explored is closed when an agent begins or ends to use the browser.
	explored <-chan struct{}
	// published is the last event. The zero value tells nothing.
	published takeoverEvent
}

// pause is one call of Runner.Pause.
type pause struct {
	cancel context.CancelFunc
	ended  chan struct{}
	// states says when the automation came to a halt or went on.
	states chan bool
	// halted is the latest of them.
	halted bool
	// since is when the automation came to a halt, or zero.
	since time.Time
}

// steer lets people take over the browser of a live run until work ends or
// the returned function is called. Then nobody has control any more.
func (w TestRunWorker) steer(ctx, work context.Context, run TestRun, runner Runner, how execution, hide *redact.Redactor) (stop func()) {
	s := &steering{worker: w, run: run, runner: runner, control: how.control, controlled: how.controlled, hide: hide, logger: w.Logger.With("test_run_id", run.ID)}
	work, cancel := context.WithCancel(work)
	var steering sync.WaitGroup
	states := make(chan Takeover)
	steering.Go(func() {
		w.Takeovers.Follow(work, run.ID, func(t Takeover) {
			select {
			case states <- t:
			case <-work.Done():
			}
		})
	})
	steering.Go(func() {
		w.AuthStateRequests.Serve(work, run.ID, func(ctx context.Context, request AuthStateRequest) AuthStateAnswer {
			return w.captureAuthState(ctx, run, runner, hide, request)
		})
	})
	steering.Go(func() { s.follow(context.WithoutCancel(ctx), work, states) })
	return func() {
		cancel()
		steering.Wait()
		if how.control.count() > 0 { // The session may have changed since then.
			s.learnSessions(context.WithoutCancel(ctx))
		}
	}
}

// learnSessions hides the sessions of the browser: a person may have signed in,
// and Playwright records every cookie. Nothing of them is stored. When they are
// not all known, neither are the files of the run that may have them.
func (s *steering) learnSessions(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, learnTimeout)
	defer cancel()
	states, err := s.runner.Sessions(ctx)
	for _, state := range states {
		session, invalid := parseBrowserSession(state)
		if invalid != nil {
			err = errors.Join(err, invalid)
			continue
		}
		s.hide.ExtendTokens(session.secrets()...)
	}
	if err != nil {
		s.logger.WarnContext(ctx, "sessions of a controlled browser not known", "error", s.hide.String(err.Error()))
		s.control.update(func() { s.control.sessionUnknown = true })
	}
}

// follow reacts to everything that happens, until work ends. ctx is for what
// must be done after that.
func (s *steering) follow(ctx, work context.Context, states <-chan Takeover) {
	check := time.NewTicker(accessInterval)
	defer check.Stop()
	expiry := time.NewTimer(0)
	defer expiry.Stop()
	for {
		var halts chan bool
		if s.pausing != nil {
			halts = s.pausing.states
		}
		select {
		case <-work.Done():
			s.finish(ctx)
			return
		case s.takeover = <-states:
			expiry.Reset(time.Until(s.takeover.ExpiresAt.Add(expiryMargin)))
		case <-expiry.C:
			if s.takeover.Holder == nil {
				continue
			}
			s.takeover = Takeover{Ended: &TakeoverEnd{Reason: TakeoverExpired, User: s.takeover.Holder.User}}
		case halted := <-halts:
			s.pausing.halted = halted
		case <-s.explored:
		case <-check.C:
			s.checkAccess(ctx)
			continue
		}
		s.apply(ctx)
	}
}

// apply does what the state asks for. When control ends, it takes effect in
// this order: no more input arrives, what is pressed is let go of, what the
// person left behind is hidden, and only then the automation goes on.
func (s *steering) apply(ctx context.Context) {
	holder := ""
	if s.takeover.Holder != nil {
		holder = s.takeover.Holder.ID
	}
	switched := holder != s.holder
	if switched {
		s.pass(ctx, holder)
	}
	switch {
	case holder != "" && s.pausing == nil:
		s.pause(ctx)
	case holder == "" && s.pausing != nil:
		s.resume(ctx)
	}
	automation := AutomationRunning
	var exploring bool
	exploring, _, s.explored = s.control.look()
	if s.pausing != nil {
		automation = AutomationPausing
		// Between the calls of an agent, an exploration does nothing by itself.
		stands := s.pausing.halted || s.run.Selection.Mode == PlaywrightExploratory && !exploring
		if stands {
			automation = AutomationPaused
		}
		if stands == s.pausing.since.IsZero() {
			s.account(ctx)
			if stands {
				s.pausing.since = time.Now()
			}
			switched = true
		}
		if switched {
			if err := s.worker.Takeovers.SetPaused(ctx, s.run.ID, holder, stands); err != nil {
				s.logger.WarnContext(ctx, "pause of a test run not recorded", "error", err) // The event tells it.
			}
		}
	}
	s.publish(ctx, automation)
}

// pass gives control to the takeover with the ID, or to nobody.
func (s *steering) pass(ctx context.Context, holder string) {
	last := s.holder
	s.holder = holder
	s.control.give(holder)
	if last != "" {
		s.learnSessions(ctx)
	}
	s.control.settle()
}

func (s *steering) publish(ctx context.Context, automation Automation) {
	event := newTakeoverEvent(s.takeover, automation)
	if s.published == (takeoverEvent{}) && event.Holder == nil && automation != AutomationNone || event.same(s.published) {
		return
	}
	s.published = event
	if err := s.worker.Events.Publish(ctx, testRunKey(s.run.ID), eventTakeover, event); err != nil {
		s.logger.WarnContext(ctx, "progress of a test run not published", "error", err)
	}
	if s.controlled != nil {
		s.controlled(event)
	}
}

func (s *steering) pause(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	p := &pause{cancel: cancel, ended: make(chan struct{}), states: make(chan bool)}
	s.pausing = p
	go func() { // resume waits for it.
		defer close(p.ended)
		err := s.runner.Pause(ctx, func(halted bool) {
			select {
			case p.states <- halted:
			case <-ctx.Done():
			}
		})
		if err != nil {
			s.logger.WarnContext(ctx, "test run not paused", "error", err)
		}
	}()
}

// resume lets the automation go on.
func (s *steering) resume(ctx context.Context) {
	s.account(ctx)
	s.pausing.cancel()
	<-s.pausing.ended
	s.pausing = nil
}

// account adds the time for which the automation stood still to the run.
func (s *steering) account(ctx context.Context) {
	if s.pausing.since.IsZero() {
		return
	}
	stood := time.Since(s.pausing.since)
	s.pausing.since = time.Time{}
	err := retry(ctx, func(ctx context.Context) error { return s.worker.Repo.AddTestRunPause(ctx, s.run.ID, stood) })
	if err != nil {
		s.logger.WarnContext(ctx, "pause of a test run not recorded", "error", err)
	}
}

// checkAccess ends the control of a user who may not have it any more.
func (s *steering) checkAccess(ctx context.Context) {
	h := s.takeover.Holder
	if h == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, accessInterval)
	defer cancel()
	user, err := s.worker.Access.CurrentProfile(ctx, Identity{SessionID: h.SessionID, Profile: Profile{User: User{ID: h.User.ID}}}, s.run.ProjectID)
	if err == nil {
		err = s.run.CheckControl(user, PermissionTakeover)
	}
	if !errors.Is(err, Unauthenticated) && !errors.Is(err, Forbidden) {
		return // Including when nobody can tell.
	}
	if err := s.worker.Takeovers.End(ctx, s.run.ID, h.ID, TakeoverAccessLost); err != nil {
		s.logger.WarnContext(ctx, "control of a browser not ended", "error", err) // Next time.
	}
}

// finish ends the takeover with the run.
func (s *steering) finish(ctx context.Context) {
	last := s.takeover.Holder
	s.takeover = Takeover{Ended: s.takeover.Ended}
	if last != nil {
		s.takeover.Ended = &TakeoverEnd{Reason: TakeoverRunEnded, User: last.User}
	}
	s.pass(ctx, "")
	if s.pausing != nil {
		s.resume(ctx)
	}
	if err := s.worker.Takeovers.Close(ctx, s.run.ID); err != nil {
		s.logger.WarnContext(ctx, "control of a browser not ended", "error", err) // It expires.
	}
	if last != nil {
		// Something else may have ended it a moment ago, such as a revocation.
		if current, err := s.worker.Takeovers.Current(ctx, s.run.ID); err == nil && current.Ended != nil {
			s.takeover.Ended = current.Ended
		}
		s.publish(ctx, AutomationNone)
	}
}
