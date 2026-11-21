//go:build dockerproofs

package pusher_test

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pusher"
)

// wsClient is the smallest WebSocket client the proof needs: text frames out, masked, and text frames in.
type wsClient struct {
	conn   net.Conn
	reader *bufio.Reader
}

func dial(t *testing.T, base, key string) *wsClient {
	t.Helper()
	address, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(t.Context(), "tcp", address.Host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	_, err = io.WriteString(conn, "GET /app/"+key+"?protocol=7&client=baori-proof&version=1 HTTP/1.1\r\nHost: "+
		address.Host+"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\n"+
		"Sec-WebSocket-Key: "+base64.StdEncoding.EncodeToString(nonce)+"\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	s := &wsClient{conn: conn, reader: bufio.NewReader(conn)}
	response, err := http.ReadResponse(s.reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("the upgrade answered %d", response.StatusCode)
	}
	return s
}

func (s *wsClient) send(t *testing.T, v any) {
	t.Helper()
	data, _ := json.Marshal(v)
	size := uint16(min(len(data), 0xffff))
	frame := []byte{0x81, 0x80 | 126}
	frame = binary.BigEndian.AppendUint16(frame, size)
	mask := []byte{1, 2, 3, 4}
	frame = append(frame, mask...)
	for i, b := range data {
		frame = append(frame, b^mask[i%4])
	}
	if _, err := s.conn.Write(frame); err != nil {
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
	head := make([]byte, 2)
	if _, err := io.ReadFull(s.reader, head); err != nil {
		t.Fatal(err)
	}
	size := uint64(head[1] & 0x7f)
	switch size {
	case 126:
		long := make([]byte, 2)
		_, _ = io.ReadFull(s.reader, long)
		size = uint64(binary.BigEndian.Uint16(long))
	case 127:
		long := make([]byte, 8)
		_, _ = io.ReadFull(s.reader, long)
		size = binary.BigEndian.Uint64(long)
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(s.reader, payload); err != nil {
		t.Fatal(err)
	}
	var w wire
	_ = json.Unmarshal(payload, &w)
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
