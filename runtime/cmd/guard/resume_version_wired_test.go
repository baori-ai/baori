package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/release"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// AC-105: the guard on Lambda is wired to hand a run of another version over, and to take one handed to it.
//
// @obligation AC-105
func TestAC105AGuardOnLambdaHandsARunOfAnotherVersionToIt(t *testing.T) {
	asked := make(chan string, 1)
	lambda := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.Path + "?" + r.URL.RawQuery
		w.WriteHeader(http.StatusAccepted)
	}))
	defer lambda.Close()
	digest := "sha256:" + strings.Repeat("ab", 32)
	env := map[string]string{
		keyRegion: sampleRegion, aws.EndpointKey: lambda.URL, call.KeyAccess: "fake-access", call.KeySecret: "fake-secret",
		keyedwire.FunctionNameKey: "baori-guard", keyedwire.FunctionVersionKey: "2", release.DigestSetting: digest,
	}
	s := eventServing(t, filepath.Join(t.TempDir(), "guard.db"))
	s.env = func(name string) string { return env[name] }
	opened, e, api, err := start(t.Context(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		e.Close()
		_ = opened.Close()
	}()
	if err := opened.CreateRun(store.Run{
		ID: "run_handed", Agent: "demo", Status: store.RunRunning, Created: time.Now(),
		Origin: store.Origin{ReleaseDigest: digest, FunctionVersion: "1", SchemaVersion: s.kept.schema},
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.ResumeLapsed(); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	want := "/2015-03-31/functions/baori-guard/invocations?Qualifier=1"
	if len(asked) != 1 || <-asked != want {
		t.Fatalf("AC-105 the guard did not invoke %s", want)
	}
	if handlerOf(s, e, api).Keyed[wakes.ResumePrefix] == nil {
		t.Fatal("AC-105 no handler takes a run handed over")
	}
}
