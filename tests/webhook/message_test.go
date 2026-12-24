package webhook_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"edgerunner/internal/biz"
)

// store is a WebhookRepo with one delivery about a run whose names and tests
// all have the given text.
type store struct {
	schedule biz.ScheduledRun
	text     string
	tests    int
}

func (s store) DueDeliveries(context.Context, time.Time, int) ([]string, error) { return nil, nil }
func (s store) ClaimDelivery(context.Context, string, time.Time, time.Time) (biz.WebhookDelivery, bool, error) {
	return biz.WebhookDelivery{RunID: "r", Attempts: 1}, true, nil
}
func (s store) SettleDelivery(context.Context, biz.WebhookDelivery) error { return nil }
func (s store) ScheduledRuns(context.Context, string, string) ([]biz.ScheduledRun, error) {
	return []biz.ScheduledRun{s.schedule}, nil
}
func (s store) Projects(context.Context, string) ([]biz.Project, error) {
	return []biz.Project{{Name: s.text}}, nil
}
func (s store) RunPresets(context.Context, string, string) ([]biz.RunPreset, error) {
	return []biz.RunPreset{{Name: s.text, EnvironmentName: s.text}}, nil
}
func (s store) TestRun(context.Context, string, string) (biz.TestRun, error) {
	source := biz.RunSource{Name: s.text}
	return biz.TestRun{Preset: source, Schedule: source, Environment: biz.TargetEnvironment{Name: s.text}, Status: biz.TestRunFailed}, nil
}
func (s store) TestRunResults(_ context.Context, _ string, _ biz.TestStatus, _, limit int) ([]biz.TestResult, int, error) {
	results := make([]biz.TestResult, min(limit, s.tests))
	for i := range results {
		results[i] = biz.TestResult{Title: s.text, File: s.text}
	}
	return results, s.tests, nil
}

type outbox struct{ body []byte }

func (o *outbox) Send(_ context.Context, r biz.WebhookRequest) (int, biz.WebhookFailure) {
	o.body = r.Body
	return 200, ""
}

// Slack and Discord refuse a message that is too long, so it must stay within
// their limits whatever the tests are called.
func TestMessagesStayWithinTheLimits(t *testing.T) {
	t.Parallel()
	cipher, err := biz.NewSecretCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []biz.WebhookKind{biz.WebhookSlack, biz.WebhookDiscord} {
		schedule := biz.ScheduledRun{ID: "s", Webhook: biz.Webhook{Kind: kind, SealedURL: cipher.Seal("s:webhook_url", []byte("https://hooks.acme.test"))}}
		sent := &outbox{}
		worker := biz.WebhookWorker{Repo: store{schedule: schedule, text: strings.Repeat("&*", 1000), tests: 40}, Sender: sent, Cipher: cipher, Logger: slog.New(slog.DiscardHandler)}
		if err := worker.Deliver(t.Context(), "r"); err != nil {
			t.Fatal(err)
		}
		var message struct {
			Blocks []struct{ Text struct{ Text string } }
			Embeds []struct{ Title, Description string }
		}
		if err := json.Unmarshal(sent.body, &message); err != nil {
			t.Fatal(err)
		}
		longest := ""
		for _, block := range message.Blocks {
			if len(block.Text.Text) > len(longest) {
				longest = block.Text.Text
			}
		}
		for _, embed := range message.Embeds {
			longest = embed.Description
		}
		if n := utf8.RuneCountInString(longest); n > 3000 || n < 1000 || !strings.HasSuffix(longest, " more") {
			t.Errorf("message to %s has %d characters and ends with %q", kind, n, longest[max(0, len(longest)-40):])
		}
	}
}
