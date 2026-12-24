package protocol

// An exploratory run is a Playwright test in the image that does what it is
// told: see runner/playwright/explore/session.spec.ts. The control plane and
// the test exchange these as JSON in tool messages.

// Command is what the browser of an exploratory run does next. The control
// plane sends one at a time, the first after the Answer with the ID 0, which
// says that the browser is ready.
type Command struct {
	// ID counts from 1.
	ID    int    `json:"id"`
	Steps []Step `json:"steps,omitempty"`
	// Close ends the run. It has no answer.
	Close bool `json:"close,omitempty"`
}

// Step is a biz.BrowserStep.
type Step struct {
	Action       string   `json:"action"`
	Ref          string   `json:"ref,omitempty"`
	URL          string   `json:"url,omitempty"`
	Text         string   `json:"text,omitempty"`
	Secret       string   `json:"secret,omitempty"`
	Key          string   `json:"key,omitempty"`
	Values       []string `json:"values,omitempty"`
	Tab          int      `json:"tab,omitempty"`
	Milliseconds int      `json:"milliseconds,omitempty"`
}

// Answer is a biz.BrowserView after the Command with the same ID.
type Answer struct {
	ID       int          `json:"id"`
	Steps    []StepResult `json:"steps"`
	URL      string       `json:"url"`
	Title    string       `json:"title"`
	Tabs     []Tab        `json:"tabs"`
	Active   int          `json:"active"`
	Snapshot string       `json:"snapshot"`
	Notes    []string     `json:"notes"`
}

// StepResult is the outcome of a Step.
type StepResult struct {
	Error   string `json:"error,omitempty"`
	Locator string `json:"locator,omitempty"`
}

// Tab is an open page.
type Tab struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}
