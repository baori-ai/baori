package call_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

const (
	testRegion    = "eu-west-1"
	lambdaService = "lambda"
)

type answer struct {
	status int
	header string
	body   string
}

func serve(t *testing.T, answers ...answer) (*call.Client, *atomic.Int32, *[]*http.Request) {
	t.Helper()
	calls := &atomic.Int32{}
	seen := &[]*http.Request{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := int(calls.Add(1)) - 1
		body, _ := io.ReadAll(r.Body)
		copied := r.Clone(context.Background())
		copied.Body = io.NopCloser(strings.NewReader(string(body)))
		*seen = append(*seen, copied)
		one := answers[min(at, len(answers)-1)]
		if one.header != "" {
			w.Header().Set("X-Amzn-Errortype", one.header)
		}
		w.WriteHeader(one.status)
		_, _ = w.Write([]byte(one.body))
	}))
	t.Cleanup(server.Close)
	return &call.Client{
		Settings: aws.Settings{Region: testRegion, Endpoint: server.URL}, Host: lambdaService, Service: lambdaService,
		Credentials: func(key string) string {
			return map[string]string{
				call.KeyAccess: "AKID", call.KeySecret: "s3cr3t",
				call.KeyToken: "tok",
			}[key]
		},
		Clock: scheduler.NewManualClock(time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)),
		Retry: call.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
	}, calls, seen
}

func TestAJSONCallIsSignedForItsServiceAndRead(t *testing.T) {
	client, _, seen := serve(t, answer{status: 200, body: `{"Name":"desk"}`})
	var out struct{ Name string }
	if err := client.JSON(context.Background(), "1.0", "DynamoDB_20120810.GetItem", map[string]string{"a": "b"},
		&out); err != nil || out.Name != "desk" {
		t.Fatalf("the call gave %v %+v", err, out)
	}
	got := (*seen)[0]
	parsed, err := sigv4.Parse(got.Header.Get("Authorization"))
	if err != nil || parsed.Service != "lambda" || parsed.Region != testRegion || parsed.AccessKey != "AKID" {
		t.Fatalf("the call was signed as %+v %v", parsed, err)
	}
	if got.Header.Get("X-Amz-Security-Token") != "tok" || got.Header.Get("X-Amz-Target") != "DynamoDB_20120810.GetItem" ||
		got.Header.Get(sigv4.HeaderChecksumSHA256) != "" {
		t.Fatalf("the headers were %v", got.Header)
	}
}

func TestARESTCallSendsItsQueryAndReadsNothingFromAnEmptyBody(t *testing.T) {
	client, _, seen := serve(t, answer{status: 204})
	var out struct{ Name string }
	err := client.REST(context.Background(), http.MethodPut, "/2015-03-31/functions/f", url.Values{"Qualifier": {"live"}},
		map[string]int{"MemorySize": 512}, &out)
	if err != nil || (*seen)[0].URL.Query().Get("Qualifier") != "live" || (*seen)[0].Header.Get("Content-Type") == "" {
		t.Fatalf("the call gave %v %v", err, (*seen)[0].URL)
	}
	if err := client.REST(context.Background(), http.MethodGet, "/x", nil, nil, nil); err != nil {
		t.Fatalf("a call with no body failed: %v", err)
	}
}

func TestABodyThatIsNotTheJSONExpectedFails(t *testing.T) {
	client, _, _ := serve(t, answer{status: 200, body: `[1]`})
	var out struct{ Name string }
	if err := client.JSON(context.Background(), "1.1", "x.Y", struct{}{}, &out); err == nil {
		t.Fatal("an array read as an object")
	}
	if err := client.REST(context.Background(), http.MethodGet, "/", nil, func() {}, nil); err == nil {
		t.Fatal("a body that cannot be written was sent")
	}
	if err := client.JSON(context.Background(), "1.1", "x.Y", func() {}, nil); err == nil {
		t.Fatal("a body that cannot be written was sent")
	}
}

func TestErrorCodesAreReadFromTheHeaderJSONOrXML(t *testing.T) {
	for _, one := range []answer{
		{status: 400, header: "ResourceNotFoundException:http://x", body: ""},
		{status: 400, body: `{"__type":"com.amazonaws.dynamodb.v20120810#ResourceNotFoundException"}`},
		{status: 400, body: `{"code":"ResourceNotFoundException"}`},
		{status: 400, body: `<Error><Code>ResourceNotFoundException</Code></Error>`},
		{status: 400, body: `<ErrorResponse><Error><Code>ResourceNotFoundException</Code></Error></ErrorResponse>`},
	} {
		client, _, _ := serve(t, one)
		_, err := client.Do(context.Background(), call.Request{Method: http.MethodGet, Path: "/"})
		if !call.Is(err, "ResourceNotFoundException") || !call.IsStatus(err, 400) || call.Is(nil, "x") {
			t.Fatalf("the answer %+v gave %v", one, err)
		}
		if !strings.Contains(err.Error(), "400 ResourceNotFoundException") {
			t.Fatalf("the refusal reads %q", err)
		}
	}
	client, _, _ := serve(t, answer{status: 400, body: `not a body`})
	_, err := client.Do(context.Background(), call.Request{Method: http.MethodGet, Path: "/"})
	if call.Is(err, "ResourceNotFoundException") || err == nil {
		t.Fatalf("an unreadable body gave %v", err)
	}
}

