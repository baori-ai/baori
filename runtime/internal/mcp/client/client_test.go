package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListGivesTheToolsAndTheAgreedVersion(t *testing.T) {
	f := newServer(t)
	withOutput := tool("search_issues")
	withOutput["outputSchema"] = map[string]any{"type": "object"}
	f.lists(withOutput, tool("create_issue"))
	listing, err := f.client().List(context.Background())
	if err != nil {
		t.Fatalf("got %v, want a list", err)
	}
	if listing.Protocol != mcpVersion() || len(listing.Tools) != 2 {
		t.Errorf("got %+v, want two tools at %s", listing, mcpVersion())
	}
	if got := string(listing.Tools[0].OutputSchema); got != `{"type":"object"}` {
		t.Errorf("got output schema %s", got)
	}
}

func TestEveryRequestCarriesTheTokenTheHeadersAndTheSession(t *testing.T) {
	f := newServer(t)
	f.lists()
	if _, err := f.client().List(context.Background()); err != nil {
		t.Fatalf("got %v", err)
	}
	first := f.seen(methodInitialize)[0]
	if first.Auth != "Bearer "+fakeToken || first.Region != "eu" || first.Session != "" || first.Version != "" {
		t.Errorf("got %+v on initialize", first)
	}
	for _, method := range []string{"notifications/initialized", methodList} {
		got := f.seen(method)[0]
		if got.Session != "session-1" || got.Version != mcpVersion() || got.Auth != "Bearer "+fakeToken {
			t.Errorf("%s: got %+v, want the session, the version and the token", method, got)
		}
	}
}

func TestAClientWithNoTokenSendsNoAuthorization(t *testing.T) {
	f := newServer(t)
	f.lists()
	bare := New(Options{Connection: tracker, URL: f.server.URL})
	if _, err := bare.List(context.Background()); err != nil {
		t.Fatalf("got %v", err)
	}
	if got := f.seen(methodInitialize)[0].Auth; got != "" {
		t.Errorf("got Authorization %q, want none", got)
	}
}

func TestAc12ListFollowsEveryPageAndAFailedPageGivesNoList(t *testing.T) {
	f := newServer(t)
	broken := false
	f.on(methodList, func(w http.ResponseWriter, id, params json.RawMessage) {
		var given struct {
			Cursor string `json:"cursor"`
		}
		_ = json.Unmarshal(params, &given)
		switch given.Cursor {
		case "":
			result(w, id, map[string]any{keyTools: []any{tool("a")}, keyNext: "two"})
		case "two":
			if broken {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			result(w, id, map[string]any{keyTools: []any{tool("b")}, keyNext: "three"})
		default:
			result(w, id, map[string]any{keyTools: []any{tool("c")}})
		}
	})
	listing, err := f.client().List(context.Background())
	if err != nil || len(listing.Tools) != 3 {
		t.Fatalf("got %+v and %v, want the tools of all three pages", listing, err)
	}
	broken = true
	listing, err = f.client().List(context.Background())
	if !errors.Is(err, ErrProtocol) || listing.Tools != nil {
		t.Errorf("got %+v and %v, want no list at all", listing, err)
	}
}

func TestAListThatNeverEndsIsGivenUp(t *testing.T) {
	f := newServer(t)
	f.on(methodList, func(w http.ResponseWriter, id, _ json.RawMessage) {
		result(w, id, map[string]any{keyTools: []any{}, keyNext: "again"})
	})
	_, err := f.client().List(context.Background())
	if !errors.Is(err, ErrProtocol) || !strings.Contains(err.Error(), "more than 100 pages") {
		t.Errorf("got %v, want the page limit", err)
	}
}

func TestAc15AServerOnAnotherVersionIsRefusedNamingBothVersions(t *testing.T) {
	f := newServer(t)
	f.version = oldVersion
	_, err := f.client().List(context.Background())
	if !errors.Is(err, ErrVersion) {
		t.Fatalf("got %v, want ErrVersion", err)
	}
	for _, part := range []string{"connection tracker", oldVersion, mcpVersion()} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("got %q, want it to name %s", err, part)
		}
	}
}

func TestAStatusThatIsNotAnAnswerIsNamedWithoutTheBodyOrTheToken(t *testing.T) {
	cases := map[string]struct {
		status int
		want   error
	}{
		"the token is refused":   {http.StatusUnauthorized, ErrRefused},
		"the token is forbidden": {http.StatusForbidden, ErrRefused},
		"the server breaks":      {http.StatusInternalServerError, ErrProtocol},
		"the server continues":   {http.StatusSwitchingProtocols, ErrProtocol},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newServer(t)
			f.on(methodInitialize, func(w http.ResponseWriter, _, _ json.RawMessage) {
				http.Error(w, "server text with "+fakeToken, c.status)
			})
			_, err := f.client().List(context.Background())
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if strings.Contains(err.Error(), fakeToken) || strings.Contains(err.Error(), "server text") {
				t.Errorf("got %q, which carries the body or the token", err)
			}
		})
	}
}

func TestAc30ARedirectIsNotFollowedAndTheOtherHostGetsNothing(t *testing.T) {
	reached := 0
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached++ }))
	t.Cleanup(other.Close)
	for _, method := range []string{methodInitialize, methodList, methodCall} {
		f := newServer(t)
		f.lists()
		f.on(method, func(w http.ResponseWriter, _, _ json.RawMessage) {
			w.Header().Set("Location", other.URL)
			w.WriteHeader(http.StatusTemporaryRedirect)
		})
		_, listErr := f.client().List(context.Background())
		_, callErr := f.client().Call(context.Background(), "a", nil)
		if !errors.Is(listErr, ErrRedirect) && !errors.Is(callErr, ErrRedirect) {
			t.Errorf("%s: got %v and %v, want ErrRedirect", method, listErr, callErr)
		}
	}
	if reached != 0 {
		t.Errorf("the other host got %d requests, want none", reached)
	}
}

func TestAServerThatIsGoneIsUnreachable(t *testing.T) {
	f := newServer(t)
	f.server.Close()
	_, err := f.client().List(context.Background())
	if !errors.Is(err, ErrUnreachable) || !strings.Contains(err.Error(), "connection tracker") {
		t.Errorf("got %v, want ErrUnreachable naming the connection", err)
	}
	_, err = New(Options{Connection: tracker, URL: "://"}).List(context.Background())
	if !errors.Is(err, ErrUnreachable) {
		t.Errorf("got %v, want ErrUnreachable for an address that cannot be read", err)
	}
}

func TestAMalformedToolListIsRefused(t *testing.T) {
	cases := map[string]string{
		"the list is not a list":            `{"tools":{}}`,
		"the list is missing":               `{}`,
		"a tool has no name":                `{"tools":[{"inputSchema":{}}]}`,
		"a tool has no input schema":        `{"tools":[{"name":"a"}]}`,
		"an input schema is not an object":  `{"tools":[{"name":"a","inputSchema":[]}]}`,
		"an output schema is not an object": `{"tools":[{"name":"a","inputSchema":{},"outputSchema":7}]}`,
		"the input schema is null":          `{"tools":[{"name":"a","inputSchema":null}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newServer(t)
			f.on(methodList, func(w http.ResponseWriter, id, _ json.RawMessage) {
				result(w, id, json.RawMessage(body))
			})
			if _, err := f.client().List(context.Background()); !errors.Is(err, ErrProtocol) {
				t.Errorf("got %v, want ErrProtocol", err)
			}
		})
	}
}
