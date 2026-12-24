// Package fake runs runners without containers, for tests. Its daemon lives
// in the server's process, speaks the real protocol and does what a script
// says instead of starting Claude Code or Playwright. Everything else is
// real: the arguments, files and environment it gets, the output it sends,
// the Platform MCP tools it calls and the QA Assets it edits.
//
// Tests and the server share a directory. A test may write to it at any time:
//
//	scripts/<name>.json   a Script, see WriteScript
//	signals/<name>        lets a script go on that waits for it, see Signal
//	requests/<n>.json     what a runner was asked to run, see ReadRequests
//	commands/<n>.json     what an agent asked a browser to do, see ReadCommands
//	input/<n>.json        what a screen got from a keyboard or pointer, see ReadInput
//
// A Playwright run in a mode with a screen shows a small one, which Script
// steps paint. The live preview works with it as with a real browser. So does
// an Interactive Takeover: each step counts as an action, so the script pauses
// before the next one, and at its end. A WaitFor or Hang that has begun is an
// action under way, during which the automation is still "pausing".
//
// Requests contain credentials in clear text, so that tests can look for
// them. The configuration refuses this package outside APP_ENV=test.
package fake

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"edgerunner/internal/runner/protocol"
)

// Folders of the shared directory.
const (
	scriptsDir  = "scripts"
	signalsDir  = "signals"
	requestsDir = "requests"
	commandsDir = "commands"
	inputDir    = "input"
)

// Script says what one turn or Playwright run does.
type Script struct {
	// Match selects the runs that follow the script: a turn whose prompt, or a
	// Playwright run whose arguments, joined by spaces and without the
	// backslashes that escape file names, contain it. Among the scripts of the
	// right kind, the first by file name wins. Without one a turn repeats its
	// prompt, and a Playwright run passes one test.
	Match string `json:"match,omitempty"`
	// Turn makes this a script for turns, and Playwright one for runs.
	Turn       []Step `json:"turn,omitempty"`
	Playwright []Step `json:"playwright,omitempty"`
	// AuthState is what the browser of a live run has in its cookies and storage,
	// as storageState of Playwright returns it. Without one it is
	// DefaultAuthState, and with null no page is open.
	AuthState json.RawMessage `json:"authState,omitempty"`
	// SessionUnknown makes it impossible to read the session that a person left
	// in the browser of a live run.
	SessionUnknown bool `json:"sessionUnknown,omitempty"`
}

// DefaultAuthState has one cookie and one entry in the local storage.
const DefaultAuthState = `{"cookies":[{"name":"session","value":"fake-session-cookie","domain":"dev.acme.test","path":"/",` +
	`"expires":-1,"httpOnly":true,"secure":true,"sameSite":"Lax"}],` +
	`"origins":[{"origin":"https://dev.acme.test","localStorage":[{"name":"token","value":"fake-session-storage"}]}]}`

// Step is one thing a script does. Exactly one field is set.
type Step struct {
	// Text is a piece of the agent's answer.
	Text string `json:"text,omitempty"`
	// Tool calls a tool.
	Tool *Tool `json:"tool,omitempty"`
	// Write creates or replaces a file. A turn writes QA Assets, and a
	// Playwright run Test Artifacts.
	Write *File `json:"write,omitempty"`
	// Delete removes a QA Asset or Test Artifact.
	Delete string `json:"delete,omitempty"`
	// Screen paints on the screen of a live run. The screen appears with the
	// first such step or, in a script without any, at the start, all grey.
	Screen *Screen `json:"screen,omitempty"`
	// Answer waits for the next steps of an agent and answers them with this
	// view. Its ID is filled in, and so are the outcomes of the steps when they
	// are left out. After the script, an exploratory run answers with an empty
	// page until it is closed.
	Answer *protocol.Answer `json:"answer,omitempty"`
	// Progress is an event of the Playwright reporter.
	Progress *protocol.Progress `json:"progress,omitempty"`
	// Stdout and Stderr are raw output. A line feed is added.
	Stdout string `json:"stdout,omitempty"`
	Stderr string `json:"stderr,omitempty"`
	// WaitFor waits for a signal with this name.
	WaitFor string `json:"waitFor,omitempty"`
	// Hang does nothing until the run is cancelled or, for HangForever, until
	// the runner is destroyed.
	Hang string `json:"hang,omitempty"`
	// Crash ends the runner, as when its container is killed. Output of the
	// steps before it may get lost; wait for a signal in between if it matters.
	Crash bool `json:"crash,omitempty"`
	// Result ends a turn with this instead of success. Fields that are left
	// out keep the values of a success.
	Result map[string]any `json:"result,omitempty"`
	// Exit ends the program with this code and, in a turn, without a result.
	Exit int `json:"exit,omitempty"`
}

