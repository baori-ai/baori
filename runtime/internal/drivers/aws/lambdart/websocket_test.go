package lambdart_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/broadcast"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/socketroute"
	"github.com/baori-ai/baori/runtime/internal/proxied"
)

// The WebSocket API's route keys and event types, written out again so the tests check the wire.
const (
	routeConnect    = "$connect"
	routeDefault    = "$default"
	routeDisconnect = "$disconnect"
	messagesPath    = "/api/streams/websocket/messages"
	connectionName  = "X-Baori-Connection-Id"
)

// socketEvent is an API Gateway WebSocket route event: no version, an event type, a route key and a connection id.
func socketEvent(t *testing.T, route, connection string, change func(map[string]any)) string {
	t.Helper()
	types := map[string]string{routeConnect: "CONNECT", routeDefault: "MESSAGE", routeDisconnect: "DISCONNECT"}
	e := map[string]any{
		"requestContext": map[string]any{
			"routeKey": route, "eventType": types[route], "connectionId": connection, "stage": "live",
			fieldDomain: "ws123.execute-api.eu-west-3.amazonaws.com",
			"identity":  map[string]string{fieldSource: sourceIP},
		},
		"isBase64Encoded": false,
	}
	if route == routeDefault {
		e["body"] = `{"action":"subscribe","runId":"run_1"}`
	}
	if change != nil {
		change(e)
	}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// posted is one message the fake broadcaster got.
type posted struct {
	path, connection, caller, body string
}

// broadcaster is a fake guard that records every message and answers status.
func broadcaster(status int) (func(http.ResponseWriter, *http.Request), func() []posted) {
	var mu sync.Mutex
	var got []posted
	handler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, posted{r.URL.Path, r.Header.Get(connectionName), r.Header.Get(proxied.Header), string(body)})
		mu.Unlock()
		w.WriteHeader(status)
	}
	return handler, func() []posted {
		mu.Lock()
		defer mu.Unlock()
		return append([]posted(nil), got...)
	}
}

func socketStatus(t *testing.T, a answer) int {
	t.Helper()
	var r struct {
		StatusCode int `json:"statusCode"`
	}
	if a.kind != kindReply || a.streamed || json.Unmarshal(a.raw, &r) != nil {
		t.Fatalf("the route answer is not one buffered JSON answer: %+v %s", a, a.raw)
	}
	return r.StatusCode
}

// @obligation AC-15
// Covers AC-15
func TestWebSocketAC15ConnectAnswers200WithoutCallingTheGuard(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "c", event: socketEvent(t, routeConnect, "conn-1", nil)})
	once(t, loop(api, g))
	if status := socketStatus(t, api.answered("c")); status != http.StatusOK {
		t.Fatalf("$connect got %d", status)
	}
}

// @obligation AC-14
// Covers AC-14
func TestWebSocketAC14DefaultPostsTheBodyToTheMessagesRouteWithTheConnectionID(t *testing.T) {
	handler, got := broadcaster(http.StatusNoContent)
	api := newFakeAPI(t, queued{id: "d", event: socketEvent(t, routeDefault, "conn-1", nil)})
	once(t, loop(api, guard(t, handler)))
	if status := socketStatus(t, api.answered("d")); status != http.StatusNoContent {
		t.Fatalf("$default got %d", status)
	}
	want := posted{messagesPath, "conn-1", sourceIP, `{"action":"subscribe","runId":"run_1"}`}
	if all := got(); len(all) != 1 || all[0] != want {
		t.Fatalf("the guard got %+v", all)
	}
}

// @obligation AC-16
// Covers AC-16
func TestWebSocketAC16AClientSentConnectionHeaderIsNeverPassedOn(t *testing.T) {
	handler, got := broadcaster(http.StatusNoContent)
	api := newFakeAPI(t, queued{id: "h", event: socketEvent(t, routeDefault, "conn-real", func(e map[string]any) {
		e["headers"] = map[string]string{connectionName: "conn-forged", proxied.Header: "127.0.0.1"}
	})})
	once(t, loop(api, guard(t, handler)))
	if all := got(); len(all) != 1 || all[0].connection != "conn-real" || all[0].caller != sourceIP {
		t.Fatalf("the guard got %+v", all)
	}
}

