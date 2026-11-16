package teams

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/channeltest"
)

const conversations = "POST /v3/conversations"

const (
	clientSentinel = "fake-teams-app-1"
	grantSentinel  = "fake-teams-grant-1"
)

type botServer struct {
	mu     sync.Mutex
	calls  []string
	tokens int
	token  func() (int, string)
	answer func(path string) (int, http.Header, string)
}

func (s *botServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/token" {
		s.tokens++
		status, text := http.StatusOK, `{"access_token":"`+grantSentinel+`","expires_in":3600}`
		if s.token != nil {
			status, text = s.token()
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, text)
		return
	}
	s.calls = append(s.calls, r.Method+" "+r.URL.EscapedPath()+" "+r.Header.Get("Authorization")+" "+string(body))
	status, header, text := http.StatusCreated, http.Header{}, `{"id":"19:c@thread.tacv2","activityId":"171"}`
	if s.answer != nil {
		status, header, text = s.answer(r.URL.Path)
	}
	for name, values := range header {
		w.Header()[name] = values
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, text)
}

func clientOf(t *testing.T, server *botServer, now func() time.Time) *Client {
	t.Helper()
	web := httptest.NewServer(server)
	t.Cleanup(web.Close)
	return NewClient(ClientOptions{
		Transport: http.DefaultTransport, AppID: func() string { return botApp },
		Password: func() string { return clientSentinel }, Tenant: tenant, Reach: reach,
		Base: web.URL + "/", TokenURL: web.URL + "/token", Now: now,
	})
}

func TestAC36TheLiveClientSendsEveryCallACardNeeds(t *testing.T) {
	server := &botServer{}
	client := clientOf(t, server, nil)
	if problems := channeltest.Problems(channeltest.Harness{Driver: client, Body: func(p channels.Press) []byte {
		return Activity(p, tenant, FakeService)
	}}); len(problems) != 0 {
		t.Fatalf("got %v", problems)
	}
	want := []string{
		conversations, "PUT /v3/conversations/19:c@thread.tacv2%3Bmessageid=171/activities/171",
		"POST /v3/conversations/19:c@thread.tacv2%3Bmessageid=171/activities", conversations, conversations,
	}
	for i, call := range server.calls {
		if !strings.HasPrefix(call, want[i]+" Bearer "+grantSentinel) {
			t.Errorf("call %d: got %s, want %s", i, call, want[i])
		}
	}
	if server.tokens != 1 || strings.Contains(strings.Join(server.calls, ""), clientSentinel) {
		t.Errorf("got %d tokens, want one held in memory and the secret only in the token request", server.tokens)
	}
	if !strings.Contains(server.calls[3], `"members":[{"id":"U09NOBODY1"}]`) ||
		!strings.Contains(server.calls[4], `"bot":{"id":"28:`+botApp+`"}`) {
		t.Errorf("got %v, want personal messages to the person", server.calls[3:])
	}
}

func TestAHeldTokenIsFetchedAgainBeforeItEnds(t *testing.T) {
	at := time.Unix(1793714400, 0)
	server := &botServer{}
	client := clientOf(t, server, func() time.Time { return at })
	_ = client.Reply(context.Background(), "19:c;messageid=1", "one")
	at = at.Add(54 * time.Minute)
	_ = client.Reply(context.Background(), "19:c;messageid=1", "two")
	at = at.Add(time.Minute)
	_ = client.Reply(context.Background(), "19:c;messageid=1", "three")
	if server.tokens != 2 {
		t.Errorf("got %d tokens, want one again five minutes before the first ends", server.tokens)
	}
}

func TestAC42ARefusedCallGivesItsReasonOnlyNeverATokenOrBody(t *testing.T) {
	cases := map[string]struct {
		status    int
		header    http.Header
		body      string
		permanent bool
		after     time.Duration
	}{
		"unauthorized":           {status: http.StatusUnauthorized, permanent: true},
		"conversation_not_found": {status: http.StatusNotFound, permanent: true},
		"ratelimited": {
			status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"7"}}, after: 7 * time.Second,
		},
		"status_502":        {status: http.StatusBadGateway},
		"unreadable_answer": {status: http.StatusOK, body: "not json"},
	}
	for reason, c := range cases {
		server := &botServer{answer: func(string) (int, http.Header, string) { return c.status, c.header, c.body }}
		_, err := clientOf(t, server, nil).Post(context.Background(), "19:x", channeltest.Card())
		var sent *channels.SendError
		if !errors.As(err, &sent) || sent.Reason != reason || sent.Permanent != c.permanent || sent.RetryAfter != c.after {
			t.Errorf("%s: got %+v", reason, err)
		}
		if strings.Contains(err.Error(), grantSentinel) {
			t.Errorf("%s: got the token in %v", reason, err)
		}
	}
}

func TestATokenThatCannotBeHadStopsTheCallByItsReason(t *testing.T) {
	cases := map[string]struct {
		status    int
		body      string
		permanent bool
	}{
		"token_refused":     {http.StatusBadRequest, `{"error":"invalid_client"}`, true},
		"token_unavailable": {http.StatusServiceUnavailable, "", false},
	}
	for reason, c := range cases {
		server := &botServer{token: func() (int, string) { return c.status, c.body }}
		err := clientOf(t, server, nil).Reply(context.Background(), "19:c", "x")
		var sent *channels.SendError
		if !errors.As(err, &sent) || sent.Reason != reason || sent.Permanent != c.permanent || len(server.calls) != 0 {
			t.Errorf("%s: got %v and %d calls", reason, err, len(server.calls))
		}
	}
}

const unreachable = "unreachable"

func TestAnUnreachableBotServiceIsTransient(t *testing.T) {
	web := httptest.NewServer(&botServer{})
	client := NewClient(ClientOptions{
		Transport: http.DefaultTransport, AppID: func() string { return botApp }, Password: func() string { return "" },
		Tenant: tenant, Base: "http://127.0.0.1:1/", TokenURL: web.URL + "/token",
	})
	err := client.Update(context.Background(), "19:c;messageid=1", channeltest.Card())
	web.Close()
	var sent *channels.SendError
	if !errors.As(err, &sent) || sent.Reason != unreachable || sent.Permanent {
		t.Errorf("got %v, want unreachable", err)
	}
	if _, err := client.bearer(context.Background()); err != nil {
		t.Errorf("got %v, want the held token", err)
	}
	client.token = ""
	if _, err := client.bearer(context.Background()); !errors.As(err, &sent) || sent.Reason != unreachable {
		t.Errorf("got %v, want an unreachable token service", err)
	}
	if NewClient(ClientOptions{Tenant: tenant}).options.TokenURL !=
		"https://login.microsoftonline.com/"+tenant+"/oauth2/v2.0/token" {
		t.Error("got another token address, want the tenant's own")
	}
}

func TestTheLiveClientAnswersAPressInItsInvoke(t *testing.T) {
	client := clientOf(t, &botServer{}, nil)
	card := channeltest.Card()
	said := string(client.Said(approve(), "x")) != string(Said(approve(), "x"))
	if string(client.Form(card)) != string(Form(card)) || said ||
		string(client.FieldErrors(map[string]string{"a": "b"})) != string(FieldErrors(map[string]string{"a": "b"})) {
		t.Error("got the client answering otherwise than the fake")
	}
	if threadOf(answer{ID: "19:c"}) != "19:c" {
		t.Error("got a reference made up for a post with no message id")
	}
}
