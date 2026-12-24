// Package webhook_test covers sending messages to receivers that users name.
package webhook_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/webhook"
)

func request(url string) biz.WebhookRequest {
	return biz.WebhookRequest{URL: biz.NewSecret(url), Headers: map[string]biz.Secret{"X-Token": biz.NewSecret("abc")}, Body: []byte(`{"a":1}`)}
}

func TestSend(t *testing.T) {
	t.Parallel()
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.RawQuery != "key=1" || r.Header.Get("X-Token") != "abc" || r.Header.Get("Content-Type") != "application/json" || string(body) != `{"a":1}` {
			t.Errorf("request = %s %s %v %s", r.Method, r.URL, r.Header, body)
		}
		w.WriteHeader(204)
	}))
	t.Cleanup(receiver.Close)
	if status, failure := webhook.NewSender(true).Send(t.Context(), request(receiver.URL+"/hook?key=1")); status != 204 || failure != "" {
		t.Errorf("Send = %d, %q", status, failure)
	}
}

func TestSendNeverReachesInternalAddresses(t *testing.T) {
	t.Parallel()
	receiver := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the receiver was reached") }))
	t.Cleanup(receiver.Close)
	port := receiver.URL[strings.LastIndex(receiver.URL, ":"):]
	sender := webhook.NewSender(false)
	// localhost stands for any name that resolves to such an address.
	for _, host := range []string{"127.0.0.1", "localhost", "[::1]", "[::ffff:127.0.0.1]", "0.0.0.0", "169.254.169.254", "[fe80::1]", "[fd00:ec2::254]", "100.100.100.200"} {
		if status, failure := sender.Send(t.Context(), request("http://"+host+port)); status != 0 || failure != biz.WebhookAddressForbidden {
			t.Errorf("Send to %s = %d, %q", host, status, failure)
		}
	}
}

func TestSendClassifiesFailures(t *testing.T) {
	t.Parallel()
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the redirect was followed") }))
	t.Cleanup(target.Close)
	mux := http.NewServeMux()
	mux.Handle("/redirect", http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	for path, status := range map[string]int{"/gone": 404, "/busy": 429, "/broken": 500} {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	}
	mux.HandleFunc("/headers", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Large", strings.Repeat("x", 1<<20)) })
	// The body never ends, which must not keep the sender busy.
	mux.HandleFunc("/endless", func(w http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			if _, err := w.Write(make([]byte, 1<<10)); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	})
	receiver := httptest.NewServer(mux)
	t.Cleanup(receiver.Close)
	secure := httptest.NewTLSServer(mux)
	t.Cleanup(secure.Close)
	closed := httptest.NewServer(mux)
	closed.Close()

	sender := webhook.NewSender(true)
	for _, tt := range []struct {
		url     string
		status  int
		failure biz.WebhookFailure
	}{
		{receiver.URL + "/redirect", 307, biz.WebhookRedirected}, {receiver.URL + "/gone", 404, biz.WebhookRejected},
		{receiver.URL + "/busy", 429, biz.WebhookReceiverFailed}, {receiver.URL + "/broken", 500, biz.WebhookReceiverFailed},
		{receiver.URL + "/headers", 0, biz.WebhookUnreachable}, {receiver.URL + "/endless", 200, ""},
		{secure.URL, 0, biz.WebhookCertificateUntrusted}, {closed.URL, 0, biz.WebhookUnreachable},
	} {
		started := time.Now()
		if status, failure := sender.Send(t.Context(), request(tt.url)); status != tt.status || failure != tt.failure || time.Since(started) > 5*time.Second {
			t.Errorf("Send to %s = %d, %q after %s; want %d, %q", tt.url, status, failure, time.Since(started), tt.status, tt.failure)
		}
	}
}

func TestSendGivesUpOnASlowReceiver(t *testing.T) {
	t.Parallel()
	stop := make(chan struct{})
	receiver := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	t.Cleanup(receiver.Close)
	t.Cleanup(func() { close(stop) })
	started := time.Now()
	if status, failure := webhook.NewSender(true).Send(t.Context(), request(receiver.URL)); status != 0 || failure != biz.WebhookTimedOut || time.Since(started) > 20*time.Second {
		t.Errorf("Send = %d, %q after %s", status, failure, time.Since(started))
	}
}
