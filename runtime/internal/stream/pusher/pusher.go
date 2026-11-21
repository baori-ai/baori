// Package pusher is the Pusher protocol broadcaster, for Reverb, Pusher and Soketi alike: each event of a run is
// published by the HMAC-signed HTTP events call on the run's private channel, with the hub's seq unchanged, and the
// runtime signs each private channel subscription with the app secret only for a caller with permission on the run.
package pusher

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5" //nolint:gosec // the Pusher protocol names body_md5; it is a checksum, never a secret.
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/stream"
)

// The protocol defaults: the activity timeout a Pusher protocol server names in pusher:connection_established, and
// how long it waits for a pong before it closes a connection.
const (
	DefaultActivityTimeout = 120 * time.Second
	PongTimeout            = 30 * time.Second
)

// The event names a subscriber binds to on a run's channel.
const (
	EventName     = "baori.event"
	HeartbeatName = "baori.heartbeat"
	channelPrefix = "private-run-"
)

// Config is one Pusher protocol app: where its HTTP API is, its id, key and secret, and its activity timeout, zero
// for the protocol default.
type Config struct {
	Host            string
	AppID           string
	Key             string
	Secret          string
	ActivityTimeout time.Duration
	Client          *http.Client
	Now             func() time.Time
}

// Driver publishes runs on a Pusher protocol app.
type Driver struct {
	config Config
}

var _ stream.Broadcaster = (*Driver)(nil)

// New returns the driver of an app.
func New(config Config) *Driver {
	if config.ActivityTimeout <= 0 {
		config.ActivityTimeout = DefaultActivityTimeout
	}
	if config.Client == nil {
		config.Client = &http.Client{Timeout: 10 * time.Second}
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	config.Host = strings.TrimRight(config.Host, "/")
	return &Driver{config: config}
}

// Channel is the private channel of a run.
func Channel(runID string) string {
	return channelPrefix + runID
}

// Name names the driver.
func (d *Driver) Name() string { return "pusher" }

// HeartbeatEvery is the protocol's activity timeout, below its idle limit.
func (d *Driver) HeartbeatEvery() time.Duration { return d.config.ActivityTimeout }

// IdleLimit is how long a Pusher protocol server keeps a quiet connection: the activity timeout and the pong wait.
func (d *Driver) IdleLimit() time.Duration { return d.config.ActivityTimeout + PongTimeout }

// Message is the data of a published event: the run, the hub's seq, the event type and its reduced body.
type Message struct {
	Run  string          `json:"run"`
	Seq  int64           `json:"seq,omitempty"`
	Type string          `json:"type"`
	Body json.RawMessage `json:"body,omitempty"`
}

// Publish sends one event of a run on its channel.
func (d *Driver) Publish(ctx context.Context, e stream.Event) error {
	return d.trigger(ctx, EventName, Message{Run: e.Run, Seq: e.Seq, Type: e.Type, Body: e.Body})
}

// Heartbeat sends a heartbeat on a run's channel, so its subscribers see the stream is alive.
func (d *Driver) Heartbeat(ctx context.Context, run string) error {
	return d.trigger(ctx, HeartbeatName, Message{Run: run, Type: HeartbeatName})
}

func (d *Driver) trigger(ctx context.Context, name string, m Message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("pusher: encoding event %d of run %s: %w", m.Seq, m.Run, err)
	}
	body, _ := json.Marshal(map[string]any{"name": name, "channels": []string{Channel(m.Run)}, "data": string(data)})
	path := "/apps/" + d.config.AppID + "/events"
	query := Sign(d.config.Key, d.config.Secret, http.MethodPost, path, body, d.config.Now())
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.config.Host+path+"?"+query,
		bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("pusher: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := d.config.Client.Do(request)
	if err != nil {
		return fmt.Errorf("pusher: publishing event %d of run %s: %w", m.Seq, m.Run, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		said, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return fmt.Errorf("pusher: publishing event %d of run %s answered %d: %s", m.Seq, m.Run,
			response.StatusCode, said)
	}
	return nil
}

// Sign gives the signed query of a Pusher protocol HTTP call: auth_key, auth_timestamp, auth_version, body_md5 and
// auth_signature, the hex HMAC-SHA256 of the method, path and sorted query with the app secret.
func Sign(key, secret, method, path string, body []byte, now time.Time) string {
	sum := md5.Sum(body) //nolint:gosec // see the import.
	values := url.Values{
		"auth_key": {key}, "auth_timestamp": {strconv.FormatInt(now.Unix(), 10)}, "auth_version": {"1.0"},
		"body_md5": {hex.EncodeToString(sum[:])},
	}
	query := Canonical(values)
	signature := mac(secret, method+"\n"+path+"\n"+query)
	return query + "&auth_signature=" + signature
}

// Canonical is a query as the protocol signs it: lowercase names in order, each name=value joined by &, unescaped.
func Canonical(values url.Values) string {
	names := slices.Sorted(func(yield func(string) bool) {
		for name := range values {
			if name != "auth_signature" && !yield(strings.ToLower(name)) {
				return
			}
		}
	})
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+values.Get(name))
	}
	return strings.Join(parts, "&")
}

func mac(secret, text string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(text))
	return hex.EncodeToString(h.Sum(nil))
}
