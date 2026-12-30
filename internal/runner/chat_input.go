package runner

import (
	"encoding/json"
	"fmt"
	"strings"

	"edgerunner/internal/biz"
)

// turnInput keeps plain prompts on the CLI's text path. Attachments travel
// only on stdin, as one user message, never in argv or the QA Assets checkout.
func turnInput(turn biz.AgentTurn) ([]byte, error) {
	if len(turn.Attachments) == 0 {
		return []byte(turn.Prompt), nil
	}
	type source struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      []byte `json:"data"`
	}
	type block struct {
		Type   string  `json:"type"`
		Text   string  `json:"text,omitempty"`
		Source *source `json:"source,omitempty"`
	}
	var blocks []block
	for _, file := range turn.Attachments {
		label := fmt.Sprintf("Attachment %q", file.Name)
		if file.MediaType == "text/plain" {
			blocks = append(blocks, block{Type: "text", Text: label + ":\n" + string(file.Data)})
			continue
		}
		// The model reads no Office document, only its text.
		text, office, err := biz.OfficeText(file)
		if err != nil {
			return nil, fmt.Errorf("attachment %q: %w", file.Name, err)
		}
		if office {
			blocks = append(blocks, block{Type: "text", Text: label + ":\n" + text})
			continue
		}
		kind := "image"
		if file.MediaType == "application/pdf" {
			kind = "document"
		} else if !strings.HasPrefix(file.MediaType, "image/") {
			return nil, fmt.Errorf("unsupported attachment type %q", file.MediaType)
		}
		blocks = append(blocks, block{Type: "text", Text: label}, block{Type: kind, Source: &source{Type: "base64", MediaType: file.MediaType, Data: file.Data}})
	}
	blocks = append(blocks, block{Type: "text", Text: turn.Prompt})
	message := map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": blocks}}
	data, err := json.Marshal(message)
	return append(data, '\n'), err
}
