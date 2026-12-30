package lambda_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
)

type reply struct {
	status int
	body   string
	header string
}

// scripted answers each call by its method and path, or its Query action, in turn, and records the bodies.
type scripted struct {
	mu      sync.Mutex
	replies map[string][]reply
	bodies  map[string][]string
	// queries keeps each call's raw query string by the same key as bodies.
	queries map[string][]string
}

func (s *scripted) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	key := r.Method + " " + r.URL.Path
	if form, err := url.ParseQuery(string(body)); err == nil && form.Get("Action") != "" {
		key = form.Get("Action")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bodies[key] = append(s.bodies[key], string(body))
	if s.queries == nil {
		s.queries = map[string][]string{}
	}
	s.queries[key] = append(s.queries[key], r.URL.RawQuery)
	queued := s.replies[key]
	if len(queued) == 0 {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
		return
	}
	if len(queued) > 1 {
		s.replies[key] = queued[1:]
	}
	if queued[0].header != "" {
		w.Header().Set("X-Amz-Function-Error", queued[0].header)
	}
	w.WriteHeader(queued[0].status)
	_, _ = w.Write([]byte(queued[0].body))
}

func serve(t *testing.T, replies map[string][]reply) (*scripted, *call.Client) {
	t.Helper()
	fake := &scripted{replies: replies, bodies: map[string][]string{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, &call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: server.URL}, Host: "lambda",
		Service: "lambda", Retry: call.Retry{Attempts: 1}, Clock: instant{},
	}
}

// instant is a clock whose waits end at once, so a bounded wait is checked without waiting.
type instant struct{}

func (instant) Now() time.Time                             { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC) }
func (instant) Sleep(context.Context, time.Duration) error { return nil }

// The error bodies the tests answer with.
const (
	bodyConflict = `{"__type":"ResourceConflictException"}`
	bodyNotFound = `{"__type":"ResourceNotFoundException"}`
)

const fn = "/2015-03-31/functions/f"

func active(update string) reply {
	return reply{status: 200, body: `{"Configuration":{"FunctionArn":"arn:f","State":"Active","LastUpdateStatus":"` +
		update + `","MemorySize":512},"Code":{"ImageUri":"r@sha256:1"}}`}
}

func TestAFunctionIsCreatedOnceOutsideAnyVPCAndWaitedFor(t *testing.T) {
	fake, client := serve(t, map[string][]reply{
		"POST /2015-03-31/functions": {{status: 409, body: bodyConflict}},
		"GET " + fn:                  {active("InProgress"), active("Successful")},
	})
	c := lambda.Client{Call: client}
	arn, err := c.Create(context.Background(), lambda.Spec{Name: "f", ImageURI: "r:base", Role: "arn:role"})
	if err != nil || arn != "arn:f" {
		t.Fatalf("the create gave %q %v", arn, err)
	}
	sent := fake.bodies["POST /2015-03-31/functions"][0]
	if strings.Contains(sent, "VpcConfig") || !strings.Contains(sent, `"PackageType":"Image"`) ||
		!strings.Contains(sent, `"MemorySize":1024`) {
		t.Fatalf("the create sent %s", sent)
	}
	function, found, err := c.Get(context.Background(), "f")
	if err != nil || !found || function.InVPC() || function.ImageURI != "r@sha256:1" {
		t.Fatalf("the read gave %+v %v %v", function, found, err)
	}
}