// Values of Step.Hang.
const (
	HangUntilCancelled = "until_cancelled"
	HangForever        = "forever"
)

// Tool is a call of a tool by the agent.
type Tool struct {
	Name  string         `json:"name"`
	Input map[string]any `json:"input,omitempty"`
	// Output is the result of a built-in tool of Claude Code, such as Read.
	// Without one, Name is a tool of the Platform MCP server, which the
	// control plane really runs.
	Output *string `json:"output,omitempty"`
}

// File is a file to write.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// The size of a fake screen in pixels.
const (
	ScreenWidth  = 640
	ScreenHeight = 360
)

// Screen is a rectangle to paint.
type Screen struct {
	// Color is "#rrggbb".
	Color string `json:"color"`
	// The rectangle, from the top left corner. Without a size, it is the whole
	// screen.
	X      int `json:"x,omitempty"`
	Y      int `json:"y,omitempty"`
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// Input is an event of a keyboard or pointer that reached a screen. That of a
// viewer who only watches never does.
type Input struct {
	RunnerID string `json:"runnerId"`
	// Key is the X11 keysym of a key event and 0 for the pointer.
	Key uint32 `json:"key,omitempty"`
	// Down tells pressing a key from letting go of it.
	Down bool `json:"down,omitempty"`
	// X, Y and Buttons, a bit mask, are those of the pointer.
	X       int `json:"x,omitempty"`
	Y       int `json:"y,omitempty"`
	Buttons int `json:"buttons,omitempty"`
}

// ReadInput returns what reached the screens so far, oldest first.
func ReadInput(dir string) ([]Input, error) {
	return readAll[Input](filepath.Join(dir, inputDir))
}

// ReadCommands returns what the browsers of exploratory runs were asked to do,
// oldest first, also what they have not begun.
func ReadCommands(dir string) ([]protocol.Command, error) {
	return readAll[protocol.Command](filepath.Join(dir, commandsDir))
}

// Request is what a runner was asked to run.
type Request struct {
	RunnerID string            `json:"runnerId"`
	Labels   map[string]string `json:"labels"`
	// Mounts lists targets in the container with their source.
	Mounts  []Mount           `json:"mounts"`
	Program string            `json:"program"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	Stdin   string            `json:"stdin"`
	// Files holds the content of each file by its path below /run/runner.
	Files map[string]string `json:"files"`
}

// Mount is a directory that a runner sees.
type Mount struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly"`
}

// Programs of a Request.
const (
	ProgramClaude     = "claude"
	ProgramPlaywright = "playwright"
)

// WriteScript stores s in the shared directory for the runs that start from
// now on.
func WriteScript(dir, name string, s Script) error {
	return writeJSON(filepath.Join(dir, scriptsDir), name, s)
}

// Signal lets the scripts go on that wait for name, now or later.
func Signal(dir, name string) error {
	return writeJSON(filepath.Join(dir, signalsDir), name, nil)
}

// ReadRequests returns what was requested so far, oldest first.
func ReadRequests(dir string) ([]Request, error) {
	return readAll[Request](filepath.Join(dir, requestsDir))
}

// findScript returns the script for a run.
func findScript(dir, program, text string) (Script, error) {
	scripts, err := readAll[Script](filepath.Join(dir, scriptsDir))
	if err != nil {
		return Script{}, err
	}
	for _, s := range scripts {
		steps := s.Turn
		if program == ProgramPlaywright {
			steps = s.Playwright
		}
		if steps != nil && strings.Contains(text, s.Match) {
			return s, nil
		}
	}
	passed := protocol.Progress{ID: "1", Title: "passes", File: "tests/api/fake.spec.ts", Line: 1}
	ended := passed
	passed.Kind, ended.Kind, ended.Status, ended.Final = protocol.ProgressTest, protocol.ProgressTestEnd, "passed", true
	return Script{
		Turn:       []Step{{Text: "You said: " + text}},
		Playwright: []Step{{Progress: &protocol.Progress{Kind: protocol.ProgressBegin, Total: 1}}, {Progress: &passed}, {Progress: &ended}},
	}, nil
}

// writeJSON writes a file in one step, so that readers never see half of it.
func writeJSON(dir, name string, value any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name+".json")
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// readAll reads the JSON files in dir by name. A missing directory has none.
func readAll[T any](dir string) ([]T, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	out := make([]T, len(paths))
	for i, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &out[i]); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return out, nil
}

func signalled(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, signalsDir, name+".json"))
	return !errors.Is(err, fs.ErrNotExist)
}
