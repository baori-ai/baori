package vendortest

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type watched struct {
	*httptest.ResponseRecorder
	answered bool
	dropped  bool
}

func (w *watched) WriteHeader(status int) {
	w.answered = true
	w.ResponseRecorder.WriteHeader(status)
}

func (w *watched) Write(p []byte) (int, error) {
	w.answered = true
	return w.ResponseRecorder.Write(p)
}

func (w *watched) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.dropped = true
	client, server := net.Pipe()
	_ = client.Close()
	return server, nil, nil
}

func givenUp(t *testing.T, form string) *http.Request {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, "https://vendor.test/token", strings.NewReader(form))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return request
}

func TestASlowTokenAnswerTheCallerGaveUpOnIsDroppedNotAnswered(t *testing.T) {
	o := NewOAuth("accounts.vendor.test")
	t.Cleanup(o.Close)
	o.Set(func(s *OAuthScript) { s.Delay = time.Second })
	w := &watched{ResponseRecorder: httptest.NewRecorder()}
	o.token(w, givenUp(t, "grant_type=refresh_token"))
	if w.answered || !w.dropped {
		t.Fatalf("a token request the caller gave up on was answered %v and dropped %v", w.answered, w.dropped)
	}
}

func TestASlowAnswerTheCallerGaveUpOnIsDroppedNotAnswered(t *testing.T) {
	s := New("api.vendor.test")
	t.Cleanup(s.Close)
	s.Script(Answer{Delay: time.Second, Status: http.StatusOK})
	w := &watched{ResponseRecorder: httptest.NewRecorder()}
	s.serve(w, givenUp(t, ""))
	if w.answered || !w.dropped {
		t.Fatalf("a request the caller gave up on was answered %v and dropped %v", w.answered, w.dropped)
	}
}