func TestAFunctionThatNeverSettlesOrIsGoneFails(t *testing.T) {
	_, client := serve(t, map[string][]reply{"GET " + fn: {active("InProgress")}})
	if _, err := (lambda.Client{Call: client}).Settled(context.Background(), "f"); err == nil {
		t.Fatal("a function stuck mid-update settled")
	}
	_, gone := serve(t, map[string][]reply{"GET " + fn: {{status: 404, body: bodyNotFound}}})
	if _, err := (lambda.Client{Call: gone}).Settled(context.Background(), "f"); err == nil {
		t.Fatal("a missing function settled")
	}
	_, refused := serve(t, map[string][]reply{"GET " + fn: {{status: 403}}, "POST /2015-03-31/functions": {{status: 403}}})
	if _, err := (lambda.Client{Call: refused}).Settled(context.Background(), "f"); err == nil {
		t.Fatal("a refused read settled")
	}
	if _, err := (lambda.Client{Call: refused}).Create(context.Background(), lambda.Spec{Name: "f"}); err == nil {
		t.Fatal("a refused create went unnoticed")
	}
	_, slow := serve(t, map[string][]reply{"GET " + fn: {active("InProgress")}})
	slow.Clock = nil
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := (lambda.Client{Call: slow}).Settled(ctx, "f"); err == nil {
		t.Fatal("a cancelled wait settled")
	}
}

func TestAReleaseIsPublishedOncePerDigestAndPointed(t *testing.T) {
	fake, client := serve(t, map[string][]reply{
		"GET " + fn + "/versions": {{status: 200, body: `{"Versions":[{"Version":"$LATEST","Description":""},` +
			`{"Version":"1","Description":"sha256:1"}]}`}},
		"GET " + fn:                {active("Successful")},
		"POST " + fn + "/versions": {{status: 201, body: `{"Version":"2"}`}},
		"POST " + fn + "/aliases":  {{status: 201}, {status: 409, body: bodyConflict}},
	})
	c := lambda.Client{Call: client}
	ctx := context.Background()
	if version, err := c.Release(ctx, "f", "r@sha256:1", "sha256:1"); err != nil || version != "1" {
		t.Fatalf("a released digest was published again: %q %v", version, err)
	}
	if version, err := c.Release(ctx, "f", "r@sha256:2", "sha256:2"); err != nil || version != "2" {
		t.Fatalf("the release gave %q %v", version, err)
	}
	if len(fake.bodies["PUT "+fn+"/code"]) != 1 || !strings.Contains(fake.bodies["POST "+fn+"/versions"][0], "sha256:2") {
		t.Fatalf("the code was updated %d times", len(fake.bodies["PUT "+fn+"/code"]))
	}
	for range 2 {
		if err := c.Point(ctx, "f", "2"); err != nil {
			t.Fatal(err)
		}
	}
	if len(fake.bodies["PUT "+fn+"/aliases/live"]) != 1 {
		t.Fatal("the alias was not updated once it existed")
	}
}

func TestReleaseStepsReportRefusals(t *testing.T) {
	for _, failing := range []string{"GET " + fn + "/versions", "PUT " + fn + "/code", "GET " + fn} {
		_, client := serve(t, map[string][]reply{failing: {{status: 403}}})
		if _, err := (lambda.Client{Call: client}).Release(context.Background(), "f", "r@d", "d"); err == nil {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
}

func TestEveryPageOfVersionsIsReadAndSettingsThatDoNotReadBackStopARelease(t *testing.T) {
	_, client := serve(t, map[string][]reply{
		"GET " + fn + "/versions": {
			{status: 200, body: `{"Versions":[{"Version":"1","Description":"sha256:1"}],"NextMarker":"m"}`},
			{status: 200, body: `{"Versions":[{"Version":"2","Description":"sha256:2"}]}`},
		},
		"GET " + fn: {{status: 200, body: `{"Configuration":{"State":"Active","LastUpdateStatus":"Successful",` +
			`"Environment":{"Error":{"ErrorCode":"AccessDeniedException"}}}}`}},
	})
	c := lambda.Client{Call: client}
	versions, err := c.Versions(context.Background(), "f")
	if err != nil || len(versions) != 2 || versions[1].Version != "2" {
		t.Fatalf("the versions are %+v, %v, want both pages", versions, err)
	}
	if _, err := c.Release(context.Background(), "f", "r@sha256:3", "sha256:3"); err == nil ||
		!strings.Contains(err.Error(), "cannot be read back (AccessDeniedException)") {
		t.Fatalf("a release over settings nobody could read gave %v", err)
	}
}
