package registration_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/registration"
)

const (
	address = "https://guard.example/webhooks/tickets"
	scope   = "webhooks:write"
	issued  = "planted-issued-secret"
)

// answers is a fixture vendor answering each call in turn, and recording what it was sent.
type answers struct {
	replies  []string
	statuses []int
	sent     []*http.Request
	bodies   []string
	fail     bool
}

func (a *answers) Do(request *http.Request) (*http.Response, error) {
	if a.fail {
		return nil, errors.New("no route")
	}
	at := len(a.sent)
	a.sent = append(a.sent, request)
	body := ""
	if request.Body != nil {
		data, _ := io.ReadAll(request.Body)
		body = string(data)
	}
	a.bodies = append(a.bodies, body)
	status := http.StatusOK
	if at < len(a.statuses) && a.statuses[at] != 0 {
		status = a.statuses[at]
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(a.replies[min(at,
		len(a.replies)-1)]))}, nil
}

func jsonRecipe() registration.Recipe {
	recipe, _ := registration.ParseRecipe([]byte(`{"server":"https://acme.example/api/","list":{"method":"GET",` +
		`"path":"/webhooks"},"create":{"method":"POST","path":"/webhooks"},"update":{"method":"PUT",` +
		`"path":"/webhooks/{id}"},"items":"webhooks","encoding":"json","address":"config.url",` +
		`"events":"subscriptions","id":"id","secret":"signing.secret","scope":"webhooks:write"}`))
	return recipe
}

func client(vendor *answers) registration.Client {
	return registration.Client{Recipe: jsonRecipe(), Doer: vendor, Sign: func(r *http.Request) error {
		r.Header.Set("Authorization", "Bearer key")
		return nil
	}}
}

func want() registration.Want {
	return registration.Want{Address: address, Events: []string{"ticket.created"}}
}

func TestAC43AJSONRecipeCreatesWithNestedFieldsAndReadsTheIssuedSecret(t *testing.T) {
	vendor := &answers{replies: []string{
		`{"webhooks":[{"id":7,"config":{"url":"https://elsewhere.example/x"}}, 3]}`,
		`{"signing":{"secret":"` + issued + `"}}`,
	}}
	state := client(vendor).Register(context.Background(), want())
	if state.State != registration.StateRegistered || !state.Created || state.Issued != issued {
		t.Fatalf("got %+v", state)
	}
	var sent map[string]any
	_ = json.Unmarshal([]byte(vendor.bodies[1]), &sent)
	config, _ := sent["config"].(map[string]any)
	if config["url"] != address || vendor.sent[1].Header.Get("Content-Type") != "application/json" ||
		vendor.sent[1].URL.String() != "https://acme.example/api/webhooks" {
		t.Fatalf("the create call: %s %v", vendor.bodies[1], vendor.sent[1].URL)
	}
	data, _ := json.Marshal(state)
	if strings.Contains(string(data), issued) {
		t.Fatal("the issued secret reached the answer")
	}
}

func TestAC44AJSONRecipeUpdatesTheRegistrationFoundByAddressByItsNumericID(t *testing.T) {
	vendor := &answers{replies: []string{`{"webhooks":[{"id":7,"config":{"url":"` + address + `"},` +
		`"subscriptions":["ticket.solved",1]}]}`, `{}`}}
	if got := client(vendor).Check(context.Background(), want()); got.State != registration.StateDrift {
		t.Fatalf("got %+v", got)
	}
	vendor.sent = nil
	state := client(vendor).Register(context.Background(), want())
	if !state.Updated || vendor.sent[1].Method != http.MethodPut || vendor.sent[1].URL.Path != "/api/webhooks/7" {
		t.Fatalf("got %+v", state)
	}
}

