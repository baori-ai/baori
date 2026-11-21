package pusher_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pusher"
	"github.com/baori-ai/baori/runtime/internal/stream/relay"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

const (
	owner  = "owner"
	socket = "123.456"
	appID  = "app-1"
	appKey = "key-1"
	secret = "secret-1"
)

// app is a Pusher protocol server's HTTP API: it checks each call's signature and hands each event to the
// collectors subscribed to its channel.
type app struct {
	mu    sync.Mutex
	subs  map[string][]*streamtest.Collector
	calls int
	bad   int
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	query := r.URL.Query()
	want := pusher.Sign(appKey, secret, r.Method, r.URL.Path, body, time.Unix(mustInt(query.Get("auth_timestamp")), 0))
	got := pusher.Canonical(query) + "&auth_signature=" + query.Get("auth_signature")
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls++
	if r.URL.Path != "/apps/"+appID+"/events" || got != want {
		a.bad++
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	var call struct {
		Name     string   `json:"name"`
		Channels []string `json:"channels"`
		Data     string   `json:"data"`
	}
	var m pusher.Message
	if json.Unmarshal(body, &call) != nil || json.Unmarshal([]byte(call.Data), &m) != nil || len(call.Data) > 10240 {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	for _, c := range a.subs[call.Channels[0]] {
		if call.Name == pusher.HeartbeatName {
			c.Beat()
		} else {
			c.Add(stream.Event{Run: m.Run, Seq: m.Seq, Type: m.Type, Body: m.Body})
		}
	}
	_, _ = w.Write([]byte("{}"))
}

func (a *app) subscribe(channel string, c *streamtest.Collector) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.subs[channel] = append(a.subs[channel], c)
}

func (a *app) counted() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls, a.bad
}

func mustInt(text string) int64 {
	var n int64
	for _, r := range text {
		n = n*10 + int64(r-'0')
	}
	return n
}

func newApp(t *testing.T) (*app, *pusher.Driver) {
	t.Helper()
	a := &app{subs: map[string][]*streamtest.Collector{}}
	server := httptest.NewServer(a)
	t.Cleanup(server.Close)
	return a, pusher.New(pusher.Config{Host: server.URL + "/", AppID: appID, Key: appKey, Secret: secret})
}

// @obligation AC-81
// @obligation AC-73
func TestPusherPassesTheConformanceKit(t *testing.T) {
	a, driver := newApp(t)
	w := streamtest.NewWorld(t, driver)
	streamtest.Conform(t, streamtest.Driver{
		Name: driver.Name(), Every: driver.HeartbeatEvery(), Idle: driver.IdleLimit(), Clock: w.Clock,
		Append: w.Append, Body: w.Body, Handed: w.Handed,
		Follow: func(tb testing.TB, runID string, from int) streamtest.Client {
			tb.Helper()
			c := &streamtest.Collector{From: int64(from)}
			a.subscribe(pusher.Channel(runID), c)
			w.Replay(tb, runID, from, c)
			return c
		},
	})
	if _, bad := a.counted(); bad != 0 {
		t.Fatalf("%d calls were not signed right", bad)
	}
}

// @obligation AC-75
func TestForwardsBatches(t *testing.T) {
	a, driver := newApp(t)
	w := streamtest.NewWorld(t, driver)
	for _, token := range strings.Fields("each token of a long model answer arrives on its own") {
		w.Hub.Text("run-b", events.Custom(events.NameModelText, map[string]any{"delta": token}))
	}
	streamtest.Within(t, "the ticker asleep", func() bool { return w.Clock.Sleeping() > 0 })
	w.Clock.Advance(relay.Window)
	streamtest.Within(t, "one publish", func() bool { calls, _ := a.counted(); return calls == 1 })
	w.Hub.Text("run-b", events.Custom(events.NameModelText, map[string]any{"delta": "more"}))
	streamtest.Within(t, "the ticker asleep", func() bool { return w.Clock.Sleeping() > 0 })
	w.Clock.Advance(relay.Window / 2)
	if calls, _ := a.counted(); calls != 1 {
		t.Fatalf("text was forwarded before its 100 ms window passed: %d calls", calls)
	}
	w.Clock.Advance(relay.Window / 2)
	streamtest.Within(t, "the second batch", func() bool { calls, _ := a.counted(); return calls == 2 })
}

func authCall(t *testing.T, h http.Handler, who, socket, channel string) *httptest.ResponseRecorder {
	t.Helper()
	form := url.Values{"socket_id": {socket}, "channel_name": {channel}}
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/streams/pusher/auth",
		strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Who", who)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// @obligation AC-77
func TestPrivateChannelAuthPerRun(t *testing.T) {
	_, driver := newApp(t)
	h := driver.Auth(func(r *http.Request, runID string) bool { return r.Header.Get("X-Who") == owner && runID == "r1" })
	answer := authCall(t, h, owner, socket, pusher.Channel("r1"))
	var signed struct {
		Auth string `json:"auth"`
	}
	if answer.Code != http.StatusOK || json.Unmarshal(answer.Body.Bytes(), &signed) != nil ||
		signed.Auth != appKey+":"+pusher.Signature(secret, socket, "private-run-r1") {
		t.Fatalf("the owner's auth was %d %s", answer.Code, answer.Body)
	}
	for _, c := range []struct {
		who, socket, channel string
		status               int
	}{
		{"stranger", socket, pusher.Channel("r1"), http.StatusForbidden},
		{owner, socket, pusher.Channel("r2"), http.StatusForbidden},
		{owner, "nope", pusher.Channel("r1"), http.StatusBadRequest},
		{owner, socket, "presence-run-r1", http.StatusBadRequest},
		{owner, socket, "private-run-", http.StatusBadRequest},
	} {
		if got := authCall(t, h, c.who, c.socket, c.channel); got.Code != c.status {
			t.Errorf("%+v answered %d", c, got.Code)
		}
	}
	if got := authCall(t, driver.Auth(nil), owner, "1.2", pusher.Channel("r1")); got.Code != http.StatusForbidden {
		t.Fatalf("an auth with no check answered %d", got.Code)
	}
}

func TestPublishFailuresAreReturned(t *testing.T) {
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "over quota", http.StatusPaymentRequired)
	}))
	defer refusing.Close()
	ctx := context.Background()
	driver := pusher.New(pusher.Config{Host: refusing.URL, AppID: appID, Key: appKey, Secret: secret})
	if err := driver.Heartbeat(ctx, "r"); err == nil || !strings.Contains(err.Error(), "402") {
		t.Fatalf("a refused publish gave %v", err)
	}
	if err := driver.Publish(ctx, stream.Event{Run: "r", Seq: 1, Body: json.RawMessage("{")}); err == nil {
		t.Fatal("a body that is not JSON was published")
	}
	gone := pusher.New(pusher.Config{Host: "http://127.0.0.1:1", AppID: appID})
	if err := gone.Publish(ctx, stream.Event{Run: "r", Seq: 1}); err == nil {
		t.Fatal("a publish to no server gave no error")
	}
	bad := pusher.New(pusher.Config{Host: "http://bad host", AppID: appID})
	if err := bad.Publish(ctx, stream.Event{Run: "r", Seq: 1}); err == nil {
		t.Fatal("a bad host gave no error")
	}
	if pusher.New(pusher.Config{ActivityTimeout: time.Minute}).IdleLimit() != time.Minute+pusher.PongTimeout {
		t.Fatal("the idle limit is not the activity timeout and the pong wait")
	}
}
