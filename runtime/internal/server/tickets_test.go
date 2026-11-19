package server_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

type ticketHost struct {
	mu   sync.Mutex
	refs []tickets.Ref
}

func (h *ticketHost) AnswerTicket(ref tickets.Ref, _ any) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.refs = append(h.refs, ref)
	return len(h.refs) == 1, nil
}

func TestAC117ATicketAnswerReachesTheEngineWithNoKeyIsRateLimitedAndNeverLogsTheToken(t *testing.T) {
	s := newSite(t)
	host, log := &ticketHost{}, &bytes.Buffer{}
	now := time.Now()
	s.server.MountTickets(tickets.Handler(host, ticketBytes(), func() time.Time { return now },
		slog.New(slog.NewTextHandler(lockedWriter{mu: &sync.Mutex{}, w: log}, nil))))
	web := httptest.NewServer(s.server.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	address := tickets.Mint(ticketBytes(), web.URL, tickets.Ref{
		RunID: "run_1", Path: "verify", Attempt: 1,
		Deadline: now.Add(time.Hour),
	})
	path := strings.TrimPrefix(address, web.URL)
	if got := s.call(path, "", `{"verified":true}`); got.status != http.StatusAccepted || len(host.refs) != 1 {
		t.Fatalf("a ticket answer with no key gave %d %s", got.status, got.body)
	}
	plainText(t, web.URL+path)
	for range door.HintPerMinute - 2 {
		s.call(path, "", `{"verified":true}`)
	}
	got := s.call(path, "", `{"verified":true}`)
	if got.status != http.StatusTooManyRequests || got.header.Get("Retry-After") == "" {
		t.Fatalf("an answer over the limit gave %d", got.status)
	}
	token := path[strings.LastIndex(path, "/")+1:]
	if strings.Contains(log.String(), token) || !strings.Contains(log.String(), "run_1") {
		t.Fatalf("the log holds the token or no run: %s", log.String())
	}
}

func plainText(t *testing.T, address string) {
	t.Helper()
	r, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, address, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "text/plain")
	plain, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = plain.Body.Close()
	if plain.StatusCode != http.StatusBadRequest {
		t.Fatalf("an answer that is not JSON gave %d, want 400 (FR-12)", plain.StatusCode)
	}
}

func ticketBytes() []byte { return []byte("server ticket key") }

func TestAC57AModelWebhookReachesItsHandlerWithNoKeyByItsConnection(t *testing.T) {
	s := newSite(t)
	seen := make(chan string, 1)
	s.server.MountCallbacks(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.PathValue("connection")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	web := httptest.NewServer(s.server.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	if got := s.call("/callbacks/models/openai", "", `{}`); got.status != http.StatusUnauthorized || <-seen != "openai" {
		t.Fatalf("a model webhook gave %d %s", got.status, got.body)
	}
}
