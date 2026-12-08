package broadcast

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/socketroute"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pages"
)

// The addresses the handlers are mounted at: where a caller asks a subscribe ticket over HTTPS, and where the
// WebSocket API's integration posts each connection's route message, its connection id in ConnectionHeader.
const (
	TicketPattern    = "POST /api/streams/websocket/ticket"
	MessagePattern   = "POST " + socketroute.MessagesPath
	ConnectionHeader = socketroute.ConnectionHeader
	ticketLife       = 5 * time.Minute
	errorKey         = "error"
	actionSubscribe  = "subscribe"
	noSecret         = "the stream has no ticket secret; set the WebSocket API's ticket secret and ask again"
)

// Allow says whether the caller of a request may read a run, the check the event stream makes.
type Allow func(r *http.Request, runID string) bool

// Ticket is a run's subscribe ticket: the run, when it expires, and the HMAC of both with the driver's secret.
type Ticket struct {
	Run     string `json:"runId"`
	Expires int64  `json:"expires"`
	Mac     string `json:"ticket"`
}

// mac is the mac job (HMAC-SHA256) of the run and expiry under the driver's secret, byte-identical to the ticket it
// always was. A secret the job refuses, an empty one, gives "", which signs and opens no ticket.
func (d *Driver) mac(run string, expires int64) string {
	stamp, err := cryptojob.MAC(cryptojob.RawSecret(d.config.Secret), []byte(run+":"+strconv.FormatInt(expires, 10)))
	if err != nil {
		return ""
	}
	return hex.EncodeToString(stamp)
}

// Tickets signs a subscribe ticket for a run, only for a caller with permission on that run.
func (d *Driver) Tickets(allow Allow) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var asked struct {
			Run string `json:"runId"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&asked) != nil || asked.Run == "" {
			answer(w, http.StatusBadRequest, map[string]string{errorKey: "a ticket names the runId it subscribes to"})
			return
		}
		if allow == nil || !allow(r, asked.Run) {
			answer(w, http.StatusForbidden, map[string]string{errorKey: "this caller may not read this run"})
			return
		}
		expires := d.config.Now().Add(ticketLife).Unix()
		mac := d.mac(asked.Run, expires)
		if mac == "" {
			answer(w, http.StatusInternalServerError, map[string]string{errorKey: noSecret})
			return
		}
		answer(w, http.StatusOK, Ticket{Run: asked.Run, Expires: expires, Mac: mac})
	})
}

// Subscribe is a connection's route message: subscribe to a run from the seq after the last one shown, with its
// ticket, or leave.
type Subscribe struct {
	Action string `json:"action"`
	Ticket
	From int `json:"from"`
}

// Messages takes the route messages of the WebSocket API. A subscribe with a valid ticket registers the connection
// before it replays from the seq asked, in pages, so no event falls between; a duplicate the client drops by seq.
func (d *Driver) Messages() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connection := r.Header.Get(ConnectionHeader)
		var m Subscribe
		if connection == "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&m) != nil {
			answer(w, http.StatusBadRequest, map[string]string{errorKey: "a route message names its connection"})
			return
		}
		if m.Action != actionSubscribe {
			d.Forget(connection)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		want := d.mac(m.Run, m.Expires)
		if m.Expires < d.config.Now().Unix() || want == "" || subtle.ConstantTimeCompare([]byte(m.Mac), []byte(want)) != 1 {
			answer(w, http.StatusForbidden, map[string]string{errorKey: "the ticket is not valid for this run"})
			return
		}
		d.subscribe(m.Run, connection)
		if err := d.replay(r.Context(), connection, m.Run, max(m.From, 0)); err != nil {
			answer(w, http.StatusBadGateway, map[string]string{errorKey: err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func (d *Driver) replay(ctx context.Context, connection, run string, from int) error {
	for {
		page, err := pages.Read(d.config.Events, run, from)
		if err != nil {
			return fmt.Errorf("broadcast: reading run %s: %w", run, err)
		}
		for _, e := range page {
			body, _ := json.Marshal(e)
			reduced, err := stream.Reduce(run, int64(e.Seq), body, d.config.Refs)
			if err != nil {
				return err
			}
			if err := d.postTo(ctx, connection, Message{
				Run: run, Seq: int64(e.Seq), Type: e.Type,
				Body: reduced,
			}); err != nil {
				return err
			}
			from = e.Seq + 1
		}
		if !pages.Full(page) {
			return nil
		}
	}
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
