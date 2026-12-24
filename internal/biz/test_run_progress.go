package biz

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"edgerunner/internal/redact"
)

const (
	// progressInterval is how often progress is stored and published.
	progressInterval = 250 * time.Millisecond
	// aliveInterval is how often a quiet run checks that it still exists.
	aliveInterval = 2 * time.Second
	// maxTestResults is how many tests of one run are stored.
	maxTestResults = 5000
	// maxRunLog is how much output of one run is stored.
	maxRunLog = 10 << 20
	// maxLiveLog is how much output is published at once. The rest is only in
	// the stored log.
	maxLiveLog  = 64 << 10
	maxLiveLine = 4 << 10
	// maxTestError and maxTestTitle bound the texts of a test.
	maxTestError = 16 << 10
	maxTestTitle = 1000
	// possiblyCut is the length from which the end of a text from a runner may
	// be missing, and with it the end of a secret.
	possiblyCut = 15 << 10
)

// Types of the live events of a Test Run. api/project/v1/test_run.proto
// describes their data.
const (
	eventRunWaiting      = "waiting_for_runner"
	eventRunStarted      = "run_started"
	eventTestsFound      = "tests_found"
	eventTestStarted     = "test_started"
	eventTestFinished    = "test_finished"
	eventLog             = "log"
	eventArtifactsSaving = "artifacts_saving"
	eventRunFinished     = "run_finished"
)

type runWaitingEvent struct {
	Since time.Time `json:"since"`
}

type runStartedEvent struct {
	StartedAt time.Time `json:"startedAt"`
}

type testsFoundEvent struct {
	Total int `json:"total"`
}

type testEvent struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	Attempt int    `json:"attempt"`
}

type testFinishedEvent struct {
	testEvent
	Status     TestStatus `json:"status"`
	Final      bool       `json:"final"`
	DurationMS int64      `json:"durationMs"`
	Error      string     `json:"error"`
	Counts     TestCounts `json:"counts"`
}

type logEvent struct {
	Lines []logLine `json:"lines"`
	// Skipped counts the lines that were left out after Lines.
	Skipped int `json:"skipped"`

	bytes int
}

type logLine struct {
	Text   string `json:"text"`
	Stderr bool   `json:"stderr"`
}

type runFinishedEvent struct {
	Status     TestRunStatus `json:"status"`
	Failure    *failureEvent `json:"failure"`
	Counts     TestCounts    `json:"counts"`
	DurationMS int64         `json:"durationMs"`
	FinishedAt time.Time     `json:"finishedAt"`
}

type failureEvent struct {
	Code    TestRunFailureCode `json:"code"`
	Message string             `json:"message"`
	Detail  string             `json:"detail"`
}

func finishedEvent(run TestRun) runFinishedEvent {
	event := runFinishedEvent{Status: run.Status, Counts: run.Counts, DurationMS: run.Duration().Milliseconds()}
	if run.FinishedAt != nil {
		event.FinishedAt = *run.FinishedAt
	}
	if run.Failure.Code != "" {
		event.Failure = &failureEvent{Code: run.Failure.Code, Message: run.Failure.Code.Message(), Detail: run.Failure.Detail}
	}
	return event
}

// liveEvent is an event that waits to be published.
type liveEvent struct {
	kind string
	data any
}

// testRunProgress stores and publishes what happens in a run, without the
// secrets. Its events arrive from one goroutine; another one passes them on
// in batches, so that a chatty test does not wait for Redis.
type testRunProgress struct {
	worker TestRunWorker
	run    TestRun
	hide   *redact.Redactor
	// ctx ends when the results must not be stored any more, and gone is
	// called when the run no longer exists.
	ctx    context.Context
	gone   func()
	logger *slog.Logger

	quit     chan struct{}
	stopOnce sync.Once
	loop     sync.WaitGroup

	mu        sync.Mutex
	counts    TestCounts
	results   map[string]TestResult
	changed   map[string]bool
	truncated bool
	dirty     bool // The counts or results changed since they were stored.
	events    []liveEvent
	log       bytes.Buffer
	logCut    bool
	output    []string // The last lines, for a failure to quote.
}

