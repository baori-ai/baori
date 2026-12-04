package framewire

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/broadcast"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/peers"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/stream/pusher"
	"github.com/baori-ai/baori/runtime/internal/stream/refs"
)

const apiID = "abc"

func at() time.Time { return time.Unix(1793714400, 0) }

type settings map[string]string

func (s settings) env(key string) string { return s[key] }

type fakeServer struct {
	mounted []string
	front   http.Handler
}

func (f *fakeServer) Mount(pattern string, h http.Handler) {
	if h != nil {
		f.mounted = append(f.mounted, pattern)
	}
}

func (f *fakeServer) FrontDoor() http.Handler { return f.front }

func (*fakeServer) MayReadRun(*http.Request, string) bool { return true }

func (*fakeServer) SignedIn(*http.Request) (callers.Person, bool) { return callers.Person{}, false }

func inputs(t *testing.T, s settings) Inputs {
	t.Helper()
	return Inputs{Env: s.env, Now: at, Store: memory.New(), Hub: events.NewHub()}
}

func signerKey(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := egret.MarshalKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

// @obligation AC-104
func TestNothingSetServesReferencesOnly(t *testing.T) {
	w, err := Build(Inputs{Env: settings{}.env, Now: at, Store: memory.New(), Hub: events.NewHub()})
	if err != nil || w.Broadcast != nil || !slices.Equal(w.Patterns(), []string{refs.Pattern}) {
		t.Fatalf("a guard with no settings got %v %v %v", w.Patterns(), w.Broadcast, err)
	}
	server := &fakeServer{}
	w.Mount(server)
	if !slices.Equal(server.mounted, []string{refs.Pattern}) {
		t.Fatalf("mounted %v", server.mounted)
	}
}

func TestBroadcasterChoice(t *testing.T) {
	onPusher := settings{PusherHost: "http://soketi.test", PusherAppID: "app", PusherKey: "k", PusherSecret: "s"}
	onSocket := settings{
		WebSocketAPI: apiID, WebSocketStage: "live", WebSocketRegion: "eu-west-1", WebSocketSecret: "ticket",
	}
	cases := []struct {
		name  string
		set   settings
		route []string
	}{
		{"pusher", onPusher, []string{pusher.AuthPattern}},
		{"websocket", onSocket, []string{broadcast.TicketPattern, broadcast.MessagePattern}},
	}
	for _, c := range cases {
		w, err := Build(inputs(t, c.set))
		if err != nil || w.Broadcast == nil || !slices.Equal(w.Patterns()[1:], c.route) {
			t.Fatalf("%s gave %v %v", c.name, w.Patterns(), err)
		}
		w.Mount(&fakeServer{})
	}
	both := settings{PusherHost: "h", WebSocketAPI: apiID}
	if _, err := Build(inputs(t, both)); !errors.Is(err, errTwoBroadcasters) {
		t.Fatalf("both broadcasters gave %v", err)
	}
	for _, half := range []settings{{PusherHost: "h"}, {WebSocketAPI: apiID}} {
		if _, err := Build(inputs(t, half)); err == nil {
			t.Fatalf("%v was accepted half set", half)
		}
	}
}

func TestMailConfirmPage(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, mailconfirm.KeySize))
	w, err := Build(inputs(t, settings{MailLinkKey: key}))
	if err != nil || !slices.Contains(w.Patterns(), mailconfirm.Prefix) {
		t.Fatalf("a link key gave %v %v", w.Patterns(), err)
	}
	in := inputs(t, settings{MailLinkKey: key})
	signIn, err := NewSignIn(SignInInputs{Env: settings{}.env, Now: at, Logger: in.Logger})
	if err != nil {
		t.Fatal(err)
	}
	in.Gate = signIn.Gate
	if _, err := Build(in); err != nil {
		t.Fatal(err)
	}
	for _, broken := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := Build(inputs(t, settings{MailLinkKey: broken})); err == nil {
			t.Fatalf("the link key %q was accepted", broken)
		}
	}
}

func TestPeersRoute(t *testing.T) {
	full := settings{
		PolicyFeedPath: filepath.Join(t.TempDir(), "policy-feed.json"), PeersEnvironment: "env-1",
		PeersAgentKey: "agent-secret", PeersSigner: signerKey(t),
	}
	w, err := Build(inputs(t, full))
	if err != nil || !slices.Contains(w.Patterns(), peers.Pattern) {
		t.Fatalf("the peers settings gave %v %v", w.Patterns(), err)
	}
	front := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	w.Mount(&fakeServer{front: front})
	partial := settings{PolicyFeedPath: full[PolicyFeedPath]}
	if _, err := Build(inputs(t, partial)); err == nil {
		t.Fatal("a policy feed with no other peers setting was accepted")
	}
	bad := settings{}
	for k, v := range full {
		bad[k] = v
	}
	bad[PeersSigner] = "not a key"
	if _, err := Build(inputs(t, bad)); err == nil {
		t.Fatal("a broken signer was accepted")
	}
	late := &lateFront{Handler: front}
	got := httptest.NewRecorder()
	late.ServeHTTP(got, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody))
	if got.Code != http.StatusTeapot {
		t.Fatalf("the late front door answered %d", got.Code)
	}
}

// @obligation AC-1203
func TestAC1203TheConfirmPageServesTheTokenStylesheetFromTheViewFolder(t *testing.T) {
	view := t.TempDir()
	sheet := ":root { --color-sindoor: #c0392b; }\n"
	if err := os.WriteFile(filepath.Join(view, "tokens.css"), []byte(sheet), 0o600); err != nil {
		t.Fatal(err)
	}
	in := inputs(t, settings{MailLinkKey: base64.StdEncoding.EncodeToString(make([]byte, mailconfirm.KeySize))})
	held := memory.New()
	in.Store, in.Tokens = held, server.ViewFolder(view)
	w, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	api := server.New(server.Options{Store: held, Hub: in.Hub})
	w.Mount(api)
	web := httptest.NewServer(api.Handler())
	t.Cleanup(web.Close)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, web.URL+mailconfirm.TokensPath, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/css") ||
		string(body) != sheet {
		t.Fatalf("GET %s gave %d %q %q, want 200 text/css with the view's tokens.css", mailconfirm.TokensPath,
			response.StatusCode, response.Header.Get("Content-Type"), body)
	}
}
