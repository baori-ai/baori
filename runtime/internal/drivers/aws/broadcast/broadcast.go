// Package broadcast is the API Gateway WebSocket broadcaster: each event of a run is posted to every connection
// subscribed to the run through the management API's post-to-connection, signed with Signature Version 4 through the
// endpoint seam, with the hub's seq unchanged. A connection is subscribed only with a ticket the runtime signed for
// a caller with permission on the run, and is replayed what it missed from the seq it resumes at.
package broadcast

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pages"
)

// The API Gateway WebSocket limits: a connection idle for 10 minutes is closed, and every connection is closed at 2
// hours, so the heartbeat goes every 5 minutes and the client reconnects and resumes before or at the 2 hours.
const (
	Heartbeat = 5 * time.Minute
	Idle      = 10 * time.Minute
	MaxAge    = 2 * time.Hour
)

// TypeHeartbeat is the type of a heartbeat message.
const TypeHeartbeat = "heartbeat"

// Config is one WebSocket API: the management API client, its stage, the run database a subscriber is replayed
// from, where the reference rule keeps a large body, and the secret subscribe tickets are signed with.
type Config struct {
	Client *call.Client
	Stage  string
	Events pages.Reader
	Refs   stream.RefStore
	Secret []byte
	Now    func() time.Time
}

// Driver posts runs to their subscribed connections.
type Driver struct {
	config Config
	mu     sync.Mutex
	subs   map[string]map[string]struct{}
}

var _ stream.Broadcaster = (*Driver)(nil)

// New returns the driver of a WebSocket API. Its client's host is <api-id>.execute-api and its service execute-api.
func New(config Config) *Driver {
	if config.Now == nil {
		config.Now = time.Now
	}
	return &Driver{config: config, subs: map[string]map[string]struct{}{}}
}

// Name names the driver.
func (d *Driver) Name() string { return "apigateway-websocket" }

// HeartbeatEvery is 5 minutes, below the 10 minute idle limit.
func (d *Driver) HeartbeatEvery() time.Duration { return Heartbeat }

// IdleLimit is the 10 minutes API Gateway keeps an idle connection.
func (d *Driver) IdleLimit() time.Duration { return Idle }

// Message is what a connection is posted: the run, the hub's seq, the event type and its reduced body.
type Message struct {
	Run  string          `json:"run"`
	Seq  int64           `json:"seq,omitempty"`
	Type string          `json:"type"`
	Body json.RawMessage `json:"body,omitempty"`
}

func (d *Driver) connections(run string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	found := make([]string, 0, len(d.subs[run]))
	for connection := range d.subs[run] {
		found = append(found, connection)
	}
	return found
}

func (d *Driver) subscribe(run, connection string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.subs[run] == nil {
		d.subs[run] = map[string]struct{}{}
	}
	d.subs[run][connection] = struct{}{}
}

// Forget drops a connection from every run, as on $disconnect or when API Gateway says it is gone.
func (d *Driver) Forget(connection string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for run, connections := range d.subs {
		delete(connections, connection)
		if len(connections) == 0 {
			delete(d.subs, run)
		}
	}
}

// Publish posts one event of a run to each of its connections.
func (d *Driver) Publish(ctx context.Context, e stream.Event) error {
	return d.post(ctx, Message{Run: e.Run, Seq: e.Seq, Type: e.Type, Body: e.Body})
}

// Heartbeat posts a heartbeat to each connection of a run, so API Gateway never sees it idle for 10 minutes.
func (d *Driver) Heartbeat(ctx context.Context, run string) error {
	return d.post(ctx, Message{Run: run, Type: TypeHeartbeat})
}

func (d *Driver) post(ctx context.Context, m Message) error {
	var failed []error
	for _, connection := range d.connections(m.Run) {
		failed = append(failed, d.postTo(ctx, connection, m))
	}
	return errors.Join(failed...)
}

func (d *Driver) postTo(ctx context.Context, connection string, m Message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("broadcast: encoding event %d of run %s: %w", m.Seq, m.Run, err)
	}
	path := "/" + url.PathEscape(d.config.Stage) + "/@connections/" + url.PathEscape(connection)
	_, err = d.config.Client.Do(ctx, call.Request{Method: http.MethodPost, Path: path, Body: data})
	if call.IsStatus(err, http.StatusGone) {
		d.Forget(connection)
		return nil
	}
	return err
}
