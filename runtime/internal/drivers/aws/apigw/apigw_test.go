package apigw_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/apigw"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

type fakeGateway struct {
	apis   []apigw.API
	routes []string
	stages int
	fail   string
	// page is how many APIs one list answer holds before it gives a next token; zero holds them all.
	page int
	// tokens are the next tokens the lists were asked for, in order.
	tokens []string
}

func (f *fakeGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	key := r.Method + " " + parts[len(parts)-1]
	if len(parts) == 3 {
		key = r.Method + " api"
	}
	if key == f.fail {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	switch key {
	case "GET apis":
		_ = json.NewEncoder(w).Encode(f.list(r.URL.Query().Get("nextToken")))
	case "POST apis":
		api := apigw.API{
			ID: "id" + strconv.Itoa(len(f.apis)), Name: in["name"].(string),
			Protocol: in["protocolType"].(string),
		}
		f.apis = append(f.apis, api)
		_ = json.NewEncoder(w).Encode(api)
	case "POST integrations":
		_, _ = w.Write([]byte(`{"integrationId":"i1"}`))
	case "POST routes":
		f.routes = append(f.routes, in["routeKey"].(string)+" "+in["target"].(string))
	case "POST stages":
		f.stages++
	case "DELETE api":
		w.WriteHeader(http.StatusNotFound)
	}
}

// list answers one page of the APIs from the offset the token names.
func (f *fakeGateway) list(token string) map[string]any {
	f.tokens = append(f.tokens, token)
	from, _ := strconv.Atoi(token)
	if f.page == 0 {
		return map[string]any{"items": f.apis[from:]}
	}
	to := min(from+f.page, len(f.apis))
	answer := map[string]any{"items": f.apis[from:to]}
	if to < len(f.apis) {
		answer["nextToken"] = strconv.Itoa(to)
	}
	return answer
}

func client(t *testing.T) (*fakeGateway, apigw.Client) {
	t.Helper()
	fake := &fakeGateway{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, apigw.Client{Call: &call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: server.URL},
		Host:     apigw.Service, Service: apigw.Service, Retry: call.Retry{Attempts: 1},
	}}
}

func TestTheFrontDoorAndTheSocketAreEachMadeOnce(t *testing.T) {
	fake, c := client(t)
	ctx := context.Background()
	for range 2 {
		if _, err := c.FrontDoor(ctx, "env-door", "arn:fn:live", map[string]string{"a": "b"}); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Socket(ctx, "env-socket", "arn:fn:live", nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(fake.apis) != 2 || fake.stages != 1 || len(fake.routes) != 3 ||
		fake.routes[0] != "$connect integrations/i1" {
		t.Fatalf("the APIs are %+v with routes %v and %d stages", fake.apis, fake.routes, fake.stages)
	}
	if err := c.Delete(ctx, "id0"); err != nil {
		t.Fatalf("deleting an API already gone: %v", err)
	}
}

func TestARefusedStepFailsTheSocket(t *testing.T) {
	for _, failing := range []string{"GET apis", "POST apis", "POST integrations", "POST routes", "POST stages"} {
		fake, c := client(t)
		fake.fail = failing
		_, socketErr := c.Socket(context.Background(), "s", "arn", nil)
		_, doorErr := c.FrontDoor(context.Background(), "d", "arn", nil)
		if socketErr == nil && doorErr == nil {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
}

func TestFindReadsEveryPageOfTheAPIs(t *testing.T) {
	fake, c := client(t)
	fake.page = 2
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		fake.apis = append(fake.apis, apigw.API{ID: "id-" + name, Name: name, Protocol: apigw.HTTP})
	}
	cases := []struct {
		name, find string
		found      bool
		tokens     []string
	}{
		{name: "an API on the last page", find: "e", found: true, tokens: []string{"", "2", "4"}},
		{name: "an API on the first page", find: "a", found: true, tokens: []string{""}},
		{name: "an API on no page", find: "z", found: false, tokens: []string{"", "2", "4"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake.tokens = nil
			api, found, err := c.Find(context.Background(), tc.find, apigw.HTTP)
			if err != nil || found != tc.found || (found && api.ID != "id-"+tc.find) {
				t.Fatalf("got %+v %v %v, want found %v", api, found, err, tc.found)
			}
			if strings.Join(fake.tokens, ",") != strings.Join(tc.tokens, ",") {
				t.Fatalf("the lists asked for tokens %q, want %q", fake.tokens, tc.tokens)
			}
		})
	}
}
