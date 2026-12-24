package protocol

import "encoding/json"

const (
	// TakeoverSocket is where the daemon tells the processes with a browser
	// what to do.
	TakeoverSocket = "/run/runnerd/takeover.sock"
	// MaxAuthState is the largest state of a login, in bytes of JSON.
	MaxAuthState = 1 << 20
	// AuthStateFile holds the state that the browsers and API requests of a run
	// start with, relative to RunDir.
	AuthStateFile = "auth-state.json"
	// VariableAuthState names that file, in a run that has one.
	VariableAuthState = "RUNNER_AUTH_STATE"
)

// TakeoverOrder is what the daemon sends to a process with a browser. The
// first one comes when the process connects.
type TakeoverOrder struct {
	// Pause says whether the automation has to stop before its next action. It
	// counts in every order.
	Pause bool `json:"pause"`
	// Capture asks for a TakeoverReport with this number and the state, unless
	// it is 0.
	Capture int `json:"capture,omitempty"`
	// Limit is the largest state to send.
	Limit int `json:"limit,omitempty"`
}

// TakeoverReport is what a process with a browser sends: after each change
// whether the automation stands still, or the answer to a Capture.
type TakeoverReport struct {
	Paused  bool `json:"paused"`
	Capture int  `json:"capture,omitempty"`
	// State is that of the browser context opened last, and absent when none is
	// open.
	State json.RawMessage `json:"state,omitempty"`
	// Error says why there is no state: CaptureTooLarge, or a text.
	Error string `json:"error,omitempty"`
}

// CaptureTooLarge is the Error of a state over the Limit.
const CaptureTooLarge = "too_large"