// @obligation AC-17 AC-18
// Covers AC-17
// Covers AC-18
func TestWebSocketAC17AC18TheGuardsRefusalOrA502IsAnsweredNever200(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusBadRequest, http.StatusInternalServerError} {
		handler, _ := broadcaster(status)
		api := newFakeAPI(t, queued{id: "r", event: socketEvent(t, routeDefault, "conn-1", nil)})
		once(t, loop(api, guard(t, handler)))
		if got := socketStatus(t, api.answered("r")); got != status {
			t.Fatalf("a guard answering %d gave %d", status, got)
		}
	}
	closed := guard(t, func(http.ResponseWriter, *http.Request) {})
	closed.Close()
	api := newFakeAPI(t, queued{id: "gone", event: socketEvent(t, routeDefault, "conn-1", nil)})
	once(t, loop(api, closed))
	if got := socketStatus(t, api.answered("gone")); got != http.StatusBadGateway {
		t.Fatalf("an unreachable guard gave %d", got)
	}
}

// @obligation AC-19
// Covers AC-19
func TestWebSocketAC19DisconnectAnswers200AndForwardsNothing(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "x", event: socketEvent(t, routeDisconnect, "conn-1", nil)})
	once(t, loop(api, g))
	if status := socketStatus(t, api.answered("x")); status != http.StatusOK {
		t.Fatalf("$disconnect got %d", status)
	}
}

// @obligation AC-20
// Covers AC-20
func TestWebSocketAC20ABrowserThatConnectsSendsDisconnectsAndReconnectsKeepsEachConnectionApart(t *testing.T) {
	handler, got := broadcaster(http.StatusNoContent)
	encoded := func(e map[string]any) {
		e["body"], e["isBase64Encoded"] = base64.StdEncoding.EncodeToString([]byte(`{"action":"subscribe"}`)), true
	}
	api := newFakeAPI(t,
		queued{id: "1", event: socketEvent(t, routeConnect, "first", nil)},
		queued{id: "2", event: socketEvent(t, routeDefault, "first", encoded)},
		queued{id: "3", event: socketEvent(t, routeDisconnect, "first", nil)},
		queued{id: "4", event: socketEvent(t, routeConnect, "second", nil)},
		queued{id: "5", event: socketEvent(t, routeDefault, "second", nil)},
	)
	l := loop(api, guard(t, handler))
	for range 5 {
		once(t, l)
	}
	all := got()
	if len(all) != 2 || all[0].connection != "first" || all[0].body != `{"action":"subscribe"}` ||
		all[1].connection != "second" {
		t.Fatalf("the guard got %+v", all)
	}
}

func TestWebSocketARouteKeyNobodyKnowsIsAnUnknownEvent(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "k", event: socketEvent(t, "sendmessage", "conn-1", func(e map[string]any) {
		e["requestContext"].(map[string]any)["eventType"] = "MESSAGE"
	})})
	once(t, loop(api, g))
	if a := api.answered("k"); a.kind != kindError || a.errorType != "Baori.UnknownEvent" {
		t.Fatalf("an unknown route key got %+v", a)
	}
}

func TestWebSocketTheBroadcasterAndTheEntryPointShareOneContract(t *testing.T) {
	if broadcast.MessagePattern != "POST "+socketroute.MessagesPath || socketroute.MessagesPath != messagesPath ||
		broadcast.ConnectionHeader != socketroute.ConnectionHeader || socketroute.ConnectionHeader != connectionName {
		t.Fatalf("the broadcaster mounts %q reading %q", broadcast.MessagePattern, broadcast.ConnectionHeader)
	}
}
