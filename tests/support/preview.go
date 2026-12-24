package support

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// Preview is a live preview as noVNC opens it: a WebSocket that carries bytes.
type Preview struct {
	// ViewerID names the preview when its user claims an Interactive Takeover.
	ViewerID string

	conn    *websocket.Conn
	message io.Reader
}

// OpenPreview asks the API for a link to the live preview of the Test Run at
// path, such as /api/v1/projects/{id}/test-runs/{id}, and opens it.
func (s *Server) OpenPreview(t *testing.T, path string, by Account) *Preview {
	t.Helper()
	var link struct{ URL, ViewerID string }
	s.Do(t, "POST", path+"/preview-links", by.AccessToken, nil).Want(t, http.StatusCreated, &link)
	token, _, _ := strings.Cut(strings.TrimPrefix(link.URL, "/api/v1/signed/"), "/")
	s.stack.KeepSecret(token)
	preview := s.DialPreview(t, link.URL)
	preview.ViewerID = link.ViewerID
	return preview
}

// DialPreview opens the URL of a link to a live preview.
func (s *Server) DialPreview(t *testing.T, url string) *Preview {
	t.Helper()
	conn, res, err := websocket.DefaultDialer.DialContext(t.Context(), "ws"+strings.TrimPrefix(s.URL, "http")+url, nil)
	if err != nil {
		t.Fatalf("open preview: %v, %+v", err, res)
	}
	t.Cleanup(func() { conn.Close() })
	return &Preview{conn: conn}
}

func (p *Preview) Read(b []byte) (int, error) {
	for {
		if p.message == nil {
			kind, message, err := p.conn.NextReader()
			if err != nil {
				return 0, err
			}
			if kind != websocket.BinaryMessage {
				return 0, errors.New("noVNC only takes binary messages")
			}
			p.message = message
		}
		n, err := p.message.Read(b)
		if errors.Is(err, io.EOF) {
			p.message, err = nil, nil
		}
		if n > 0 || err != nil {
			return n, err
		}
	}
}

func (p *Preview) Write(b []byte) (int, error) {
	return len(b), p.conn.WriteMessage(websocket.BinaryMessage, b)
}

// Close drops the connection without a goodbye.
func (p *Preview) Close() error { return p.conn.Close() }

// WantClosed requires that the server closed the WebSocket behind err, the
// error of a read, with the code and the reason.
func WantClosed(t *testing.T, err error, code int, reason string) {
	t.Helper()
	var closed *websocket.CloseError
	if !errors.As(err, &closed) || closed.Code != code || closed.Text != reason {
		t.Errorf("the preview ended with %v, want %d %s", err, code, reason)
	}
}