func TestAC4ASignatureMismatchIsSentOnceAndNamesTheServiceAndSigningRegion(t *testing.T) {
	client, calls, _ := serve(t, answer{status: 403, body: `<ErrorResponse><Error><Code>SignatureDoesNotMatch</Code>` +
		`</Error></ErrorResponse>`})
	_, err := client.Do(context.Background(), call.Request{Method: http.MethodPost, Path: "/"})
	if !call.Is(err, "SignatureDoesNotMatch") || call.Retried(err) || calls.Load() != 1 {
		t.Fatalf("a signature mismatch gave %v after %d calls", err, calls.Load())
	}
	want := "the AWS call POST / to lambda signed for " + testRegion + " was refused with 403 SignatureDoesNotMatch"
	if err.Error() != want {
		t.Fatalf("the refusal reads %q", err)
	}
}

func TestAnUnreachedServiceIsRetriedAndNamesNoValue(t *testing.T) {
	client := &call.Client{
		Settings: aws.Settings{Endpoint: "http://127.0.0.1:1"}, Host: "s3", Service: "s3",
		Clock: scheduler.NewManualClock(time.Now()), Retry: call.Retry{
			Attempts: 2,
			Jitter:   func(time.Duration) time.Duration { return 0 },
		},
	}
	_, err := client.Do(context.Background(), call.Request{Method: http.MethodPut, Path: "/b", Body: []byte("v")})
	if !call.Retried(err) || !strings.Contains(err.Error(), "did not reach") {
		t.Fatalf("an unreached service gave %v", err)
	}
}

func TestATestRunNeverReachesANonLocalEndpoint(t *testing.T) {
	client := &call.Client{Settings: aws.Settings{Region: testRegion}, Host: lambdaService, Service: lambdaService}
	if _, err := client.Do(context.Background(), call.Request{Method: http.MethodGet, Path: "/"}); !errors.Is(err,
		aws.ErrNotLocal) {
		t.Fatalf("a test run reached the real host: %v", err)
	}
	if got := client.Base(); got != "https://lambda.eu-west-1.amazonaws.com" {
		t.Fatalf("the base is %q", got)
	}
	global := &call.Client{Global: "https://iam.amazonaws.com", Host: "iam"}
	if global.Base() != "https://iam.amazonaws.com" {
		t.Fatalf("a global service reached %q", global.Base())
	}
	bad := &call.Client{Settings: aws.Settings{Endpoint: "http://127.0.0.1:1/%zz"}, Host: "s3", Service: "s3"}
	if _, err := bad.Do(context.Background(), call.Request{Method: http.MethodGet, Path: "/"}); err == nil {
		t.Fatal("an unreadable address was sent to")
	}
	badMethod := &call.Client{Settings: aws.Settings{Endpoint: "http://127.0.0.1:1"}, Host: "s3", Service: "s3"}
	if _, err := badMethod.Do(context.Background(), call.Request{Method: "BAD METHOD", Path: "/"}); err == nil {
		t.Fatal("a bad method was sent")
	}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestTheCredentialsSourceIsEnvOrAPrefixedEnv(t *testing.T) {
	env := func(key string) string {
		return map[string]string{"ACME_AWS_ACCESS_KEY_ID": "p", "AWS_ACCESS_KEY_ID": "d"}[key]
	}
	plain, err := call.Source("env", env)
	if err != nil || plain(call.KeyAccess) != "d" {
		t.Fatalf("env gave %v", err)
	}
	prefixed, err := call.Source("env:ACME_", env)
	if err != nil || prefixed(call.KeyAccess) != "p" {
		t.Fatalf("env:ACME_ gave %v", err)
	}
	for _, source := range []string{"", "env:", "file:/x", "AKIA123"} {
		if _, err := call.Source(source, nil); !errors.Is(err, call.ErrSource) || strings.Contains(err.Error(), "AKIA") &&
			source != "AKIA123" {
			t.Fatalf("the source %q gave %v", source, err)
		}
	}
	if read, err := call.Source("env", nil); err != nil || read("x") != "" {
		t.Fatal("a nil environment is not empty")
	}
}
