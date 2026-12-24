package biz

// Exploration is what an agent wants a browser to do next.
type Exploration struct {
	Steps []BrowserStep
	// Answer gets the outcome. It is not called when the run ends first.
	Answer func(BrowserView)
}

// BrowserStep is one action in a browser. Which of the other fields count
// depends on Action.
type BrowserStep struct {
	Action BrowserAction
	// Ref names an element in the latest BrowserView.
	Ref string
	URL string
	// Text is what to type, or to wait for.
	Text string
	// Secret is the name of an Environment Secret to type instead of Text.
	Secret string
	Key    string
	Values []string
	// Tab counts the tabs of a BrowserView from 0.
	Tab          int
	Milliseconds int
}

// BrowserAction is the kind of a BrowserStep.
type BrowserAction string

// The actions.
const (
	BrowserOpen       BrowserAction = "open"
	BrowserBack       BrowserAction = "back"
	BrowserClick      BrowserAction = "click"
	BrowserHover      BrowserAction = "hover"
	BrowserFill       BrowserAction = "fill"
	BrowserPress      BrowserAction = "press"
	BrowserSelect     BrowserAction = "select"
	BrowserCheck      BrowserAction = "check"
	BrowserUncheck    BrowserAction = "uncheck"
	BrowserWait       BrowserAction = "wait"
	BrowserSwitchTab  BrowserAction = "tab"
	BrowserScreenshot BrowserAction = "screenshot"
)

// BrowserView is what a browser shows after an Exploration. The product under
// test wrote most of it, so it is untrusted, and it may repeat Environment
// Secrets.
type BrowserView struct {
	// Steps are the outcomes in order. There are fewer than steps asked for
	// when one failed: those after it did not happen.
	Steps      []BrowserStepResult
	URL, Title string
	// Tabs are the open pages, and Active is the index of the one shown.
	Tabs   []BrowserPage
	Active int
	// Snapshot is Playwright's accessibility tree of the page, with a ref for
	// each element.
	Snapshot string
	// Notes are errors and dialogs since the previous view.
	Notes []string
}

// BrowserStepResult is the outcome of a step.
type BrowserStepResult struct {
	// Error is empty for a step that worked.
	Error string
	// Locator is Playwright code that finds the element of the step again.
	Locator string
}

// BrowserPage is an open page.
type BrowserPage struct{ URL, Title string }
