package biz

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// maxWebhookTests is how many failed tests a message names.
	maxWebhookTests = 10
	// maxWebhookText cuts each text from the Project, in characters.
	maxWebhookText = 120
	// maxWebhookMessage is where a message to Slack or Discord stops naming
	// tests, in characters. Slack refuses sections over 3000, and Discord
	// descriptions over 4096.
	maxWebhookMessage = 2700
)

// webhookEvent is the message to a generic webhook. The others show the same.
// Its texts come from users and tests. They were redacted when they were
// stored, and what Playwright printed is left out: it belongs in the dashboard.
type webhookEvent struct {
	Event string `json:"event"`
	// DeliveryID is the same when a message arrives twice.
	DeliveryID   string           `json:"deliveryId"`
	Project      webhookReference `json:"project"`
	ScheduledRun webhookReference `json:"scheduledRun"`
	RunPreset    webhookReference `json:"runPreset"`
	Environment  webhookReference `json:"environment"`
	// TestRun is set in webhookRunFailed, and DueTime in webhookNotLaunched.
	TestRun         *webhookTestRun   `json:"testRun,omitempty"`
	DueTime         *webhookDueTime   `json:"dueTime,omitempty"`
	FailedTests     []webhookTestCase `json:"failedTests"`
	FailedTestCount int               `json:"failedTestCount"`
}

// webhookReference names something. Its ID is empty after it was deleted.
type webhookReference struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type webhookTestRun struct {
	ID         string         `json:"id"`
	URL        string         `json:"url"`
	Status     TestRunStatus  `json:"status"`
	Mode       PlaywrightMode `json:"mode"`
	Reason     string         `json:"reason"`
	Message    string         `json:"message"`
	Counts     TestCounts     `json:"counts"`
	StartedAt  *time.Time     `json:"startedAt"`
	FinishedAt *time.Time     `json:"finishedAt"`
}

// webhookDueTime is a time at which no Test Run could be created.
type webhookDueTime struct {
	DueAt   time.Time `json:"dueAt"`
	Reason  DueReason `json:"reason"`
	Message string    `json:"message"`
	// URL is that of the Scheduled Runs.
	URL string `json:"url"`
}

type webhookTestCase struct {
	Title string `json:"title"`
	File  string `json:"file"`
	Line  int    `json:"line"`
}

// The events.
const (
	webhookRunFailed   = "scheduled_run.failed"
	webhookNotLaunched = "scheduled_run.not_launched"
)

func newDueTimeEvent(dashboard string, project Project, schedule ScheduledRun, preset RunPreset, d WebhookDelivery) webhookEvent {
	return webhookEvent{Event: webhookNotLaunched, DeliveryID: d.ID, Project: webhookReference{project.ID, webhookText(project.Name)},
		ScheduledRun: webhookReference{schedule.ID, webhookText(schedule.Name)}, RunPreset: webhookReference{preset.ID, webhookText(preset.Name)},
		Environment: webhookReference{preset.EnvironmentID, webhookText(preset.EnvironmentName)}, FailedTests: []webhookTestCase{},
		DueTime: &webhookDueTime{DueAt: d.Due.DueAt, Reason: d.Due.Reason, Message: d.Due.Reason.Message(), URL: dashboard + "/projects/" + project.ID + "/test-runs/schedules"}}
}

func newTestRunEvent(dashboard string, project Project, run TestRun, tests []TestResult, count int) webhookEvent {
	e := webhookEvent{Event: webhookRunFailed, DeliveryID: run.ID, Project: webhookReference{project.ID, webhookText(project.Name)},
		ScheduledRun: webhookReference{run.Schedule.ID, webhookText(run.Schedule.Name)}, RunPreset: webhookReference{run.Preset.ID, webhookText(run.Preset.Name)},
		Environment: webhookReference{run.Environment.ID, webhookText(run.Environment.Name)},
		TestRun: &webhookTestRun{ID: run.ID, URL: dashboard + "/projects/" + project.ID + "/test-runs/" + run.ID, Status: run.Status, Mode: run.Selection.Mode,
			Reason: string(run.Failure.Code), Message: run.Failure.Code.Message(), Counts: run.Counts, StartedAt: run.StartedAt, FinishedAt: run.FinishedAt},
		FailedTests: make([]webhookTestCase, len(tests)), FailedTestCount: count}
	for i, t := range tests {
		e.FailedTests[i] = webhookTestCase{Title: webhookText(t.Title), File: webhookText(t.File), Line: t.Line}
	}
	return e
}

// webhookText returns text as a short line without invisible characters.
func webhookText(text string) string {
	text = strings.Join(strings.Fields(cleanText(text)), " ")
	if utf8.RuneCountInString(text) <= maxWebhookText {
		return text
	}
	return string([]rune(text)[:maxWebhookText-1]) + "…"
}

