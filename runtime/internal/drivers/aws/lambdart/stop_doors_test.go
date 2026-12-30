package lambdart_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	doorIssuer = "https://login.shop.example"
	doorOrigin = "https://abc123.execute-api.eu-west-3.amazonaws.com"
	openRun    = "run_open"
)

// copyTakes is how long a copy is busy with even the shortest call.
const copyTakes = 10 * time.Millisecond

// issuerDesk is the issuer's token endpoint: it signs an ID token for the operator with the nonce it is told.
type issuerDesk struct {
	key   *ecdsa.PrivateKey
	nonce atomic.Value
}

func (d *issuerDesk) RoundTrip(request *http.Request) (*http.Response, error) {
	token, err := signing.SignJWT(d.key, "k", map[string]any{
		"iss": doorIssuer, "aud": "console", "sub": "00u-sara", "nonce": d.nonce.Load(), "amr": []string{"uv"},
		"exp": time.Now().Add(time.Hour).Unix(), "auth_time": time.Now().Unix(), "environment": "prod", "company": "acme",
	})
	body, _ := json.Marshal(map[string]string{"id_token": token, "refresh_token": "r"})
	return &http.Response{
		StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body))), Request: request,
	}, err
}

// cappedFunction is a function at its cap: each call takes one copy, which runs the real Lambda loop in front of the
// real guard, and a call over the cap is throttled as AWS does.
type cappedFunction struct {
	t      *testing.T
	guard  *httptest.Server
	copies chan *fakeAPI
	client *http.Client
	turned atomic.Int32
	calls  atomic.Int32
}

func newCappedFunction(t *testing.T, guard *httptest.Server) *cappedFunction {
	t.Helper()
	network := &http.Transport{MaxIdleConnsPerHost: 2 * capacity.ConsoleLanes}
	t.Cleanup(network.CloseIdleConnections)
	f := &cappedFunction{
		t: t, guard: guard, copies: make(chan *fakeAPI, capacity.ConsoleLanes), client: &http.Client{Transport: network},
	}
	for range capacity.ConsoleLanes {
		f.copies <- newFakeAPI(t)
	}
	return f
}

func (f *cappedFunction) call(ctx context.Context, method, path, query string, cookies []string) (doorReply, error) {
	var api *fakeAPI
	select {
	case api = <-f.copies:
		<-time.After(copyTakes)
		defer func() { f.copies <- api }()
	default:
		f.turned.Add(1)
		return doorReply{StatusCode: http.StatusTooManyRequests}, nil
	}
	event := doorEvent(f.t, method, path, func(e map[string]any) {
		e["rawQueryString"], e["cookies"] = query, cookies
		e["headers"] = map[string]string{
			typeHeader: jsonType, "origin": doorOrigin, "sec-fetch-site": "same-origin",
		}
		if method == http.MethodPost {
			e["body"] = `{"agent":"refund","input":{}}`
		}
	})
	id := "call-" + strconv.Itoa(int(f.calls.Add(1)))
	api.mu.Lock()
	api.queue = append(api.queue, queued{id: id, event: event})
	api.mu.Unlock()
	copied := loop(api, f.guard)
	copied.Client = f.client
	if err := copied.Once(ctx); err != nil {
		return doorReply{}, err
	}
	<-api.kept
	var got doorReply
	err := json.Unmarshal(api.answered(id).raw, &got)
	return got, err
}

// patient calls as a person's browser does: a throttled call is sent again, until the deadline.
func (f *cappedFunction) patient(method, path, query string, cookies []string) doorReply {
	f.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); <-time.After(time.Millisecond) {
		got, err := f.call(f.t.Context(), method, path, query, cookies)
		if err != nil {
			f.t.Fatal(err)
		}
		if got.StatusCode != http.StatusTooManyRequests {
			return got
		}
	}
	f.t.Fatalf("AC-92 %s %s never got a copy", method, path)
	return doorReply{}
}

// oneNote keeps the note of the cap in memory, and noLanes takes every cap; the function's own cap is the copies.
type oneNote struct {
	mu   sync.Mutex
	note *capacity.Note
}

func (n *oneNote) Load(context.Context) (capacity.Note, bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.note == nil {
		return capacity.Note{}, false, nil
	}
	return *n.note, true, nil
}

func (n *oneNote) Keep(_ context.Context, note capacity.Note) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.note = &note
	return nil
}

func (n *oneNote) Mark(context.Context, string, int) error { return nil }
func (n *oneNote) Clear(context.Context) error             { return nil }

type noLanes struct{}

func (noLanes) Set(context.Context, int) error { return nil }
func (noLanes) Clear(context.Context) error    { return nil }

