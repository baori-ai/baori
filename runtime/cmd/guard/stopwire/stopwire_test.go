package stopwire_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/stopwire"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// wanted are the calls that lower and clear the cap of the one function.
func wanted() []string {
	path := "/2017-10-31/functions/baori-acme/concurrency "
	return []string{"PUT " + path + `{"ReservedConcurrentExecutions":10}`, "DELETE " + path}
}

func TestOnlyAGuardOnLambdaWithASQLStoreHasACapAndItMovesItsOwnFunctionAlone(t *testing.T) {
	var asked []string
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(web.Close)
	held, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	settings := map[string]string{
		"BAORI_DRIVERS_AWS_ENDPOINT": web.URL, "REGION": "eu-west-1", "AWS_ACCESS_KEY_ID": "a", "AWS_SECRET_ACCESS_KEY": "b",
	}
	on := stopwire.Function{
		Env: func(key string) string { return settings[key] }, RegionKey: "REGION", Clock: scheduler.SystemClock{},
	}
	service, err := controls.New(held, scheduler.SystemClock{})
	if err != nil {
		t.Fatal(err)
	}
	if stopwire.Cap(service, held, on, held); service.Capacity() != nil {
		t.Fatal("a guard that is no function has a cap")
	}
	settings["AWS_LAMBDA_FUNCTION_NAME"] = "baori-acme"
	if stopwire.Cap(service, nil, on, held); service.Capacity() != nil {
		t.Fatal("a guard with no SQL store has a cap")
	}
	stopwire.Cap(service, held, on, held)
	uncapped := -1
	if err := service.Capacity().Lower(&uncapped, true, false); err != nil {
		t.Fatal(err)
	}
	if err := service.Capacity().Restore(nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(asked, wanted()) {
		t.Fatalf("the guard asked %q, want %q", asked, wanted())
	}
}