// encode returns the JSON that a webhook of that kind expects.
func (e webhookEvent) encode(kind WebhookKind) ([]byte, error) {
	switch kind {
	case WebhookSlack:
		return json.Marshal(e.slack())
	case WebhookDiscord:
		return json.Marshal(e.discord())
	case WebhookGeneric:
		return json.Marshal(e)
	default:
		return nil, fmt.Errorf("unknown webhook kind %q", kind)
	}
}

// title and lines say the same as the event, with the texts of the Project
// passed through escape.
func (e webhookEvent) title(escape func(string) string) string {
	return e.headline() + ": " + escape(e.ScheduledRun.Name)
}

func (e webhookEvent) headline() string {
	if e.DueTime != nil {
		return "Scheduled Run not launched"
	}
	return "Scheduled Run failed"
}

// link returns where the dashboard shows more, and what to call it.
func (e webhookEvent) link() (url, name string) {
	if e.DueTime != nil {
		return e.DueTime.URL, "Open the Scheduled Runs"
	}
	return e.TestRun.URL, "Open the Test Run"
}

func (e webhookEvent) lines(escape func(string) string) []string {
	lines := []string{"Project: " + escape(e.Project.Name), "Run Preset: " + escape(e.RunPreset.Name)}
	if e.Environment.Name != "" { // Else it was deleted.
		lines = append(lines, "Target Environment: "+escape(e.Environment.Name))
	}
	if e.DueTime != nil {
		return append(lines, "Due at: "+e.DueTime.DueAt.UTC().Format("2006-01-02 15:04 MST"), "Reason: "+e.DueTime.Message)
	}
	c := e.TestRun.Counts
	lines = append(lines, "Result: "+e.TestRun.Message,
		fmt.Sprintf("Tests: %d failed, %d passed, %d flaky, %d skipped", c.Failed, c.Passed, c.Flaky, c.Skipped))
	length := utf8.RuneCountInString(strings.Join(lines, "\n"))
	named := 0
	for _, t := range e.FailedTests {
		line := "• " + escape(fmt.Sprintf("%s (%s:%d)", t.Title, t.File, t.Line))
		if length += utf8.RuneCountInString(line) + 1; length > maxWebhookMessage {
			break
		}
		lines = append(lines, line)
		named++
	}
	if more := e.FailedTestCount - named; more > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", more))
	}
	return lines
}

// noMention puts an invisible space after each @, so that no service takes a
// tag of a test for the name of a user, or @here for everybody.
func noMention(text string) string { return strings.ReplaceAll(text, "@", "@\u200b") }

var (
	// slackEscape covers what Slack gives a meaning in any text.
	slackEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	// discordEscape covers the Markdown of Discord.
	discordEscape = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`, "<", `\<`, ">", `\>`, "[", `\[`, "]", `\]`,
		"#", `\#`, "://", `:\//`)
)

type slackText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type slackBlock struct {
	Type string    `json:"type"`
	Text slackText `json:"text"`
}

type slackMessage struct {
	// Text is what notifications show.
	Text   string       `json:"text"`
	Blocks []slackBlock `json:"blocks"`
}

// slack puts everything from the Project in plain text, which has no markup.
func (e webhookEvent) slack() slackMessage {
	escape := func(text string) string { return noMention(slackEscape.Replace(text)) }
	section := func(kind, text string) slackBlock {
		return slackBlock{Type: "section", Text: slackText{Type: kind, Text: text}}
	}
	url, name := e.link()
	return slackMessage{Text: e.title(escape), Blocks: []slackBlock{
		section("plain_text", e.title(escape)),
		section("plain_text", strings.Join(e.lines(escape), "\n")),
		section("mrkdwn", "<"+slackEscape.Replace(url)+"|"+name+">"),
	}}
}

type discordEmbed struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Color       int    `json:"color"`
}

type discordMessage struct {
	Embeds          []discordEmbed  `json:"embeds"`
	AllowedMentions discordMentions `json:"allowed_mentions"`
}

// discordMentions with an empty Parse notifies nobody.
type discordMentions struct {
	Parse []string `json:"parse"`
}

const discordRed = 0xD92D20

func (e webhookEvent) discord() discordMessage {
	escape := func(text string) string { return noMention(discordEscape.Replace(text)) }
	url, _ := e.link()
	return discordMessage{AllowedMentions: discordMentions{Parse: []string{}}, Embeds: []discordEmbed{{
		// Discord cuts nothing: it refuses a title over 256 characters.
		Title: e.headline(), URL: url, Color: discordRed,
		Description: "Schedule: " + escape(e.ScheduledRun.Name) + "\n" + strings.Join(e.lines(escape), "\n"),
	}}}
}
