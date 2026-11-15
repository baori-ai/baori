package connector_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

const (
	retryHeader    = "Retry-After"
	locationHeader = "Location"
	listGrant      = "drive/list-files"
)

func answering(status int, headers map[string]string, body string) *recorder {
	return &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		return reply{status: status, headers: headers, body: body}
	}}
}

func TestAC10AForgottenResumeMarkerIsToldApartAsGone(t *testing.T) {
	_, err := executor(answering(410, nil, "")).Call(context.Background(), listGrant, map[string]any{})
	if !errors.Is(err, connector.ErrGone) || errors.Is(err, connector.ErrNotGiven) {
		t.Fatalf("want a gone marker, got %v", err)
	}
}

func TestAC10ADocumentTheFarSideWillNotGiveIsToldApart(t *testing.T) {
	for _, status := range []int{400, 404, 406} {
		calls := executor(answering(status, nil, ""))
		_, err := calls.Call(context.Background(), "drive/read-file", map[string]any{fileField: "f"})
		if !errors.Is(err, connector.ErrNotGiven) {
			t.Fatalf("want %d told apart as not given, got %v", status, err)
		}
	}
	_, err := executor(answering(500, nil, "")).Call(context.Background(), listGrant, map[string]any{})
	if err == nil || errors.Is(err, connector.ErrNotGiven) || errors.Is(err, connector.ErrGone) {
		t.Fatalf("want a plain failure for 500, got %v", err)
	}
}

func TestAC10ASignInRefusedAtTheCallIsToldApart(t *testing.T) {
	_, err := executor(answering(401, nil, "")).Call(context.Background(), listGrant, map[string]any{})
	if !errors.Is(err, connector.ErrSignIn) {
		t.Fatalf("want a refused sign-in, got %v", err)
	}
}

func TestFR18AFixedInputFieldIsSentAsItsOneValue(t *testing.T) {
	doer := answering(200, map[string]string{contentType: "text/plain"}, "Worn shoes come back.")
	calls := executor(doer)
	read := calls.Tools.Tools["drive/read-file"]
	read.Input = json.RawMessage(`{"type":"object","properties":{"fileId":{"type":"string"},` +
		`"alt":{"type":"string","const":"media"}},"required":["fileId"]}`)
	calls.Tools.Tools["drive/read-file"] = read
	if _, err := calls.Call(context.Background(), "drive/read-file", map[string]any{fileField: "f"}); err != nil {
		t.Fatal(err)
	}
	if got := doer.sent[0].URL.RawQuery; got != "alt=media" {
		t.Fatalf("want the fixed query sent, got %q", got)
	}
}

func TestFR18AnInputTheSchemaRefusesAndAPathItCannotFillAreRefusedBeforeAnyCall(t *testing.T) {
	doer := answering(200, map[string]string{contentType: jsonType}, `{}`)
	calls := executor(doer)
	strict := calls.Tools.Tools["drive/read-file"]
	strict.Input = json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{}}`)
	calls.Tools.Tools["drive/read-file"] = strict
	if _, err := calls.Call(context.Background(), "drive/read-file", map[string]any{"x": 1}); err == nil {
		t.Fatal("want an input the schema refuses refused")
	}
	open := executor(doer)
	if _, err := open.Call(context.Background(), "drive/read-file", map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "path") {
		t.Fatalf("want a path it cannot fill refused, got %v", err)
	}
	if len(doer.sent) != 0 {
		t.Fatalf("want nothing sent, got %d sends", len(doer.sent))
	}
}

func TestFR18AJSONAnswerItCannotReadOrThatTheSchemaRefusesIsRefused(t *testing.T) {
	calls := executor(answering(200, map[string]string{contentType: jsonType}, `{`))
	_, err := calls.Call(context.Background(), listGrant, map[string]any{})
	if !errors.Is(err, connector.ErrAnswer) &&
		(err == nil || !strings.Contains(err.Error(), "cannot be read")) {
		t.Fatalf("want an unreadable answer refused, got %v", err)
	}
	strict := executor(answering(200, map[string]string{contentType: jsonType}, `{"x":1}`))
	listed := strict.Tools.Tools[listGrant]
	listed.Output = json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{}}`)
	strict.Tools.Tools[listGrant] = listed
	if _, err := strict.Call(context.Background(), listGrant, map[string]any{}); err == nil {
		t.Fatal("want an answer the schema refuses refused")
	}
}

func TestAC34ARateLimitWaitsOnTheClockAndAStoppedWaitEndsTheCall(t *testing.T) {
	calls := executor(answering(429, map[string]string{retryHeader: "0"}, ""))
	calls.Sleep, calls.Retries = nil, 1
	if _, err := calls.Call(context.Background(), listGrant, map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("want the retry made after the wait, got %v", err)
	}
	when := time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)
	stopped := executor(answering(503, map[string]string{retryHeader: when}, ""))
	stopped.Sleep = nil
	ctx, cancel := context.WithCancel(context.Background())
	stopped.Sleep = func(context.Context, time.Duration) error { cancel(); return context.Canceled }
	if _, err := stopped.Call(ctx, listGrant, map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "stopped while waiting") {
		t.Fatalf("want the call stopped while waiting, got %v", err)
	}
	waiting := executor(answering(503, nil, ""))
	waiting.Sleep = nil
	done, stop := context.WithCancel(context.Background())
	stop()
	if _, err := waiting.Call(done, listGrant, map[string]any{}); err == nil {
		t.Fatal("want a stopped context to end the call")
	}
}

