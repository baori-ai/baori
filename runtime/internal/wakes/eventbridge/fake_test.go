package eventbridge_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

const (
	accessKey  = "AKIDWAKESEXAMPLE"
	secretKey  = "wakes/secret/K7MDENG+bPxRfiCYEXAMPLEKEY" //nolint:gosec // a test key that signs only for the fake
	tokenValue = "FQoGZXIvYXdzEXAMPLESESSIONTOKEN"         //nolint:gosec // a test token the fake never checks
	region     = "eu-west-1"
	group      = "baori-wakes-test"
	targetARN  = "arn:aws:lambda:eu-west-1:123456789012:function:guard-wake"
	roleARN    = "arn:aws:iam::123456789012:role/baori-wakes"
)

// answer is one scripted answer of the fake, ahead of its own schedule book.
type answer struct {
	status int
	code   string
}

// fake is EventBridge Scheduler in a test: it checks each request's signature, keeps the schedules it is given by
// name, answers 409 to a create of a name it holds and 404 to a delete of one it does not, and plays scripted
// answers first.
type fake struct {
	mu        sync.Mutex
	server    *httptest.Server
	seen      []vendortest.Seen
	schedules map[string]map[string]any
	script    []answer
}

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{schedules: map[string]map[string]any{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	seen := vendortest.Seen{
		Method: r.Method, Host: r.Host, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: body,
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, seen)
	check := vendortest.SigV4{AccessKey: accessKey, Secret: secretKey, Region: region, Service: eventbridge.Service}
	if check.Verify(seen) != nil {
		write(w, http.StatusForbidden, "InvalidSignatureException")
		return
	}
	if !tokened(r.Method, r.URL.Query().Get("clientToken"), body) {
		write(w, http.StatusBadRequest, "ValidationException")
		return
	}
	if len(f.script) > 0 {
		next := f.script[0]
		f.script = f.script[1:]
		write(w, next.status, next.code)
		return
	}
	f.book(w, r, body)
}

func (f *fake) book(w http.ResponseWriter, r *http.Request, body []byte) {
	name := r.URL.Path[len("/schedules/"):]
	_, held := f.schedules[name]
	switch {
	case r.Method == http.MethodPost && held:
		write(w, http.StatusConflict, "ConflictException")
	case r.Method == http.MethodDelete && !held:
		write(w, http.StatusNotFound, "ResourceNotFoundException")
	case r.Method == http.MethodDelete:
		delete(f.schedules, name)
		write(w, http.StatusOK, "")
	default:
		var kept map[string]any
		_ = json.Unmarshal(body, &kept)
		f.schedules[name] = kept
		write(w, http.StatusOK, "")
	}
}

func write(w http.ResponseWriter, status int, code string) {
	if code != "" {
		w.Header().Set("X-Amzn-Errortype", code+":http://internal.amazon.com/coral/com.amazonaws.scheduler/")
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"Message":"seen ` + code + `"}`))
}

func (f *fake) playing(answers ...answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script = append(f.script, answers...)
}

func (f *fake) requests() []vendortest.Seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]vendortest.Seen(nil), f.seen...)
}

func (f *fake) held() map[string]map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.schedules
}

// clock is a fixed time whose waits pass at once and are kept.
type clock struct {
	now   time.Time
	waits []time.Duration
}

func (c *clock) Now() time.Time { return c.now }

func (c *clock) Sleep(_ context.Context, d time.Duration) error {
	c.waits = append(c.waits, d)
	return nil
}

func credentials(name string) string {
	return map[string]string{
		eventbridge.KeyAccess: accessKey, eventbridge.KeySecret: secretKey, eventbridge.KeyToken: tokenValue,
	}[name]
}

func driver(t *testing.T, f *fake) (*eventbridge.Client, *clock) {
	t.Helper()
	at := &clock{now: time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)}
	client, err := eventbridge.New(eventbridge.Settings{
		Region: region, Endpoint: f.server.URL, Group: group, TargetARN: targetARN, RoleARN: roleARN,
		Env: credentials, Clock: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client, at
}

// tokened answers as real EventBridge Scheduler does: a create, update or delete without a client token is refused
// with "ClientToken cannot be empty.".
func tokened(method, query string, body []byte) bool {
	if method == http.MethodDelete {
		return query != ""
	}
	var in struct {
		ClientToken string `json:"ClientToken"`
	}
	_ = json.Unmarshal(body, &in)
	return in.ClientToken != ""
}