// startProgress begins to pass on progress until stop.
func (w TestRunWorker) startProgress(ctx context.Context, run TestRun, hide *redact.Redactor, gone func()) *testRunProgress {
	p := &testRunProgress{worker: w, run: run, hide: hide, ctx: ctx, gone: gone, logger: w.Logger.With("test_run_id", run.ID),
		quit: make(chan struct{}), results: map[string]TestResult{}, changed: map[string]bool{},
		events: []liveEvent{{eventRunStarted, runStartedEvent{StartedAt: *run.StartedAt}}}}
	p.loop.Go(p.passOn)
	return p
}

// stop passes on the rest and waits for that. Stopping again does nothing.
func (p *testRunProgress) stop() {
	p.stopOnce.Do(func() {
		close(p.quit)
		p.loop.Wait()
	})
}

// hideAgain hides in all that the run keeps what became known to be secret
// after it had arrived, such as what a person typed during a takeover. Viewers
// have seen the live events by then. Call it after stop.
func (p *testRunProgress) hideAgain(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	log := p.log.String()
	p.log.Reset()
	for line := range strings.Lines(log) {
		p.log.WriteString(p.clean(strings.TrimSuffix(line, "\n")) + "\n")
	}
	for i, line := range p.output {
		p.output[i] = p.clean(line)
	}
	// The end of a text that was cut to its limit can be the start of a secret.
	again := func(text string, limit int) string {
		if len(text) > limit-utf8.UTFMax {
			return p.hide.CutString(text)
		}
		return p.hide.String(text)
	}
	var changed []TestResult
	for id, result := range p.results {
		clean := result
		clean.Title, clean.File, clean.Error = again(result.Title, maxTestTitle), again(result.File, maxTestTitle), again(result.Error, maxTestError)
		if clean != result {
			p.results[id] = clean
			changed = append(changed, clean)
		}
	}
	if len(changed) == 0 {
		return
	}
	// Also when the worker stops: nobody else knows the secrets.
	err := retry(context.WithoutCancel(ctx), func(ctx context.Context) error {
		_, err := p.worker.Repo.SaveTestRunProgress(ctx, p.run.ID, p.counts, p.truncated, changed)
		return err
	})
	if err != nil {
		p.logger.ErrorContext(ctx, "secrets may be left in the results of a test run", "error", err)
	}
}

func (p *testRunProgress) passOn() {
	tick := time.NewTicker(progressInterval)
	defer tick.Stop()
	checked := time.Now()
	for {
		select {
		case <-p.quit:
			p.flush(false)
			return
		case <-p.ctx.Done():
			return
		case now := <-tick.C:
			check := now.Sub(checked) >= aliveInterval
			if check {
				checked = now
			}
			p.flush(check)
		}
	}
}

// flush stores the changes first: a viewer that lost events finds them there.
// With check set, it also stores when nothing changed, to learn whether the
// run still exists.
func (p *testRunProgress) flush(check bool) {
	p.mu.Lock()
	counts, truncated, dirty, events := p.counts, p.truncated, p.dirty, p.events
	changed := make([]TestResult, 0, len(p.changed))
	for id := range p.changed {
		changed = append(changed, p.results[id])
	}
	clear(p.changed)
	p.dirty, p.events = false, nil
	p.mu.Unlock()

	if dirty || check {
		ctx, cancel := context.WithTimeout(p.ctx, testRunRecordTimeout)
		ok, err := p.worker.Repo.SaveTestRunProgress(ctx, p.run.ID, counts, truncated, changed)
		cancel()
		switch {
		case err != nil:
			p.logger.WarnContext(p.ctx, "progress of a test run not stored", "error", err)
			p.mu.Lock()
			for _, result := range changed {
				p.changed[result.ID] = true // Next time.
			}
			p.dirty = true
			p.mu.Unlock()
		case !ok:
			p.gone()
		}
	}
	for _, event := range events {
		if err := p.worker.Events.Publish(p.ctx, testRunKey(p.run.ID), event.kind, event.data); err != nil {
			// Viewers learn of the gap. The rest would only take as long to fail.
			p.logger.WarnContext(p.ctx, "progress of a test run not published", "error", err)
			return
		}
	}
}

// publish queues an event for the viewers.
func (p *testRunProgress) publish(kind string, data any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, liveEvent{kind, data})
}

