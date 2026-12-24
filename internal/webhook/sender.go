// Package webhook sends messages to receivers that users name.
package webhook

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/outbound"
)

const (
	// timeout bounds a whole request with its answer.
	timeout = 10 * time.Second
	// maxHeaderBytes bounds the headers of an answer. Its body is not read.
	maxHeaderBytes = 16 << 10
	userAgent      = "qa-web-agent"
)

// Sender implements biz.WebhookSender over HTTP. Errors of the HTTP client
// quote the URL, so none of them leaves this package.
type Sender struct{ client *http.Client }

// NewSender returns a Sender. With allowLocal it also connects to loopback and
// link-local addresses, which only tests need.
//
// It ignores HTTP_PROXY and its like: behind a proxy, the address of the
// receiver could not be checked.
func NewSender(allowLocal bool) *Sender {
	return &Sender{client: &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:            outbound.Dialer{Timeout: timeout, AllowLocal: allowLocal}.DialContext,
			TLSHandshakeTimeout:    timeout,
			MaxResponseHeaderBytes: maxHeaderBytes,
			DisableKeepAlives:      true,
			ForceAttemptHTTP2:      true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Send implements biz.WebhookSender.
func (s *Sender) Send(ctx context.Context, r biz.WebhookRequest) (int, biz.WebhookFailure) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL.Reveal(), bytes.NewReader(r.Body))
	if err != nil {
		return 0, biz.WebhookInternal
	}
	request.Header.Set("User-Agent", userAgent)
	for name, value := range r.Headers {
		request.Header.Set(name, value.Reveal())
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return 0, failureOf(err)
	}
	// The body says nothing that is used, and closing it ends the connection.
	defer response.Body.Close()
	return response.StatusCode, failureOfStatus(response.StatusCode)
}

func failureOf(err error) biz.WebhookFailure {
	if errors.Is(err, outbound.ErrAddressForbidden) {
		return biz.WebhookAddressForbidden
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return biz.WebhookCertificateUntrusted
	}
	if timeout, ok := errors.AsType[net.Error](err); ok && timeout.Timeout() {
		return biz.WebhookTimedOut
	}
	return biz.WebhookUnreachable
}

func failureOfStatus(status int) biz.WebhookFailure {
	switch {
	case status >= 200 && status < 300:
		return ""
	case status >= 300 && status < 400:
		return biz.WebhookRedirected
	case status == http.StatusRequestTimeout || status == http.StatusTooEarly || status == http.StatusTooManyRequests || status >= 500:
		return biz.WebhookReceiverFailed
	default:
		return biz.WebhookRejected
	}
}
