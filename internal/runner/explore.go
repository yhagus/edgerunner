package runner

import (
	"context"
	"encoding/json"
	"sync"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

const (
	// maxViewSteps, maxViewTabs and maxViewNotes are more than the browser of
	// an exploratory run reports.
	maxViewSteps = 100
	maxViewTabs  = 50
	maxViewNotes = 100
	// maxSnapshot is the longest snapshot of a page that is passed on.
	maxSnapshot = 1 << 20
)

// explorer hands explorations to the browser of an exploratory run, one after
// the other.
type explorer struct {
	explorations <-chan biz.Exploration

	mu sync.Mutex
	// waiting is the ID whose answer is due, and answered gets it.
	waiting  int
	answered chan protocol.Answer
}

func newExplorer(explorations <-chan biz.Exploration) *explorer {
	return &explorer{explorations: explorations, answered: make(chan protocol.Answer, 1)}
}

// serve implements messenger.
func (e *explorer) serve(ctx context.Context, send func([]byte)) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	var exploring sync.WaitGroup
	exploring.Go(func() { e.explore(ctx, send) })
	return func() {
		cancel()
		exploring.Wait()
	}
}

func (e *explorer) explore(ctx context.Context, send func([]byte)) {
	command := func(c protocol.Command) {
		data, err := json.Marshal(c)
		if err != nil {
			panic(err) // It consists of texts and numbers.
		}
		send(data)
	}
	if _, ok := e.await(ctx); !ok { // The browser starts.
		return
	}
	for id := 1; ; id++ {
		var next biz.Exploration
		var more bool
		select {
		case <-ctx.Done():
			return
		case next, more = <-e.explorations:
		}
		if !more {
			command(protocol.Command{ID: id, Close: true})
			return
		}
		c := protocol.Command{ID: id, Steps: make([]protocol.Step, len(next.Steps))}
		for i, step := range next.Steps {
			c.Steps[i] = protocol.Step{Action: string(step.Action), Ref: step.Ref, URL: step.URL, Text: step.Text, Secret: step.Secret,
				Key: step.Key, Values: step.Values, Tab: step.Tab, Milliseconds: step.Milliseconds}
		}
		e.expect(id)
		command(c)
		answer, ok := e.await(ctx)
		if !ok {
			return
		}
		next.Answer(browserView(answer))
	}
}

func (e *explorer) expect(id int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.waiting = id
}

func (e *explorer) await(ctx context.Context) (protocol.Answer, bool) {
	select {
	case <-ctx.Done():
		return protocol.Answer{}, false
	case answer := <-e.answered:
		return answer, true
	}
}

// handle implements messenger. It ignores what nobody waits for: the runner is
// not trusted to answer once.
func (e *explorer) handle(message []byte) {
	var answer protocol.Answer
	if json.Unmarshal(message, &answer) != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if answer.ID != e.waiting {
		return
	}
	e.waiting = -1
	e.answered <- answer
}

// browserView returns the answer of a runner with its texts bounded and clean.
func browserView(answer protocol.Answer) biz.BrowserView {
	short := func(text string) string {
		text, _ = clean(text, maxEventText)
		return text
	}
	view := biz.BrowserView{URL: short(answer.URL), Title: short(answer.Title), Active: answer.Active}
	view.Snapshot, _ = clean(answer.Snapshot, maxSnapshot)
	for _, step := range answer.Steps[:min(len(answer.Steps), maxViewSteps)] {
		view.Steps = append(view.Steps, biz.BrowserStepResult{Error: short(step.Error), Locator: short(step.Locator)})
	}
	for _, tab := range answer.Tabs[:min(len(answer.Tabs), maxViewTabs)] {
		view.Tabs = append(view.Tabs, biz.BrowserPage{URL: short(tab.URL), Title: short(tab.Title)})
	}
	for _, note := range answer.Notes[:min(len(answer.Notes), maxViewNotes)] {
		view.Notes = append(view.Notes, short(note))
	}
	return view
}