func stoppedGuard(t *testing.T, desk *issuerDesk) (*httptest.Server, *controls.Service) {
	t.Helper()
	people := filepath.Join(t.TempDir(), "approvers.json")
	if err := os.WriteFile(people, []byte(`{"format":1,"people":{"sara":{"roles":["operator"],"channels":{},`+
		`"users":{"shop":"00u-sara"},"operator":true}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	held, hub, quiet := memory.New(), events.NewHub(), slog.New(slog.DiscardHandler)
	service, err := controls.New(held, scheduler.SystemClock{})
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(engine.Options{Store: held, Worker: workertest.New(), Hub: hub, Logger: quiet, Controls: service})
	t.Cleanup(e.Close)
	service.Effect(e.Effects())
	service.Cap(&capacity.Stop{Notes: &oneNote{}, Lanes: noLanes{}, Running: func() (int, error) { return 0, nil }})
	issuer := callers.Issuer{Name: "shop", URL: doorIssuer, Person: "sub", Kinds: []string{"user"}}
	api := server.New(server.Options{
		Engine: e, Store: held, Hub: hub, Logger: quiet, Controls: service, AllowRemote: true,
		Plans:     server.NewPlans(os.DirFS("../../../../../packages/contract/examples/refund"), e.Check),
		Approvers: approvers.File{Path: people},
		Console: console.New(console.Options{
			Console: callers.Console{
				Issuer: issuer, ClientID: "console", Authorize: doorIssuer + "/a", Token: doorIssuer + "/t",
				Environment: "prod", Company: "acme", Idle: time.Hour, Absolute: 8 * time.Hour,
			},
			Verifier: &callers.Verifier{Issuers: []callers.Issuer{issuer}, Keys: func(string) signing.KeyLookup {
				return func(string) (signing.JWK, error) { return signing.JWK{Public: desk.key.Public()}, nil }
			}},
			Sessions: memory.NewConsole(), Public: doorOrigin, Network: desk, Now: time.Now, Random: rand.Reader,
		}),
	})
	if err := held.CreateRun(store.Run{ID: openRun, Agent: "refund", Status: store.RunRunning}); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(api.Handler())
	t.Cleanup(web.Close)
	return web, service
}

// signIn walks the operator through the sign-in and gives the session's cookies.
func (f *cappedFunction) signIn(desk *issuerDesk) []string {
	f.t.Helper()
	started := f.patient(http.MethodGet, console.StartPath, "", nil)
	at, err := url.Parse(started.Headers["Location"])
	if err != nil || at.Query().Get("state") == "" {
		f.t.Fatalf("AC-92 the sign-in began with %+v: %v", started, err)
	}
	desk.nonce.Store(at.Query().Get("nonce"))
	back := f.patient(http.MethodGet, console.CallbackPath, "code=c&state="+at.Query().Get("state"), bare(started.Cookies))
	return bare(back.Cookies)
}

// bare are the name and value of each cookie, as a browser sends them back.
func bare(set []string) []string {
	var kept []string
	for _, cookie := range set {
		if pair, _, _ := strings.Cut(cookie, ";"); !strings.HasSuffix(pair, "=") {
			kept = append(kept, pair)
		}
	}
	return kept
}

// flood keeps sending calls the stop refuses: new runs, and streams of a run that would each hold a copy.
func (f *cappedFunction) flood(ctx context.Context, cookies []string, refused *atomic.Int32) *sync.WaitGroup {
	var all sync.WaitGroup
	for n := range 40 {
		all.Go(func() {
			for ctx.Err() == nil {
				method, path := http.MethodPost, runsPath
				if n%2 == 0 {
					method, path = http.MethodGet, "/api/runs/"+openRun+"/events"
				}
				got, err := f.call(ctx, method, path, "", cookies)
				switch {
				case ctx.Err() != nil:
					return
				case err != nil:
					f.t.Errorf("AC-92 a refused call broke down: %v", err)
					return
				case strings.Contains(got.Body, "Emergency stop is in force on this guard"):
					refused.Add(1)
				}
				<-time.After(copyTakes)
			}
		})
	}
	return &all
}

// @obligation AC-92
func TestAC92TheOperatorSignsInReadsAndUndoesTheStopThroughAFloodOfRefusedCalls(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	desk := &issuerDesk{key: key}
	address, service := stoppedGuard(t, desk)
	f := newCappedFunction(t, address)
	early := f.signIn(desk)
	stop := controls.Request{Action: store.ControlEmergencyStop, Who: "sara", Revision: -1}
	if _, err := service.Apply(stop); err != nil {
		t.Fatal(err)
	}
	ctx, end := context.WithCancel(t.Context())
	var refused atomic.Int32
	all := f.flood(ctx, early, &refused)
	defer func() {
		end()
		all.Wait()
	}()
	for refused.Load() < 100 || f.turned.Load() == 0 {
		<-time.After(time.Millisecond)
	}
	session := f.signIn(desk)
	read := f.patient(http.MethodGet, controls.Path, "", session)
	if read.StatusCode != http.StatusOK || !strings.Contains(read.Body, `"action":"emergencyStop"`) {
		t.Fatalf("AC-92 the controls read %d %s", read.StatusCode, read.Body)
	}
	undone := f.patient(http.MethodPost, controls.Path+"/undoEmergencyStop", "", session)
	if held, _ := service.State(); undone.StatusCode != http.StatusOK || held.Action != store.ControlNone {
		t.Fatalf("AC-92 the undo answered %d %s and left %s", undone.StatusCode, undone.Body, held.Action)
	}
	end()
	all.Wait()
}
