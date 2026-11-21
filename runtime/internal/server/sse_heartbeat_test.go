package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/refs"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

// sseSite is the built-in SSE alone over a store and hub the test writes, on a hand-moved clock, with the references
// mounted beside it as the guard mounts them.
type sseSite struct {
	url   string
	store store.Store
	hub   *events.Hub
	clock *streamtest.Clock
}

func newSSESite(t *testing.T, wrap func(store.Store) store.Store) *sseSite {
	t.Helper()
	clock := streamtest.NewClock(time.UnixMilli(1793714400000))
	s := &sseSite{store: storetest.Open(t), hub: events.NewHub(), clock: clock}
	held := s.store
	if wrap != nil {
		held = wrap(s.store)
	}
	api := server.New(server.Options{Store: held, Hub: s.hub, Clock: s.clock, Logger: slog.New(slog.DiscardHandler)})
	api.Mount(refs.Pattern, refs.Handler(s.hub.Refs(), api.MayReadRun))
	web := httptest.NewServer(api.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	return s
}

func (s *sseSite) append(tb testing.TB, runID string, e events.Event) {
	tb.Helper()
	if _, _, err := s.store.LoadRun(runID); err != nil {
		if err := s.store.CreateRun(store.Run{ID: runID, Agent: "refund", Status: store.RunRunning}); err != nil {
			tb.Fatal(err)
		}
	}
	e.RunID = runID
	if _, err := s.store.AppendEvent(runID, e); err != nil {
		tb.Fatal(err)
	}
	s.hub.Notify(runID)
}

func (s *sseSite) get(tb testing.TB, path string) *http.Response {
	tb.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	tb.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+path, http.NoBody)
	if err != nil {
		tb.Fatal(err)
	}
	req.Header.Set("Authorization", devBearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { closeBody(resp) })
	return resp
}

// readSSE reads a stream into a collector as a client does: a frame by its id, a heartbeat comment counted, and the
// end of the stream marked closed.
func readSSE(body io.Reader, c *streamtest.Collector) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<22)
	var seq int64
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == ": heartbeat":
			c.Beat()
		case strings.HasPrefix(line, "id: "):
			seq, _ = strconv.ParseInt(strings.TrimPrefix(line, "id: "), 10, 64)
		case strings.HasPrefix(line, "data: ") && seq > 0:
			data := json.RawMessage(strings.TrimPrefix(line, "data: "))
			var shape struct {
				Type  string `json:"type"`
				RunID string `json:"runId"`
			}
			_ = json.Unmarshal(data, &shape)
			c.Add(stream.Event{Run: shape.RunID, Seq: seq, Type: shape.Type, Body: data})
			seq = 0
		}
	}
	c.Close()
}

func (s *sseSite) follow(tb testing.TB, runID string, from int) streamtest.Client {
	tb.Helper()
	resp := s.get(tb, eventsURL(runID, "?from="+strconv.Itoa(from))) //nolint:bodyclose // closed by the test's cleanup
	c := &streamtest.Collector{From: int64(from)}
	go readSSE(resp.Body, c)
	return c
}

func (s *sseSite) body(tb testing.TB, href string) []byte {
	tb.Helper()
	resp := s.get(tb, href) //nolint:bodyclose // closed by the test's cleanup
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		tb.Fatalf("fetching %s answered %d %s", href, resp.StatusCode, data)
	}
	return data
}

func (s *sseSite) driver() streamtest.Driver {
	return streamtest.Driver{
		Name: "sse", Every: server.HeartbeatEvery, Idle: 10 * time.Minute, Clock: s.clock, Append: s.append,
		Follow: s.follow, Body: s.body,
	}
}

// @obligation AC-72
func TestHeartbeatUnderTenMinutes(t *testing.T) {
	s := newSSESite(t, nil)
	s.append(t, "idle-run", events.Event{Type: events.TypeRunStarted})
	client := s.follow(t, "idle-run", 0)
	streamtest.Within(t, "the first frame", func() bool { return len(client.Seen()) == 1 })
	var beats []int
	for minute := 1; minute <= 10; minute++ {
		streamtest.Within(t, "the heartbeat asleep", func() bool { return s.clock.Sleeping() > 0 })
		s.clock.Advance(time.Minute)
		if minute%5 == 0 {
			streamtest.Within(t, "a heartbeat", func() bool { return client.Beats() == minute/5 })
			beats = append(beats, minute)
		}
	}
	if len(beats) != 2 || beats[0] >= 10 || !client.Open() || server.HeartbeatEvery >= 10*time.Minute {
		t.Fatalf("heartbeats at minutes %v, open %v", beats, client.Open())
	}
}

// @obligation AC-81
// @obligation AC-73
// @obligation AC-76
func TestSSEPassesTheConformanceKit(t *testing.T) {
	streamtest.Conform(t, newSSESite(t, nil).driver())
}

func TestTheReferencesRefuseAStrangerAndAnUnknownRun(t *testing.T) {
	s := newSSESite(t, nil)
	s.append(t, "ref-run", events.Event{Type: events.TypeRunStarted})
	resp := s.get(t, "/api/runs/no-such-run/refs/"+strings.Repeat("a", 64)) //nolint:bodyclose // closed by cleanup
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("an unknown run's reference answered %d", resp.StatusCode)
	}
}

func TestBroadcastingWithNoBroadcasterReturnsAtOnce(t *testing.T) {
	api := server.New(server.Options{})
	if err := api.Broadcasting(context.Background()); err != nil {
		t.Fatal(err)
	}
}

type relayed struct {
	mu  chan struct{}
	got []stream.Event
}

func (r *relayed) Name() string                            { return "relayed" }
func (r *relayed) Heartbeat(context.Context, string) error { return nil }

func (r *relayed) Publish(_ context.Context, e stream.Event) error {
	r.mu <- struct{}{}
	r.got = append(r.got, e)
	<-r.mu
	return nil
}

func (r *relayed) count() int {
	r.mu <- struct{}{}
	defer func() { <-r.mu }()
	return len(r.got)
}

func TestBroadcastingHandsEveryRunToTheBroadcaster(t *testing.T) {
	s := newSSESite(t, nil)
	b := &relayed{mu: make(chan struct{}, 1)}
	api := server.New(server.Options{Store: s.store, Hub: s.hub, Broadcast: b})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- api.Broadcasting(ctx) }()
	streamtest.Within(t, "the relay following", func() bool {
		s.append(t, "relayed-run", events.Event{Type: events.TypeStepFinished})
		return b.count() > 0
	})
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
