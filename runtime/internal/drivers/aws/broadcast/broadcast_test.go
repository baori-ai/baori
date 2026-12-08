package broadcast_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/broadcast"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

const (
	stage     = "live"
	subscribe = "subscribe"
)

// management is the WebSocket API's management API: it checks each post is signed for execute-api and hands it to
// the collector of its connection; a connection marked gone answers 410.
type management struct {
	mu       sync.Mutex
	conns    map[string]*streamtest.Collector
	gone     map[string]bool
	unsigned int
}

func (m *management) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parsed, err := sigv4.Parse(r.Header.Get("Authorization"))
	connection, found := strings.CutPrefix(r.URL.Path, "/"+stage+"/@connections/")
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil || parsed.Service != "execute-api" || !found {
		m.unsigned++
		http.Error(w, "unsigned", http.StatusForbidden)
		return
	}
	if m.gone[connection] {
		w.WriteHeader(http.StatusGone)
		return
	}
	var msg broadcast.Message
	body, _ := io.ReadAll(r.Body)
	if json.Unmarshal(body, &msg) != nil || len(body) > 32<<10 {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	c := m.conns[connection]
	if c == nil {
		return
	}
	if msg.Type == broadcast.TypeHeartbeat {
		c.Beat()
		return
	}
	c.Add(stream.Event{Run: msg.Run, Seq: msg.Seq, Type: msg.Type, Body: msg.Body})
}

func (m *management) connect(connection string, c *streamtest.Collector) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.conns[connection] = c
}

type world struct {
	*streamtest.World
	api     *management
	driver  *broadcast.Driver
	opened  int
	tickets http.Handler
}

func newWorld(t *testing.T) *world {
	t.Helper()
	api := &management{conns: map[string]*streamtest.Collector{}, gone: map[string]bool{}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	w := &world{api: api}
	credentials := map[string]string{call.KeyAccess: "AKIDTEST", call.KeySecret: "test-secret"}
	client := &call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: server.URL}, Host: "abc123.execute-api",
		Service: "execute-api", Credentials: func(key string) string { return credentials[key] },
	}
	log := &streamtest.Log{}
	hub := events.NewHub()
	w.driver = broadcast.New(broadcast.Config{
		Client: client, Stage: stage, Events: log, Refs: hub.Refs(),
		Secret: []byte("ticket-secret"),
	})
	w.World = streamtest.NewWorldOn(t, w.driver, hub, log)
	w.tickets = w.driver.Tickets(func(r *http.Request, _ string) bool { return r.Header.Get("X-Who") != "stranger" })
	return w
}

func (w *world) ticket(tb testing.TB, who, runID string) (broadcast.Ticket, int) {
	tb.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/streams/websocket/ticket",
		strings.NewReader(`{"runId":"`+runID+`"}`))
	r.Header.Set("X-Who", who)
	answer := httptest.NewRecorder()
	w.tickets.ServeHTTP(answer, r)
	var ticket broadcast.Ticket
	_ = json.Unmarshal(answer.Body.Bytes(), &ticket)
	return ticket, answer.Code
}

func (w *world) send(tb testing.TB, connection string, message any) int {
	tb.Helper()
	body, _ := json.Marshal(message)
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/streams/websocket/messages",
		strings.NewReader(string(body)))
	if connection != "" {
		r.Header.Set(broadcast.ConnectionHeader, connection)
	}
	answer := httptest.NewRecorder()
	w.driver.Messages().ServeHTTP(answer, r)
	return answer.Code
}

func (w *world) follow(tb testing.TB, runID string, from int) streamtest.Client {
	tb.Helper()
	w.opened++
	connection := fmt.Sprintf("conn-%d", w.opened)
	c := &streamtest.Collector{From: int64(from)}
	w.api.connect(connection, c)
	ticket, _ := w.ticket(tb, "owner", runID)
	if status := w.send(tb, connection, broadcast.Subscribe{Action: subscribe, Ticket: ticket, From: from}); status !=
		http.StatusNoContent {
		tb.Fatalf("the subscribe answered %d", status)
	}
	return c
}

// @obligation AC-81
// @obligation AC-73
func TestAPIGatewayWebSocketPassesTheConformanceKit(t *testing.T) {
	w := newWorld(t)
	streamtest.Conform(t, streamtest.Driver{
		Name: w.driver.Name(), Every: w.driver.HeartbeatEvery(), Idle: w.driver.IdleLimit(), Clock: w.Clock,
		Append: w.Append, Body: w.Body, Follow: w.follow, Handed: w.Handed,
	})
	if w.api.unsigned != 0 {
		t.Fatalf("%d posts were not signed for execute-api", w.api.unsigned)
	}
}

