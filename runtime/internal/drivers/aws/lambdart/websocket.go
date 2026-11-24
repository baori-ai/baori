package lambdart

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/socketroute"
	"github.com/baori-ai/baori/runtime/internal/proxied"
)

// The WebSocket API route keys the bootstrap answers; any other route key is an event no handler knows.
const (
	routeConnect    = "$connect"
	routeDefault    = "$default"
	routeDisconnect = "$disconnect"
)

// routed says whether a WebSocket route key is one the bootstrap answers.
func routed(key string) bool {
	return key == routeConnect || key == routeDefault || key == routeDisconnect
}

// socketAnswer is what a WebSocket API route integration answers: a 2xx status keeps the connection or message.
type socketAnswer struct {
	StatusCode int `json:"statusCode"`
}

// socket answers a WebSocket API route event. $connect is accepted without calling the guard: the subscribe message
// carries the run's ticket, which the guard checks. $disconnect is answered and nothing is forwarded, since API Gateway
// delivers it only best effort and the broadcaster treats a gone connection as gone on its next post. A $default
// message is posted to the guard's broadcaster with the connection id from the requestContext alone, and its status is
// answered; a guard that cannot be reached gives 502, never 200.
func (l Loop) socket(ctx context.Context, next invoked) error {
	if next.event.Context.RouteKey != routeDefault {
		return l.socketAnswer(ctx, next.id, http.StatusOK)
	}
	bounded, cancel := l.bounded(ctx, next)
	defer cancel()
	req, err := next.event.message(bounded, l.Guard)
	if err != nil {
		return l.socketAnswer(ctx, next.id, http.StatusBadRequest)
	}
	resp, err := l.client().Do(req)
	if err != nil {
		return l.socketAnswer(ctx, next.id, http.StatusBadGateway)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return l.socketAnswer(ctx, next.id, resp.StatusCode)
}

func (l Loop) socketAnswer(ctx context.Context, id string, status int) error {
	raw, _ := json.Marshal(socketAnswer{StatusCode: status})
	return l.post(ctx, id, "/response", jsonType, raw, nil)
}

// message builds the guard request for a $default message: its body, decoded when flagged, posted to
// socketroute.MessagesPath with only the headers the bootstrap sets itself, the connection id from the requestContext
// and the caller's address from its identity. No header the client sent is passed on.
func (e event) message(ctx context.Context, guard string) (*http.Request, error) {
	body := e.Body
	if e.Base64 {
		decoded, err := base64.StdEncoding.DecodeString(e.Body)
		if err != nil {
			return nil, err
		}
		body = string(decoded)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, guard+socketroute.MessagesPath,
		strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set(socketroute.ConnectionHeader, e.Context.ConnectionID)
	req.Header.Set(proxied.Header, e.Context.Identity.SourceIP)
	return req, nil
}