// clean returns a text from the runner without secrets.
func (p *testRunProgress) clean(text string) string {
	if len(text) >= possiblyCut {
		return p.hide.CutString(text)
	}
	return p.hide.String(text)
}

// text is clean, cut to limit bytes.
func (p *testRunProgress) text(text string, limit int) string { return shorten(p.clean(text), limit) }

// shorten cuts a text to limit bytes, between characters.
func shorten(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

// handle takes an event of the run.
func (p *testRunProgress) handle(event PlaywrightEvent) {
	switch e := event.(type) {
	case TestsFound:
		p.mu.Lock()
		p.counts.Total, p.dirty = e.Total, true
		p.mu.Unlock()
		p.publish(eventTestsFound, testsFoundEvent(e))
	case TestStarted:
		test := p.describe(e.Test)
		p.update(test, func(r *TestResult) { r.Status = TestRunning })
		p.publish(eventTestStarted, test)
	case TestFinished:
		test := p.describe(e.Test)
		message := p.text(e.Error, maxTestError)
		counts := p.update(test, func(r *TestResult) {
			r.Status, r.Duration = e.Status, e.Duration
			if message != "" {
				r.Error = message
			}
		}, e)
		p.publish(eventTestFinished, testFinishedEvent{testEvent: test, Status: e.Status, Final: e.Final,
			DurationMS: e.Duration.Milliseconds(), Error: message, Counts: counts})
	case RunLog:
		p.line(logLine{Text: p.clean(e.Text), Stderr: e.Stderr})
	}
}

func (p *testRunProgress) describe(test PlaywrightTest) testEvent {
	return testEvent{ID: p.text(test.ID, maxTestTitle), Title: p.text(test.Title, maxTestTitle), File: p.text(test.File, maxTestTitle),
		Line: test.Line, Attempt: test.Attempt}
}

// update changes the result of a test and counts the final ones among
// finished. It returns the counts.
func (p *testRunProgress) update(test testEvent, change func(*TestResult), finished ...TestFinished) TestCounts {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dirty = true
	for _, e := range finished {
		if !e.Final {
			continue
		}
		switch e.Status {
		case TestPassed:
			p.counts.Passed++
		case TestFailed:
			p.counts.Failed++
		case TestSkipped:
			p.counts.Skipped++
		case TestFlaky:
			p.counts.Flaky++
		}
	}
	result, known := p.results[test.ID]
	if !known {
		if len(p.results) == maxTestResults {
			p.truncated = true
			return p.counts
		}
		result = TestResult{ID: test.ID, Title: test.Title, File: test.File, Line: test.Line, Position: len(p.results) + 1}
	}
	result.Attempts = max(result.Attempts, test.Attempt+1)
	change(&result)
	p.results[test.ID], p.changed[test.ID] = result, true
	return p.counts
}

// line adds a line of output to the stored log and to the live one.
func (p *testRunProgress) line(line logLine) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.logCut:
	case p.log.Len()+len(line.Text) > maxRunLog:
		p.logCut = true
		p.log.WriteString("The output is longer than what is stored. The rest is missing.\n")
	default:
		p.log.WriteString(line.Text + "\n")
	}
	p.output = append(p.output, line.Text)
	if len(p.output) > 2*outputLines {
		p.output = append([]string(nil), p.output[outputLines:]...)
	}
	last := len(p.events) - 1
	if last < 0 || p.events[last].kind != eventLog {
		p.events = append(p.events, liveEvent{eventLog, &logEvent{}})
		last++
	}
	live := p.events[last].data.(*logEvent)
	line.Text = shorten(line.Text, maxLiveLine)
	if live.Skipped > 0 || live.bytes+len(line.Text) > maxLiveLog {
		live.Skipped++
		return
	}
	live.bytes += len(line.Text) + 1
	live.Lines = append(live.Lines, line)
}

// outputLines is how many lines of output a failure can quote.
const outputLines = 40

// lastOutput returns the end of the output. Call it after stop.
func (p *testRunProgress) lastOutput() string {
	lines := p.output[max(0, len(p.output)-outputLines):]
	text := strings.TrimSpace(strings.Join(lines, "\n"))
	if len(text) <= maxFailureDetail {
		return text
	}
	return strings.ToValidUTF8(text[len(text)-maxFailureDetail:], "")
}
