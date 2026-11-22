// Package inputs is the door of POST /api/brain/inputs/{connection}: a connection the Brain's settings name as an
// input posts its events here, the signature is checked with the connection's own webhook verifier, and the events are
// queued as happenings without starting a run and counted on the front desk for the next intake tick. A delivery whose
// signature does not verify is refused and queues nothing. An answer carries counts only.
package inputs

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// Pattern is the route inputs serve.
const Pattern = "POST /api/brain/inputs/{connection}"

// keyError is the field every refusal answers in.
const keyError = "error"

// MaxBody is the largest delivery read, in bytes.
const MaxBody = 1 << 20

// Receiver checks a webhook delivery as the guard's door does: rate limit, signature and delivery id.
type Receiver interface {
	Receive(delivery door.Delivery) door.Received
}

// Deps is what the handler runs over. Picture should seal personal keys, so the queue never holds a value.
type Deps struct {
	Receiver Receiver
	// Route gives the webhook route of a connection, and false for one the project does not have.
	Route    func(connection string) (entries.Route, bool)
	Settings brain.Settings
	Picture  brain.Picture
	Desk     frontdesk.Desk
	Tenant   string
	Env      func(string) string
	Now      func() time.Time
}

type answer struct {
	Queued    int `json:"queued"`
	Duplicate int `json:"duplicate"`
	Ignored   int `json:"ignored"`
}

func say(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Handler serves Pattern.
func Handler(d Deps) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connection := r.PathValue("connection")
		at := slices.IndexFunc(d.Settings.Inputs, func(in brain.Input) bool { return in.Connection == connection })
		route, routed := d.Route(connection)
		if at < 0 || !routed {
			say(w, http.StatusNotFound, map[string]string{keyError: "the Brain files no events of that connection"})
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
		if err != nil {
			say(w, http.StatusRequestEntityTooLarge, map[string]string{keyError: "the delivery is too large"})
			return
		}
		received := d.Receiver.Receive(door.Delivery{
			Route: route, Header: r.Header, Body: body, Now: d.Now(), Env: d.Env, Request: r,
		})
		if !received.Passed() {
			say(w, received.Status, map[string]string{keyError: received.Sentence})
			return
		}
		d.queue(w, r, d.Settings.Inputs[at], received)
	})
}

func (d Deps) queue(w http.ResponseWriter, r *http.Request, in brain.Input, received door.Received) {
	ctx := r.Context()
	happenings, ignored := d.happenings(in, received.Input)
	err := picture.Count(ctx, d.Desk, d.Tenant, int64(len(happenings)), d.Now())
	queued := 0
	if err == nil {
		queued, err = d.Picture.Queue(ctx, d.Tenant, happenings)
	}
	if err == nil {
		err = picture.Count(ctx, d.Desk, d.Tenant, -int64(len(happenings)-queued), d.Now())
	}
	if err != nil {
		say(w, http.StatusServiceUnavailable, map[string]string{keyError: "the events could not be queued, send them again"})
		return
	}
	say(w, http.StatusAccepted, answer{Queued: queued, Duplicate: len(happenings) - queued, Ignored: ignored})
}

func (d Deps) happenings(in brain.Input, body any) ([]brain.Happening, int) {
	items := []any{body}
	if fields, isObject := body.(map[string]any); isObject {
		if listed, isList := fields["events"].([]any); isList {
			items = listed
		}
	}
	kept, ignored := []brain.Happening{}, 0
	for _, item := range items {
		h, ok := d.happening(in, item)
		if !ok {
			ignored++
			continue
		}
		kept = append(kept, h)
	}
	return kept, ignored
}

func (d Deps) happening(in brain.Input, item any) (brain.Happening, bool) {
	var wire picture.WireHappening
	raw, _ := json.Marshal(item)
	if json.Unmarshal(raw, &wire) != nil {
		return brain.Happening{}, false
	}
	if wire.SourceID == "" {
		wire.SourceID = wire.ID
	}
	if wire.SourceID == "" || !slices.Contains(in.Events, wire.What) {
		return brain.Happening{}, false
	}
	h := wire.Happening()
	h.ID, h.Tool = "", in.Tool
	if h.At.IsZero() {
		h.At = d.Now()
	}
	if h.FromKind == "" {
		h.FromKind, h.FromName = brain.FromTool, in.Connection
	}
	return h, true
}
