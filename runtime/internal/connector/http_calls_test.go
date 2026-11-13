package connector_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

func TestAC34ARateLimitedSourceIsWaitedForAsToldAndRetriedABoundedNumberOfTimes(t *testing.T) {
	var waits []time.Duration
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		return reply{status: 429, headers: map[string]string{retryHeader: "7"}}
	}}
	calls := executor(doer)
	calls.Sleep = func(_ context.Context, wait time.Duration) error {
		waits = append(waits, wait)
		return nil
	}
	_, err := calls.Call(context.Background(), "drive/list-files", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("want a rate-limited failure after the retries, got %v", err)
	}
	if len(waits) != 3 || waits[0] != 7*time.Second {
		t.Fatalf("want three waits of the seven seconds told, got %v", waits)
	}
	if tally := calls.Tally(); tally.Calls != 4 || tally.Retries != 3 || tally.Waits != 4 {
		t.Fatalf("want counts of four calls, three retries and four waits, got %+v", tally)
	}
}

func TestAC34ACallThatDoesNotAnswerStopsAtItsTimeout(t *testing.T) {
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		<-request.Context().Done()
		return reply{}
	}}
	calls := executor(doer)
	calls.Timeout, calls.Retries = 10*time.Millisecond, 1
	started := time.Now()
	_, err := calls.Call(context.Background(), "drive/list-files", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "took longer than") || time.Since(started) > 5*time.Second {
		t.Fatalf("want the call stopped at its timeout, got %v", err)
	}
	if calls.Tally().Timeouts != 2 {
		t.Fatalf("want two timeouts counted, got %+v", calls.Tally())
	}
}

func TestFR18ARedirectToADeclaredHostIsFollowedWithoutTheCredential(t *testing.T) {
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		if request.URL.Host == "files.example" {
			return reply{status: 302, headers: map[string]string{locationHeader: "https://download.example/blob/1"}}
		}
		return reply{status: 200, headers: map[string]string{contentType: "text/markdown"}, body: "# Returns\n"}
	}}
	output, err := executor(doer).Call(context.Background(), "drive/read-file", map[string]any{fileField: "a b"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := output.(map[string]any)
	if got[connector.FieldContent] != "# Returns\n" || got[connector.FieldMediaType] != "text/markdown" {
		t.Fatalf("want the text and its media type, got %v", got)
	}
	if doer.sent[1].URL.Path != "/files/a b" || doer.sent[2].Header.Get("Authorization") != "" {
		t.Fatalf("want the path filled and the download sent with no credential")
	}
}

func TestFR18ARedirectOutsideTheDeclaredHostsIsRefused(t *testing.T) {
	doer := &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		return reply{status: 302, headers: map[string]string{locationHeader: "https://evil.example/x"}}
	}}
	calls := executor(doer)
	calls.Retries = 3
	_, err := calls.Call(context.Background(), "drive/read-file", map[string]any{fileField: "1"})
	if !errors.Is(err, connections.ErrHostRefused) && (err == nil || !strings.Contains(err.Error(), "may reach only")) {
		t.Fatalf("want the redirect refused, got %v", err)
	}
	for _, request := range doer.sent {
		if request.URL.Host == "evil.example" {
			t.Fatal("a request left for a host the connection does not declare")
		}
	}
	if sentTo(doer, "files.example") != 1 {
		t.Fatalf("a refused redirect was retried: %d calls to the source", sentTo(doer, "files.example"))
	}
}

func sentTo(doer *recorder, host string) int {
	count := 0
	for _, request := range doer.sent {
		if request.URL.Host == host {
			count++
		}
	}
	return count
}

func TestFR18EveryOtherPackageToolIsRefusedBeforeAnyKeyIsRead(t *testing.T) {
	doer := &recorder{replies: func(*http.Request, int) reply { return reply{status: 200} }}
	calls := executor(doer)
	calls.Source.Env = func(string) string { t.Fatal("a key was read"); return "" }
	for _, grant := range []string{"drive/share-file", "drive/unknown"} {
		if _, err := calls.Call(context.Background(), grant, map[string]any{}); !errors.Is(err, connector.ErrNotSource) {
			t.Fatalf("want %s refused, got %v", grant, err)
		}
	}
	if len(doer.sent) != 0 {
		t.Fatal("a refused tool reached the network")
	}
}
