package biz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	// webhookInterval is how often due deliveries are looked for.
	webhookInterval = 5 * time.Second
	// maxDueDeliveries is how many deliveries are queued at a time.
	maxDueDeliveries = 200
	// webhookLease is how long an attempt may take before another worker
	// repeats it. It outlasts the time limit of a WebhookSender.
	webhookLease = time.Minute
)

// webhookPauses are the pauses after each failed attempt but the last one.
var webhookPauses = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// WebhookKind says which service understands the messages of a webhook.
type WebhookKind string

// The kinds. An empty one means that there is no webhook.
const (
	WebhookSlack   WebhookKind = "slack"
	WebhookDiscord WebhookKind = "discord"
	// WebhookGeneric gets the JSON of webhookEvent.
	WebhookGeneric WebhookKind = "generic"
)

// Webhook is where a Scheduled Run reports the runs that fail. The URL and the
// headers are secret, because anybody who knows them can send messages.
type Webhook struct {
	Kind WebhookKind
	// SealedURL and SealedHeaders are encrypted for the ID of the schedule and
	// the name of the column.
	SealedURL, SealedHeaders []byte
	HeaderNames              []string
}

// NewWebhook is a webhook as the user enters it, in clear text.
type NewWebhook struct {
	Kind    WebhookKind
	URL     string
	Headers []WebhookHeader
}

// WebhookHeader is an HTTP header in clear text.
type WebhookHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SetWebhook replaces the webhook of a Scheduled Run. Messages that wait go to
// the new one.
func (uc ScheduledRunUsecase) SetWebhook(ctx context.Context, projectID, id string, webhook NewWebhook) (_ ScheduledRun, err error) {
	event := scheduledRunEvent(AuditWebhookSet, projectID, id)
	event.Details["kind"] = string(webhook.Kind)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.change(ctx, projectID, id, func(s *ScheduledRun) (err error) {
		s.Webhook, err = uc.sealWebhook(s.ID, "", webhook)
		return err
	})
}

// DeleteWebhook removes the webhook of a Scheduled Run with the messages that
// wait.
func (uc ScheduledRunUsecase) DeleteWebhook(ctx context.Context, projectID, id string) (_ ScheduledRun, err error) {
	defer func() { uc.Audit.Result(ctx, scheduledRunEvent(AuditWebhookDelete, projectID, id), err) }()
	return uc.change(ctx, projectID, id, func(s *ScheduledRun) error {
		s.Webhook = Webhook{}
		return nil
	})
}

func webhookURLRow(id string) string     { return id + ":webhook_url" }
func webhookHeadersRow(id string) string { return id + ":webhook_headers" }

// sealWebhook checks and encrypts a webhook of the schedule with the ID. Fields
// of an error start with prefix.
func (uc ScheduledRunUsecase) sealWebhook(id, prefix string, in NewWebhook) (Webhook, error) {
	if !allowedWebhookURL(in.URL, uc.AllowLocalWebhooks) {
		return Webhook{}, &InvalidField{Code: InvalidScheduledRun, Field: prefix + "url",
			Reason: "Must be an https URL, or an http URL to a private address or internal name, without credentials or fragment. Loopback and link-local addresses are not reachable"}
	}
	if reason := checkWebhookHeaders(in.Headers); reason != "" {
		return Webhook{}, &InvalidField{Code: InvalidScheduledRun, Field: prefix + "headers", Reason: reason}
	}
	webhook := Webhook{Kind: in.Kind, SealedURL: uc.Cipher.Seal(webhookURLRow(id), []byte(in.URL)), HeaderNames: []string{}}
	if len(in.Headers) == 0 {
		return webhook, nil
	}
	headers, err := json.Marshal(in.Headers)
	if err != nil {
		return Webhook{}, err
	}
	webhook.SealedHeaders = uc.Cipher.Seal(webhookHeadersRow(id), headers)
	for _, h := range in.Headers {
		webhook.HeaderNames = append(webhook.HeaderNames, h.Name)
	}
	return webhook, nil
}

// allowedWebhookURL applies the rules of parseEndpoint, except that a query is
// fine, because some services put their key there. The address behind a name is
// checked when connecting.
func allowedWebhookURL(raw string, allowLocal bool) bool {
	u, err := url.Parse(raw)
	if err != nil || strings.Contains(raw, "#") {
		return false
	}
	if allowLocal && u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.User == nil {
		return true
	}
	address, _, _ := strings.Cut(raw, "?")
	_, ok := parseEndpoint(address)
	return ok
}

