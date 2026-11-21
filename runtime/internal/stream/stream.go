// Package stream is the seam every live-update driver sits behind: one Event shape numbered by the hub, one
// Broadcaster interface for SSE, the Pusher protocol and WebSocket publishers, and the reference rule that keeps any
// body over MaxInline out of the stream.
package stream

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
)

// MaxInline is the largest event body sent inline, in bytes, on every driver alike: below the Pusher 10 KB and the
// WebSocket 32 KB message limits. A larger body is sent as a reference.
const MaxInline = 8192

// RefMediaType is the media type of a referenced event body.
const RefMediaType = "application/json"

// maxKept is the largest top-level scalar a reduced body keeps beside its reference.
const maxKept = 256

// Event is one event of a run as the hub numbered it; Body has already passed the reference rule.
type Event struct {
	Run  string
	Seq  int64
	Type string
	Body json.RawMessage
}

// Broadcaster publishes a run's events and keeps its subscribers alive. Every driver keeps the hub's seq unchanged.
type Broadcaster interface {
	Name() string
	Publish(ctx context.Context, e Event) error
	Heartbeat(ctx context.Context, run string) error
}

// RefStore keeps a body taken out of the stream, by run and its sha256, so the reference's href can serve it.
type RefStore interface {
	PutRef(run string, seq int64, sha256 string, body []byte) error
}

// Reference is the frozen reference shape an event carries in place of a large body.
type Reference struct {
	Href      string `json:"href"`
	Bytes     int    `json:"bytes"`
	SHA256    string `json:"sha256"`
	MediaType string `json:"mediaType"`
}

// RefPath is where the body of a run's reference is served: /api/runs/{runId}/refs/{sha256}.
func RefPath(run, sum string) string {
	return "/api/runs/" + url.PathEscape(run) + "/refs/" + sum
}

// Reduce gives back body when it fits MaxInline. A larger body is kept in store and replaced by its small top-level
// scalars, such as type, runId and timestamp, and a ref property naming where the whole body is served.
func Reduce(run string, seq int64, body json.RawMessage, store RefStore) (json.RawMessage, error) {
	if len(body) <= MaxInline {
		return body, nil
	}
	if store == nil {
		return nil, fmt.Errorf("stream: event %d of run %s is %d bytes and there is no store for its reference",
			seq, run, len(body))
	}
	digest := sha256.Sum256(body)
	sum := hex.EncodeToString(digest[:])
	if err := store.PutRef(run, seq, sum, body); err != nil {
		return nil, fmt.Errorf("stream: keeping event %d of run %s: %w", seq, run, err)
	}
	reduced := map[string]json.RawMessage{}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) == nil {
		for name, value := range fields {
			if scalar(value) {
				reduced[name] = value
			}
		}
	}
	ref := Reference{Href: RefPath(run, sum), Bytes: len(body), SHA256: sum, MediaType: RefMediaType}
	reduced["ref"], _ = json.Marshal(ref)
	return json.Marshal(reduced)
}

func scalar(value json.RawMessage) bool {
	return len(value) <= maxKept && value[0] != '{' && value[0] != '['
}
