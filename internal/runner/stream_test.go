package runner

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"edgerunner/internal/biz"
)

// FuzzTurnStream feeds arbitrary output in two pieces and checks what every
// consumer relies on.
func FuzzTurnStream(f *testing.F) {
	for _, line := range []string{
		`{"type":"system","subtype":"init","model":"m","mcp_servers":[{"name":"platform","status":"connected"}]}`,
		`{"type":"stream_event","event":{"type":"message_start","message":{"id":"msg_1","usage":{"input_tokens":1e308,"output_tokens":-1}}}}`,
		`{"type":"stream_event","event":{"type":"message_delta","usage":{"input_tokens":1e308,"output_tokens":5}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"a\u0000\ud800"}}}`,
		`{"type":"assistant","message":{"id":"msg_1","content":[{"type":"tool_use","id":"t","name":"Read","input":{"a\u0000":[1e400,"\u0000"]}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t","content":[{"type":"text","text":"x"},{"type":"image"}]}]}}`,
		`{"type":"result","subtype":"success","total_cost_usd":1e300,"num_turns":-1,"duration_api_ms":1e300,"usage":{"input_tokens":1e300},"model_usage_since_last_result":{"m":{"inputTokens":-1,"outputTokens":1e308},"n":{"outputTokens":1e308}}}`,
		"{}\n[]\nnull\n\"\"\n",
	} {
		f.Add([]byte(line+"\n"), 7)
	}
	f.Fuzz(func(t *testing.T, output []byte, split int) {
		stream := &turnStream{event: func(event biz.TurnEvent) {
			encoded, err := json.Marshal(event)
			if err != nil || !utf8.Valid(encoded) || strings.Contains(string(encoded), `\u0000`) {
				t.Errorf("event %#v: %v", event, err)
			}
		}}
		reader := &lines{line: stream.line}
		split = min(max(split, 0), len(output))
		reader.write(output[:split])
		reader.write(output[split:])
		reader.end()
		result := stream.finish(biz.AgentTurn{SessionCostUSD: 1}, ending{took: time.Second}, "")
		u := result.Usage
		if u.InputTokens < 0 || u.ModelCalls < 0 || u.CostUSD < 0 || u.CostUSD > maxCostUSD || u.ModelDuration < 0 || u.ModelDuration > u.Duration {
			t.Errorf("usage = %+v", u)
		}
	})
}
