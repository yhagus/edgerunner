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
	// Used says whether a person had control at any time in the run. From then
	// on the process reports a Session of each browser context before it closes
	// and before the automation goes on.
	Used bool `json:"used"`
	// Capture asks for a TakeoverReport with this number and the state, unless
	// it is 0.
	Capture int `json:"capture,omitempty"`
	// All asks for a Session of every open browser context before that report,
	// which then has no state.
	All bool `json:"all,omitempty"`
	// Limit is the largest state to send. It is in every order.
	Limit int `json:"limit"`
}

// TakeoverReport is what a process with a browser sends: after each change
// whether the automation stands still, the answer to a Capture, or a Session.
type TakeoverReport struct {
	// Paused, Open and Missing count in every report.
	Paused  bool `json:"paused"`
	Capture int  `json:"capture,omitempty"`
	// State is that of the browser context opened last, and absent when none is
	// open.
	State json.RawMessage `json:"state,omitempty"`
	// Session is the state of one browser context, for the control plane to hide:
	// see TakeSessionsResponse.
	Session json.RawMessage `json:"session,omitempty"`
	// Open says that a browser context is open that a person may have signed in
	// to. A process that ends like that never reported its last session.
	Open bool `json:"open,omitempty"`
	// Missing says that the session of a browser context could not be read. It
	// stays set.
	Missing bool `json:"missing,omitempty"`
	// Error says why there is no state: CaptureTooLarge, or a text.
	Error string `json:"error,omitempty"`
}

// CaptureTooLarge is the Error of a state over the Limit.
const CaptureTooLarge = "too_large"
