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
		_ = json.NewEncoder(w).Encode(map[string]any{"items": f.apis})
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
