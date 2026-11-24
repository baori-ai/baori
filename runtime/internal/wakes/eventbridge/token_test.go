package eventbridge_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

func queryOf(t *testing.T, raw string) url.Values {
	t.Helper()
	values, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	return values
}

// tokenOf is the client token a request carries: the body's ClientToken on a create or update, the clientToken
// query on a delete.
func tokenOf(t *testing.T, method string, query string, body []byte) string {
	t.Helper()
	if method == http.MethodDelete {
		return queryOf(t, query).Get("clientToken")
	}
	token, _ := bodyOf(t, body)["ClientToken"].(string)
	return token
}

// TestAC5EveryScheduleCallCarriesItsOwnClientToken covers the real-AWS refusal "ClientToken cannot be empty.": every
// create, update and delete carries a client token, a retried request carries the same one, and two calls with the
// same body carry different ones, so arming a wake again after it was cancelled is applied, not replayed.
func TestAC5EveryScheduleCallCarriesItsOwnClientToken(t *testing.T) {
	f := newFake(t)
	client, _ := driver(t, f)
	ctx := context.Background()
	at := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	once := wakes.Wake{Kind: wakes.KindSweep, Name: "expire-approval_1", At: at}
	f.script = []answer{{status: http.StatusInternalServerError, code: "InternalServerException"}}
	for _, step := range []func() error{
		func() error { return client.Once(ctx, once) },
		func() error { return client.Once(ctx, once) },
		func() error { return client.Cancel(ctx, once) },
		func() error { return client.Once(ctx, once) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	tokens := make([]string, 0, len(f.seen))
	for _, seen := range f.seen {
		token := tokenOf(t, seen.Method, seen.Query, seen.Body)
		if len(token) != 32 {
			t.Fatalf("%s %s carries client token %q, want 32 hex characters", seen.Method, seen.Path, token)
		}
		tokens = append(tokens, token)
	}
	// 0 and 1 are the throttled create and its retry, 2 the create's conflict, 3 the update, 4 the delete, 5 the
	// create after it.
	for _, tc := range []struct {
		name       string
		a, b       int
		wantSameAs bool
	}{
		{"a retry reuses its token", 0, 1, true},
		{"the update after a conflict has its own token", 2, 3, false},
		{"a second arm has its own token", 1, 2, false},
		{"arming again after a cancel has its own token", 0, 5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tokens[tc.a] == tokens[tc.b]; got != tc.wantSameAs {
				t.Fatalf("tokens %d and %d equal: got %v, want %v (%v)", tc.a, tc.b, got, tc.wantSameAs, tokens)
			}
		})
	}
}