func TestFR18TheGuardsOwnClientIsUsedWhenNoneIsGivenAndAStoppedCallSendsNothing(t *testing.T) {
	source := connector.Source{Table: driveTable(personSignIn()), Env: env}
	calls := &connector.Executor{Source: source, Tools: driveTools()}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := calls.Call(ctx, listGrant, map[string]any{})
	if err == nil || strings.Contains(err.Error(), refreshValue) || strings.Contains(err.Error(), secretValue) {
		t.Fatalf("want a stopped call with no secret, got %v", err)
	}
}

func TestFR21AMissingKeyAndAnUnknownSignInAreNamed(t *testing.T) {
	calls := executor(answering(200, nil, ""))
	calls.Source.Env = func(string) string { return "" }
	_, err := calls.Call(context.Background(), listGrant, map[string]any{})
	if !errors.Is(err, connector.ErrNoKey) &&
		(err == nil || !strings.Contains(err.Error(), "needs")) {
		t.Fatalf("want the missing key named, got %v", err)
	}
	odd := executor(answering(200, nil, ""))
	odd.Source.Table = driveTable(connections.SignIn{Kind: "smoke-signal"})
	if _, err := odd.Call(context.Background(), listGrant, map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "smoke-signal") {
		t.Fatalf("want the unknown sign-in named, got %v", err)
	}
}

func TestFR21AKeyInAnotherHeaderHasNoPrefixAndTheTokenAddressMustAnswer(t *testing.T) {
	keyed := driveTable(connections.SignIn{Kind: connections.SignInKey, Header: "X-Key", Prefix: "Token"})
	connection := keyed.Connections[driveName]
	connection.Env = []connections.EnvKey{{Setting: "key", Key: secretKey}}
	keyed.Connections[driveName] = connection
	plain := answering(200, map[string]string{contentType: jsonType}, `{}`)
	calls := executor(plain)
	calls.Source = connector.Source{Table: keyed, Env: env}
	if _, err := calls.Call(context.Background(), listGrant, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if plain.sent[0].Header.Get("X-Key") != "Token "+secretValue {
		t.Fatalf("want the key after its prefix, got %q", plain.sent[0].Header.Get("X-Key"))
	}
	silent := &recorder{replies: func(*http.Request, int) reply { return reply{} }}
	if _, err := executor(silent).Call(context.Background(), listGrant, map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("want a silent token address named, got %v", err)
	}
	bad := executor(silent)
	unusable := connections.SignIn{ //nolint:gosec // a test address, not a credential
		Kind: connections.SignInPerson, Token: "https://oauth2.example/\x7f",
	}
	bad.Source.Table = driveTable(unusable)
	if _, err := bad.Call(context.Background(), listGrant, map[string]any{}); err == nil {
		t.Fatal("want a token address that cannot be used refused")
	}
}

func TestFR18ASourceToolOfAConnectionWithNoSourceIsRefused(t *testing.T) {
	calls := executor(answering(200, nil, ""))
	connection := calls.Source.Table.Connections[driveName]
	connection.Source = nil
	calls.Source.Table.Connections[driveName] = connection
	_, err := calls.Call(context.Background(), listGrant, map[string]any{})
	if !errors.Is(err, connector.ErrNotSource) {
		t.Fatalf("want a connection with no source refused, got %v", err)
	}
	none := executor(answering(200, nil, ""))
	none.Source.Table = nil
	_, err = none.Call(context.Background(), listGrant, map[string]any{})
	if !errors.Is(err, connector.ErrNotSource) {
		t.Fatalf("want no table refused, got %v", err)
	}
}

func TestFR18ARedirectThatIsNotHTTPSOrNeverEndsIsRefused(t *testing.T) {
	for _, location := range []string{"http://download.example/x", "https://download.example/again"} {
		doer := &recorder{replies: func(request *http.Request, _ int) reply {
			if answer, ok := tokenReply(request); ok {
				return answer
			}
			return reply{status: 302, headers: map[string]string{locationHeader: location}}
		}}
		calls := executor(doer)
		calls.Retries = 3
		if _, err := calls.Call(context.Background(), "drive/read-file", map[string]any{fileField: "1"}); err == nil {
			t.Fatalf("want the redirect to %s refused", location)
		}
		if sentTo(doer, "files.example") != 1 {
			t.Fatalf("the refused redirect to %s was retried", location)
		}
	}
}

func TestTD01M7ASCNHKESVPMANSG3K6HJWXADriveFileThatDownloadsAsJSONIsRefused(t *testing.T) {
	calls := executor(answering(200, map[string]string{contentType: jsonType}, `{"note":"a file kept as JSON"}`))
	read := calls.Tools.Tools["drive/read-file"]
	read.Output = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["content","mediaType"],` +
		`"properties":{"content":{"type":"string"},"mediaType":{"type":"string"}}}`)
	calls.Tools.Tools["drive/read-file"] = read
	if _, err := calls.Call(context.Background(), "drive/read-file", map[string]any{fileField: "f"}); err == nil {
		t.Fatal("a file that downloads as JSON was read; the limit this pins is gone, so close its tech debt entry")
	}
}