// checkWebhookHeaders returns why the headers are not acceptable, or empty.
func checkWebhookHeaders(headers []WebhookHeader) string {
	var seen []string
	for _, h := range headers {
		name := strings.ToLower(h.Name)
		switch {
		case slices.Contains(clientHeaders, name) || strings.HasPrefix(name, "proxy-"):
			return "Header " + h.Name + " is set by the platform itself"
		case slices.Contains(seen, name):
			return "Header " + h.Name + " is listed twice"
		}
		seen = append(seen, name)
	}
	return ""
}

// WebhookDelivery is the message about one failed Test Run.
type WebhookDelivery struct {
	RunID, ScheduleID string
	Status            DeliveryStatus
	// Attempts counts those that began.
	Attempts      int
	NextAttemptAt time.Time
	// AttemptedAt is nil before the first attempt.
	AttemptedAt *time.Time
	// ResponseStatus is the HTTP status of the latest answer, or 0.
	ResponseStatus int
	// Failure is that of the latest attempt, or empty.
	Failure WebhookFailure
}

// DeliveryStatus is the state of a WebhookDelivery.
type DeliveryStatus string

// The states.
const (
	DeliveryPending   DeliveryStatus = "pending"
	DeliveryDelivered DeliveryStatus = "delivered"
	// DeliveryFailed means that it is not tried again.
	DeliveryFailed DeliveryStatus = "failed"
)

// WebhookFailure says why an attempt failed. It never holds anything of the URL
// or the answer.
type WebhookFailure string

// The failures.
const (
	WebhookAddressForbidden     WebhookFailure = "ADDRESS_FORBIDDEN"
	WebhookUnreachable          WebhookFailure = "UNREACHABLE"
	WebhookTimedOut             WebhookFailure = "TIMED_OUT"
	WebhookCertificateUntrusted WebhookFailure = "CERTIFICATE_UNTRUSTED"
	WebhookRedirected           WebhookFailure = "REDIRECTED"
	// WebhookRejected is an answer that another attempt would get again.
	WebhookRejected WebhookFailure = "REJECTED"
	// WebhookReceiverFailed is an answer that may change.
	WebhookReceiverFailed WebhookFailure = "RECEIVER_FAILED"
	WebhookInternal       WebhookFailure = "INTERNAL"
)

var webhookFailureMessages = map[WebhookFailure]string{
	WebhookAddressForbidden:     "The address is loopback, link-local or a cloud metadata service, which is not allowed.",
	WebhookUnreachable:          "The receiver could not be reached.",
	WebhookTimedOut:             "The receiver did not answer in time.",
	WebhookCertificateUntrusted: "The certificate of the receiver is not trusted.",
	WebhookRedirected:           "The receiver answered with a redirect, which is not followed. Enter the final URL.",
	WebhookRejected:             "The receiver rejected the message. The URL or a header may be wrong.",
	WebhookReceiverFailed:       "The receiver failed or is overloaded.",
	WebhookInternal:             "The message could not be prepared. See the server logs.",
}

// Message explains the failure to a user.
func (f WebhookFailure) Message() string { return webhookFailureMessages[f] }

// lasting reports whether another attempt would fail the same way.
func (f WebhookFailure) lasting() bool {
	return f == WebhookAddressForbidden || f == WebhookRedirected || f == WebhookRejected
}

// WebhookRequest is a message ready to send.
type WebhookRequest struct {
	URL     Secret
	Headers map[string]Secret
	// Body is JSON.
	Body []byte
}

// WebhookSender sends requests to receivers that users name. It never connects
// to an address that is not allowed, follows no redirect, and gives up after a
// time that is shorter than webhookLease.
type WebhookSender interface {
	// Send returns the HTTP status of the answer, or 0, and an empty failure
	// when the receiver accepted the message.
	Send(ctx context.Context, r WebhookRequest) (status int, failure WebhookFailure)
}

// WebhookRepo stores deliveries. The one of a failed run is stored together
// with the end of the run.
type WebhookRepo interface {
	// DueDeliveries returns the run IDs of pending deliveries whose next attempt
	// is not after now.
	DueDeliveries(ctx context.Context, now time.Time, limit int) ([]string, error)
	// ClaimDelivery begins an attempt at a due delivery and puts the next one
	// off until the given time. ok is false when it is not due any more.
	ClaimDelivery(ctx context.Context, runID string, now, until time.Time) (d WebhookDelivery, ok bool, err error)
	// SettleDelivery stores the result of the attempt that d counts last.
	SettleDelivery(ctx context.Context, d WebhookDelivery) error

	ScheduledRuns(ctx context.Context, projectID, id string) ([]ScheduledRun, error)
	Projects(ctx context.Context, id string) ([]Project, error)
	TestRun(ctx context.Context, projectID, id string) (TestRun, error)
	TestRunResults(ctx context.Context, id string, status TestStatus, offset, limit int) ([]TestResult, int, error)
}

