package slack

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
)

const botSentinel = "fake-key-sentinel-token-1"

type slackServer struct {
	mu      sync.Mutex
	methods []string
	tokens  []string
	answer  func(method string) (int, http.Header, string)
}

func (s *slackServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, _ = io.ReadAll(r.Body)
	method := strings.TrimPrefix(r.URL.Path, "/api/")
	s.mu.Lock()
	s.methods = append(s.methods, method)
	s.tokens = append(s.tokens, r.Header.Get("Authorization"))
	s.mu.Unlock()
	status, header, body := http.StatusOK, http.Header{}, `{"ok":true,"channel":"C1","ts":"1793714400.000100"}`
	if s.answer != nil {
		status, header, body = s.answer(method)
	}
	for name, values := range header {
		w.Header()[name] = values
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func clientOf(t *testing.T, server *slackServer) *Client {
	t.Helper()
	web := httptest.NewServer(server)
	t.Cleanup(web.Close)
	return NewClient(ClientOptions{
		Transport: web.Client().Transport, Token: func() string { return botSentinel }, Base: web.URL + "/api/",
	})
}

func TestAC35TheLiveClientPassesTheDriverConformanceOverHTTPTest(t *testing.T) {
	server := &slackServer{}
	channeltest.Run(t, channeltest.Harness{Driver: clientOf(t, server), Body: Body})
	want := "chat.postMessage chat.update chat.postMessage chat.postEphemeral views.open"
	if got := strings.Join(server.methods, " "); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if server.tokens[0] != "Bearer "+botSentinel {
		t.Errorf("got %q, want the bot token in the Authorization header", server.tokens[0])
	}
	ref, _ := clientOf(t, &slackServer{}).Post(context.Background(), "#x", channeltest.Card())
	if ref != "C1:1793714400.000100" {
		t.Errorf("got %q, want channel:ts", ref)
	}
}

func TestAC20TheClientNamesEachFailureByItsReasonOnly(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		header    http.Header
		body      string
		reason    string
		permanent bool
		after     time.Duration
	}{
		{
			"a rate limit", http.StatusTooManyRequests,
			http.Header{"Retry-After": {"7"}},
			"", "ratelimited", false,
			7 * time.Second,
		},
		{"a revoked token", http.StatusOK, nil, `{"ok":false,"error":"token_revoked"}`, "token_revoked", true, 0},
		{"a removed app", http.StatusOK, nil, `{"ok":false,"error":"app_uninstalled"}`, "app_uninstalled", true, 0},
		{"a missing scope", http.StatusOK, nil, `{"ok":false,"error":"missing_scope"}`, "missing_scope", true, 0},
		{"a busy server", http.StatusServiceUnavailable, nil, "", "status_503", false, 0},
		{"an unreadable answer", http.StatusOK, nil, "<html>", "unreadable_answer", false, 0},
		{"a passing error", http.StatusOK, nil, `{"ok":false,"error":"fatal_error"}`, "fatal_error", false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := clientOf(t, &slackServer{answer: func(string) (int, http.Header, string) {
				return c.status, c.header,
					c.body
			}})
			_, err := client.Post(context.Background(), "#x", channeltest.Card())
			var sent *channels.SendError
			if !errors.As(err, &sent) || sent.Reason != c.reason || sent.Permanent != c.permanent || sent.RetryAfter != c.after {
				t.Fatalf("got %#v, want %s permanent %v after %s", sent, c.reason, c.permanent, c.after)
			}
			if strings.Contains(err.Error(), botSentinel) {
				t.Errorf("AC-12: got %q, want no token in the error", err)
			}
		})
	}
}

func TestAC20AnUnreachableSlackIsATransientFailure(t *testing.T) {
	client := NewClient(ClientOptions{
		Transport: http.DefaultTransport, Token: func() string { return botSentinel },
		Base: "http://127.0.0.1:1/api/",
	})
	_, err := client.Post(context.Background(), "#x", channeltest.Card())
	var sent *channels.SendError
	if !errors.As(err, &sent) || sent.Reason != "unreachable" || strings.Contains(err.Error(), botSentinel) {
		t.Errorf("got %v, want unreachable with no token", err)
	}
	if NewClient(ClientOptions{}).base != Base {
		t.Error("got another base, want slack.com")
	}
	if _, err := NewClient(ClientOptions{Token: func() string { return "" }, Base: "::"}).call(context.Background(),
		"x", nil); err == nil {
		t.Error("got no error for a bad address")
	}
}
