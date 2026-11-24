//go:build dockerproofs

package pusher_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pusher"
	"github.com/baori-ai/baori/runtime/internal/stream/wsclient"
)

// wsClient is the shared WebSocket client with the proof's helpers: JSON text frames out and Pusher frames in.
type wsClient struct {
	conn *wsclient.Conn
}

func dial(t *testing.T, base, key string) *wsClient {
	t.Helper()
	address := "ws" + strings.TrimPrefix(base, "http") + "/app/" + key + "?protocol=7&client=baori-proof&version=1"
	conn, err := wsclient.Dial(t.Context(), address, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &wsClient{conn: conn}
}

func (s *wsClient) send(t *testing.T, v any) {
	t.Helper()
	data, _ := json.Marshal(v)
	if err := s.conn.WriteText(data); err != nil {
		t.Fatal(err)
	}
}

type wire struct {
	Event   string `json:"event"`
	Channel string `json:"channel"`
	Data    string `json:"data"`
}

func (s *wsClient) read(t *testing.T) wire {
	t.Helper()
	_ = s.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	frame, err := s.conn.Read()
	if err != nil {
		t.Fatal(err)
	}
	var w wire
	_ = json.Unmarshal(frame.Data, &w)
	return w
}

// The test values of the Soketi in docker/compose.streams.yaml.
const (
	soketiKey    = "baori-test-key"
	soketiSecret = "baori-test-secret" //nolint:gosec // a test value of a local container
)

func (s *wsClient) established(t *testing.T) string {
	t.Helper()
	said := s.read(t)
	var hello struct {
		SocketID string `json:"socket_id"`
	}
	if said.Event != "pusher:connection_established" || json.Unmarshal([]byte(said.Data), &hello) != nil {
		t.Fatalf("Soketi said %+v", said)
	}
	return hello.SocketID
}

// @obligation AC-83
func TestSoketi(t *testing.T) {
	base := os.Getenv("BAORI_TEST_SOKETI_URL")
	if base == "" {
		t.Fatal("set BAORI_TEST_SOKETI_URL to a Soketi from docker/compose.streams.yaml")
	}
	driver := pusher.New(pusher.Config{Host: base, AppID: "baori-test", Key: soketiKey, Secret: soketiSecret})
	client := dial(t, base, soketiKey)
	socketID := client.established(t)
	channel := pusher.Channel("soketi-run")
	auth := soketiKey + ":" + pusher.Signature(soketiSecret, socketID, channel)
	client.send(t, map[string]any{"event": "pusher:subscribe", "data": map[string]string{
		"channel": channel,
		"auth":    auth,
	}})
	if got := client.read(t); got.Event != "pusher_internal:subscription_succeeded" {
		t.Fatalf("the private subscription was refused: %+v", got)
	}
	ctx := context.Background()
	for seq := int64(1); seq <= 5; seq++ {
		body, _ := json.Marshal(map[string]any{"type": "STEP_FINISHED", "seq": seq})
		if err := driver.Publish(ctx, stream.Event{
			Run: "soketi-run", Seq: seq, Type: "STEP_FINISHED",
			Body: body,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for want := int64(1); want <= 5; {
		got := client.read(t)
		if got.Event != pusher.EventName {
			continue
		}
		var m pusher.Message
		if err := json.Unmarshal([]byte(got.Data), &m); err != nil || m.Seq != want || !strings.Contains(
			string(m.Body), "STEP_FINISHED") {
			t.Fatalf("event %d arrived as %+v", want, got)
		}
		want++
	}
}