func TestTicketsAndRouteMessages(t *testing.T) {
	w := newWorld(t)
	if _, status := w.ticket(t, "stranger", "r1"); status != http.StatusForbidden {
		t.Fatalf("a stranger's ticket answered %d", status)
	}
	if _, status := w.ticket(t, "owner", ""); status != http.StatusBadRequest {
		t.Fatalf("a ticket with no run answered %d", status)
	}
	ticket, _ := w.ticket(t, "owner", "r1")
	forged := ticket
	forged.Run = "r2"
	expired := ticket
	expired.Expires = time.Now().Add(-time.Minute).Unix()
	for name, c := range map[string]struct {
		connection string
		message    any
		status     int
	}{
		"no connection": {"", broadcast.Subscribe{Action: subscribe, Ticket: ticket}, http.StatusBadRequest},
		"forged run":    {"c1", broadcast.Subscribe{Action: subscribe, Ticket: forged}, http.StatusForbidden},
		"expired":       {"c1", broadcast.Subscribe{Action: subscribe, Ticket: expired}, http.StatusForbidden},
		"leave":         {"c1", broadcast.Subscribe{Action: "unsubscribe"}, http.StatusNoContent},
	} {
		if status := w.send(t, c.connection, c.message); status != c.status {
			t.Errorf("%s answered %d", name, status)
		}
	}
	if broadcast.New(broadcast.Config{}).Tickets(nil) == nil {
		t.Fatal("no handler")
	}
}

func TestAGoneConnectionIsForgottenAndAFailedReplayAnswered(t *testing.T) {
	w := newWorld(t)
	w.Log.Append("r3", events.Event{Type: events.TypeRunStarted})
	c := w.follow(t, "r3", 0)
	streamtest.Within(t, "the replay", func() bool { return len(c.Seen()) == 1 })
	w.api.mu.Lock()
	w.api.gone["conn-1"] = true
	w.api.mu.Unlock()
	ctx := context.Background()
	if err := w.driver.Publish(ctx, stream.Event{Run: "r3", Seq: 2}); err != nil {
		t.Fatalf("a gone connection gave %v", err)
	}
	if err := w.driver.Heartbeat(ctx, "r3"); err != nil {
		t.Fatal(err)
	}
	if err := w.driver.Publish(ctx, stream.Event{Run: "r3", Seq: 2, Body: json.RawMessage("{")}); err != nil {
		t.Fatal("a run with its connections forgotten posted anything")
	}
	ticket, _ := w.ticket(t, "owner", "r3")
	w.api.mu.Lock()
	w.api.gone["conn-9"] = false
	w.api.mu.Unlock()
	w.api.connect("conn-9", &streamtest.Collector{})
	if status := w.send(t, "conn-9", broadcast.Subscribe{Action: subscribe, Ticket: ticket}); status !=
		http.StatusNoContent {
		t.Fatalf("a good subscribe answered %d", status)
	}
	if err := w.driver.Publish(ctx, stream.Event{Run: "r3", Seq: 5, Body: json.RawMessage("{")}); err == nil {
		t.Fatal("a body that is not JSON was posted")
	}
}

type brokenLog struct{}

func (brokenLog) Events(string, int) ([]events.Event, error) { return nil, io.ErrUnexpectedEOF }

func TestAReplayThatCannotReadIsAnswered(t *testing.T) {
	driver := broadcast.New(broadcast.Config{Events: brokenLog{}, Secret: []byte("s")})
	if status := subscribeOnce(t, driver); status != http.StatusBadGateway {
		t.Fatalf("a replay that could not read answered %d", status)
	}
}

// subscribeOnce asks driver for a ticket to run r and subscribes connection c with it, giving the route's status.
func subscribeOnce(t *testing.T, driver *broadcast.Driver) int {
	t.Helper()
	tickets := driver.Tickets(func(*http.Request, string) bool { return true })
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader(`{"runId":"r"}`))
	answer := httptest.NewRecorder()
	tickets.ServeHTTP(answer, r)
	if answer.Code != http.StatusOK {
		return answer.Code
	}
	var ticket broadcast.Ticket
	_ = json.Unmarshal(answer.Body.Bytes(), &ticket)
	body, _ := json.Marshal(broadcast.Subscribe{Action: subscribe, Ticket: ticket})
	r = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader(string(body)))
	r.Header.Set(broadcast.ConnectionHeader, "c")
	answer = httptest.NewRecorder()
	driver.Messages().ServeHTTP(answer, r)
	return answer.Code
}

// bigLog holds one event too big to send inline.
type bigLog struct{}

func (bigLog) Events(string, int) ([]events.Event, error) {
	return []events.Event{{Type: events.TypeRunStarted, Seq: 1, StepName: strings.Repeat("x", stream.MaxInline)}}, nil
}

// TestATicketNeedsASecretAndABigReplayNeedsAStore answers a ticket asked of a driver with no secret as a server
// fault, and a replay of an event too big to send inline, with no store for its reference, as a gateway fault.
func TestATicketNeedsASecretAndABigReplayNeedsAStore(t *testing.T) {
	if status := subscribeOnce(t, broadcast.New(broadcast.Config{Events: bigLog{}})); status !=
		http.StatusInternalServerError {
		t.Fatalf("a ticket with no secret answered %d", status)
	}
	driver := broadcast.New(broadcast.Config{Events: bigLog{}, Secret: []byte("s")})
	if status := subscribeOnce(t, driver); status != http.StatusBadGateway {
		t.Fatalf("a big replay with no store answered %d", status)
	}
}