func TestAC45EveryFailingCallIsReportedAndNothingIsRegistered(t *testing.T) {
	for name, c := range map[string]registration.Client{
		"no answer": client(&answers{fail: true}),
		"unsigned": {
			Recipe: jsonRecipe(), Doer: &answers{replies: []string{`{}`}},
			Sign: func(*http.Request) error { return errors.New("unset") },
		},
		"refused update": client(&answers{replies: []string{`{"webhooks":[{"id":"a","config":{"url":"` + address +
			`"}}]}`, `{}`}, statuses: []int{0, http.StatusUnauthorized}}),
		"bad method": {Recipe: func() registration.Recipe {
			r := jsonRecipe()
			r.List.Method = "BAD METHOD"
			return r
		}(), Doer: &answers{replies: []string{`{}`}}},
	} {
		if got := c.Register(context.Background(), want()); got.State == registration.StateRegistered {
			t.Errorf("%s: %+v", name, got)
		}
	}
	missing := client(&answers{replies: []string{`{"webhooks":[]}`}}).Check(context.Background(), want())
	if missing.State != registration.StateMissing {
		t.Fatalf("got %+v", missing)
	}
}

func TestAC45ARecipeMissingAFieldIsRefusedByTheChecker(t *testing.T) {
	for _, text := range []string{`[`, `{}`, `{"server":"s","list":{"method":"GET","path":"/"},` +
		`"create":{"method":"POST","path":"/"},"update":{"method":"PUT","path":"/"},"encoding":"yaml",` +
		`"address":"a","events":"e","id":"i","scope":"s"}`} {
		if _, err := registration.ParseRecipe([]byte(text)); !errors.Is(err, registration.ErrRecipe) {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func TestAC42KeepWritesANewEnvFileAndLeavesAnEqualValueAlone(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, ".env")
	if err := registration.Keep(file, "KEY", issued); err != nil {
		t.Fatal(err)
	}
	if err := registration.Keep(file, "KEY", issued); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Clean(file))
	if string(data) != "KEY="+issued+"\n" {
		t.Fatalf("got %q", data)
	}
	if err := registration.Keep(dir, "KEY", issued); err == nil {
		t.Fatal("a folder was read as an env file")
	}
	if err := registration.Keep(filepath.Join(dir, "none", ".env"), "KEY", issued); err == nil {
		t.Fatal("an env file in a missing folder was written")
	}
}

func formRecipe() registration.Recipe {
	r := jsonRecipe()
	r.Encoding, r.Items, r.Address, r.Events, r.Secret = registration.EncodingForm, "data", "url", "enabled_events", ""
	return r
}

func TestAC44AFormRecipeReportsEveryDriftAndEveryFailure(t *testing.T) {
	c := func(replies []string, statuses ...int) registration.Client {
		made := client(&answers{replies: replies, statuses: statuses})
		made.Recipe = formRecipe()
		return made
	}
	moved := `{"data":[{"id":"we_1","url":"https://old.example/webhooks/tickets","enabled_events":["*"]}]}`
	if got := c([]string{moved}).Check(context.Background(), want()); got.State != registration.StateDrift ||
		got.OldAddress == "" || len(got.Missing) != 0 {
		t.Fatalf("an old address: %+v", got)
	}
	for name, got := range map[string]registration.State{
		"server error": c([]string{`{}`}, http.StatusBadGateway).Check(context.Background(), want()),
		"not json":     c([]string{`<html>`}).Check(context.Background(), want()),
		"create error": c([]string{`{"data":[]}`, `{}`}, 0, http.StatusBadRequest).Register(context.Background(),
			want()),
	} {
		if got.State != registration.StateFailed {
			t.Errorf("%s: %+v", name, got)
		}
	}
	vendor := &answers{replies: []string{`{"data":[]}`, `{}`}}
	made := client(vendor)
	made.Recipe = formRecipe()
	if got := made.Register(context.Background(), want()); !got.Created || got.Issued != "" {
		t.Fatalf("got %+v", got)
	}
	if vendor.bodies[1] != "enabled_events%5B%5D=ticket.created&url=https%3A%2F%2Fguard.example%2Fwebhooks%2Ftickets" ||
		vendor.sent[1].Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Fatalf("the form sent: %s", vendor.bodies[1])
	}
}

func TestAC42KeepMovesTheOldValueAndDropsAStaleEndDate(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	text := "# kept\nexport KEY=\"old\"\nKEY_PREVIOUS=older\nKEY_PREVIOUS_UNTIL=2020-01-01\n"
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := registration.Keep(file, "KEY", issued); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Clean(file))
	if string(data) != "# kept\nKEY="+issued+"\nKEY_PREVIOUS=old\n" {
		t.Fatalf("got %q", data)
	}
}