// WebhookQueue hands deliveries to the workers.
type WebhookQueue interface {
	// EnqueueDelivery queues the delivery about the run with the ID.
	EnqueueDelivery(ctx context.Context, runID string) error
}

// WebhookWorker reports failed scheduled runs. Each message arrives at least
// once if the receiver accepts it within the attempts: a worker that crashes
// after sending makes it arrive twice, with the same delivery ID.
type WebhookWorker struct {
	Repo   WebhookRepo
	Queue  WebhookQueue
	Sender WebhookSender
	Cipher *SecretCipher
	Logger *slog.Logger
	// Dashboard is the address of the web dashboard without a final slash.
	Dashboard string
}

// QueueJob returns the periodic job that queues due deliveries.
func (w WebhookWorker) QueueJob() PeriodicJob {
	return PeriodicJob{Name: "webhooks.queue", Every: webhookInterval, Run: func(ctx context.Context) error {
		due, err := w.Repo.DueDeliveries(ctx, time.Now().UTC(), maxDueDeliveries)
		if err != nil {
			return fmt.Errorf("list due webhook deliveries: %w", err)
		}
		for _, id := range due {
			if err := w.Queue.EnqueueDelivery(ctx, id); err != nil {
				return err
			}
		}
		return nil
	}}
}

// Deliver makes one attempt at the delivery about the run with the ID, if it is
// due. An error means that the result could not be stored; another attempt
// follows either way.
func (w WebhookWorker) Deliver(ctx context.Context, runID string) error {
	now := time.Now().UTC()
	d, ok, err := w.Repo.ClaimDelivery(ctx, runID, now, now.Add(webhookLease))
	if err != nil || !ok {
		return err
	}
	d.ResponseStatus, d.Failure = 0, WebhookInternal
	if request, err := w.request(ctx, d); err != nil {
		w.Logger.ErrorContext(ctx, "webhook message not prepared", "test_run_id", runID, "error", err)
	} else {
		d.ResponseStatus, d.Failure = w.Sender.Send(ctx, request)
	}
	switch {
	case d.Failure == "":
		d.Status = DeliveryDelivered
	case d.Failure.lasting() || d.Attempts > len(webhookPauses):
		d.Status = DeliveryFailed
	default:
		d.NextAttemptAt = now.Add(webhookPauses[d.Attempts-1])
	}
	w.Logger.InfoContext(ctx, "webhook attempted", "test_run_id", runID, "scheduled_run_id", d.ScheduleID, "status", string(d.Status),
		"attempt", d.Attempts, "response_status", d.ResponseStatus, "failure", string(d.Failure))
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), testRunRecordTimeout)
	defer cancel()
	return w.Repo.SettleDelivery(ctx, d)
}

// request builds the message of a delivery from what is stored now.
func (w WebhookWorker) request(ctx context.Context, d WebhookDelivery) (WebhookRequest, error) {
	schedules, err := w.Repo.ScheduledRuns(ctx, "", d.ScheduleID)
	if err != nil {
		return WebhookRequest{}, err
	}
	schedule := schedules[0]
	if schedule.Webhook.Kind == "" {
		return WebhookRequest{}, errors.New("the webhook was removed")
	}
	run, err := w.Repo.TestRun(ctx, schedule.ProjectID, d.RunID)
	if err != nil {
		return WebhookRequest{}, err
	}
	projects, err := w.Repo.Projects(ctx, schedule.ProjectID)
	if err != nil {
		return WebhookRequest{}, err
	}
	tests, count, err := w.Repo.TestRunResults(ctx, run.ID, TestFailed, 0, maxWebhookTests)
	if err != nil {
		return WebhookRequest{}, err
	}
	event := newWebhookEvent(w.Dashboard, projects[0], run, tests, count)
	body, err := event.encode(schedule.Webhook.Kind)
	if err != nil {
		return WebhookRequest{}, err
	}
	address, err := w.Cipher.Open(webhookURLRow(schedule.ID), schedule.Webhook.SealedURL)
	if err != nil {
		return WebhookRequest{}, fmt.Errorf("webhook URL: %w", err)
	}
	request := WebhookRequest{URL: NewSecret(string(address)), Headers: map[string]Secret{}, Body: body}
	if len(schedule.Webhook.SealedHeaders) == 0 {
		return request, nil
	}
	plain, err := w.Cipher.Open(webhookHeadersRow(schedule.ID), schedule.Webhook.SealedHeaders)
	if err != nil {
		return WebhookRequest{}, fmt.Errorf("webhook headers: %w", err)
	}
	var headers []WebhookHeader
	if json.Unmarshal(plain, &headers) != nil {
		return WebhookRequest{}, errors.New("webhook headers are not readable") // The cause could quote them.
	}
	for _, h := range headers {
		request.Headers[h.Name] = NewSecret(h.Value)
	}
	return request, nil
}
