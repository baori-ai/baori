package stopwire_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/stopwire"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const regionKey = "REGION"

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
	held := opened(t)
	settings := map[string]string{
		"BAORI_DRIVERS_AWS_ENDPOINT": web.URL, regionKey: "eu-west-1", "AWS_ACCESS_KEY_ID": "a", "AWS_SECRET_ACCESS_KEY": "b",
	}
	on := stopwire.Function{
		Env: func(key string) string { return settings[key] }, RegionKey: regionKey, Clock: scheduler.SystemClock{},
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

func opened(t *testing.T) *embedded.Store {
	t.Helper()
	held, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	return held
}

// atOnce is a clock on which a wait between two tries takes no time.
type atOnce struct{ scheduler.SystemClock }

func (atOnce) Sleep(context.Context, time.Duration) error { return nil }

// hangUp ends the connection with no answer.
func hangUp(w http.ResponseWriter) {
	if taker, ok := w.(http.Hijacker); ok {
		if conn, _, err := taker.Hijack(); err == nil {
			_ = conn.Close()
		}
	}
}

// A lowering whose connection broke, or that AWS answered with a server error, may stand on the function, so an undo
// that fails is said. One that AWS refused never stood, so nothing holds the stop.
//
// @obligation AC-89
func TestAC89OnlyARefusalOfAWSSaysTheCapWasNeverLowered(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(http.ResponseWriter)
		stays  bool
	}{
		"a broken connection": {hangUp, true},
		"a server error":      {func(w http.ResponseWriter) { w.WriteHeader(http.StatusServiceUnavailable) }, true},
		"a throttled call":    {func(w http.ResponseWriter) { w.WriteHeader(http.StatusTooManyRequests) }, true},
		"a refusal":           {func(w http.ResponseWriter) { w.WriteHeader(http.StatusForbidden) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { c.answer(w) }))
			t.Cleanup(web.Close)
			held := opened(t)
			settings := map[string]string{
				"BAORI_DRIVERS_AWS_ENDPOINT": web.URL, regionKey: "eu-west-1", "AWS_ACCESS_KEY_ID": "a",
				"AWS_SECRET_ACCESS_KEY": "b", "AWS_LAMBDA_FUNCTION_NAME": "baori-acme",
			}
			service, err := controls.New(held, scheduler.SystemClock{})
			if err != nil {
				t.Fatal(err)
			}
			stopwire.Cap(service, held, stopwire.Function{
				Env: func(key string) string { return settings[key] }, RegionKey: regionKey, Clock: atOnce{},
			}, held)
			earlier := 40
			if err := service.Capacity().Lower(&earlier, true, false); err == nil {
				t.Fatal("AC-89 a lowering that failed was called done")
			}
			if err := service.Capacity().Restore(nil); (err != nil) != c.stays {
				t.Errorf("AC-89 the undo that failed said %v, want an error: %v", err, c.stays)
			}
		})
	}
}
