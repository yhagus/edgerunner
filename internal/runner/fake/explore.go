package fake

import (
	"encoding/json"
	"errors"
	"path/filepath"

	"edgerunner/internal/runner/protocol"
)

// errClosed ends an exploratory run that was told to close.
var errClosed = errors.New("closed")

// explore plays the browser of an exploratory run. It goes on after the script
// until the control plane closes it.
func (p *process) explore(script []Step) (int, error) {
	if err := p.reply(protocol.Answer{}); err != nil { // The browser is ready.
		return 0, err
	}
	code, err := p.playwright(script)
	for err == nil && code == 0 && !p.closed {
		code, err = p.playwright([]Step{{Answer: &protocol.Answer{URL: "about:blank"}}})
	}
	return code, err
}

// answerNext waits for the next command and answers it.
func (p *process) answerNext(answer protocol.Answer) error {
	var message []byte
	select {
	case message = <-p.answers:
	case <-p.interrupted:
		return errInterrupted
	case <-p.stream.Context().Done():
		return p.stream.Context().Err()
	}
	var command protocol.Command
	if err := json.Unmarshal(message, &command); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(p.launcher.Dir, commandsDir), p.launcher.nextName(), command); err != nil {
		return err
	}
	if command.Close {
		p.closed = true
		return errClosed
	}
	answer.ID = command.ID
	if answer.Steps == nil {
		answer.Steps = make([]protocol.StepResult, len(command.Steps))
	}
	return p.reply(answer)
}

func (p *process) reply(answer protocol.Answer) error {
	data, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	return p.send(&protocol.RunResponse{Message: &protocol.RunResponse_Tool{Tool: data}})
}
