package biz

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"edgerunner/internal/redact"
)

// agentLogName is the name under which an agentLog is stored.
const agentLogName = "agent-transcript.txt"

// maxAgentLog is how much of it is stored.
const maxAgentLog = 10 << 20

// agentLog is the readable transcript of an exploratory run: what the agent
// asked its browser to do, and what it got to see.
type agentLog struct {
	mu    sync.Mutex
	calls int
	out   strings.Builder
	cut   bool
}

// add notes one call of the agent. answer is what the agent read.
func (l *agentLog) add(steps []exploreStep, answer string, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cut {
		return
	}
	l.calls++
	var b strings.Builder
	fmt.Fprintf(&b, "=== Call %d, %s ===\n", l.calls, time.Now().UTC().Format(time.RFC3339))
	b.WriteString("The agent asked for:\n")
	if len(steps) == 0 {
		b.WriteString("- a look at the page\n")
	}
	for i, step := range steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, step)
	}
	if err != nil {
		answer = "The call failed: " + err.Error()
	}
	fmt.Fprintf(&b, "\nThe agent saw:\n%s\n\n", strings.TrimSpace(answer))
	if l.out.Len()+b.Len() > maxAgentLog {
		l.cut = true
		l.out.WriteString("The transcript is longer than what is stored. The rest is missing.\n")
		return
	}
	l.out.WriteString(b.String())
}

// text returns the transcript without the secrets, or nothing for a run
// without an agent.
func (l *agentLog) text(hide *redact.Redactor) string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return hide.String(l.out.String())
}

// String describes a step for people.
func (s exploreStep) String() string {
	b := strings.Builder{}
	b.WriteString(string(s.Action))
	if s.Ref != "" {
		b.WriteString(" " + s.Ref)
	}
	if s.URL != "" {
		b.WriteString(" " + s.URL)
	}
	if s.Text != nil {
		fmt.Fprintf(&b, " with %q", *s.Text)
	}
	if s.Secret != "" {
		b.WriteString(" with the Environment Secret " + s.Secret)
	}
	if s.Key != "" {
		b.WriteString(" " + s.Key)
	}
	if len(s.Values) > 0 {
		fmt.Fprintf(&b, " %q", s.Values)
	}
	if s.Action == BrowserSwitchTab {
		fmt.Fprintf(&b, " %d", s.Tab)
	}
	if s.Milliseconds > 0 {
		fmt.Fprintf(&b, " for up to %d ms", s.Milliseconds)
	}
	return b.String()
}
