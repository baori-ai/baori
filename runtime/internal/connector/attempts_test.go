package connector_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
)

func refund() map[string]any {
	return map[string]any{chargeField: chargeID, "metadata": map[string]any{"b": "2", "a": []any{"x"}}}
}

func operation() context.Context {
	return connector.WithOperation(context.Background(), "op-7")
}

func TestAC10AWriteWithNoMechanismThatDropsAfterExecutingIsUnknownAndSentOnce(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Execute: true, Drop: true})
	_, err := l.run(operation(), t, messageOut, map[string]any{textField: "hi"})
	if err == nil || isStated(err) {
		t.Errorf("a dropped write must leave its outcome unknown, got %v", err)
	}
	if len(l.server.Seen()) != 1 || l.server.Executed() != 1 {
		t.Errorf("one request and one execution, got %d and %d", len(l.server.Seen()), l.server.Executed())
	}
}

func TestAC11AWriteWhoseDialIsRefusedFailsAsKnownNotSent(t *testing.T) {
	l := newLive(t, nil)
	l.executor.Source.Fence.Resolver = vendortest.NewResolver().Answer(vendorHost, "10.0.0.1")
	_, err := l.run(operation(), t, messageOut, map[string]any{textField: "hi"})
	if !isStated(err) || !errors.Is(err, connections.ErrFenced) && !strings.Contains(err.Error(), "before it left") {
		t.Errorf("a refused dial must be a stated failure, never unknown, got %v", err)
	}
	l.server.Close()
	l.executor.Source.Fence.Resolver = vendortest.NewResolver().Answer(vendorHost, "203.0.113.10")
	if _, err := l.run(operation(), t, messageOut, map[string]any{textField: "hi"}); !isStated(err) {
		t.Errorf("a dial that fails before a byte leaves must be stated, got %v", err)
	}
}

func TestAC12AnIdempotentWriteRetriedTwiceExecutesOnceWithOneKeyAndOneBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Status: http.StatusServiceUnavailable},
			vendortest.Answer{Execute: true, Drop: true, Body: `{"id":"re_1"}`},
			vendortest.Answer{Execute: true, Body: `{"id":"re_2"}`})
		output, err := l.run(operation(), t, refundPost, refund())
		if err != nil || output.(map[string]any)["id"] != "re_1" {
			t.Fatalf("the step must settle with the replayed first result, got %v %v", output, err)
		}
		seen := l.server.Seen()
		if len(seen) != 3 || l.server.Executed() != 1 {
			t.Fatalf("three requests and one execution, got %d and %d", len(seen), l.server.Executed())
		}
		for _, one := range seen {
			if one.Header.Get(vendortest.IdempotencyHeader) != "op-7" || !bytes.Equal(one.Body, seen[0].Body) ||
				one.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Errorf("every attempt must carry the operation id and the same body, got %+v", one)
			}
		}
		if string(seen[0].Body) != "charge=ch_1&metadata%5Ba%5D%5B0%5D=x&metadata%5Bb%5D=2" {
			t.Errorf("the body must be a form, got %s", seen[0].Body)
		}
	})
}

func TestAC14AnIdempotentWriteWhoseReaskAlsoDropsParksAfterTwoRequests(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Execute: true, Drop: true})
	_, err := l.run(operation(), t, refundPost, refund())
	if err == nil || isStated(err) || len(l.server.Seen()) != 2 || l.server.Executed() != 1 {
		t.Errorf("unknown after two requests and one execution, got %v, %d and %d", err, len(l.server.Seen()),
			l.server.Executed())
	}
}

func parksOnce(t *testing.T, l *live, err error, requests int) {
	t.Helper()
	if err == nil || isStated(err) {
		t.Errorf("a write unknown at its first attempt must park, got %v", err)
	}
	if len(l.server.Seen()) != requests || l.server.Executed() != 1 {
		t.Errorf("%d requests and one execution, got %d and %d", requests, len(l.server.Seen()), l.server.Executed())
	}
}

func TestAC14AReaskAnswered409ForAKeyInProgressParksAndExecutesOnce(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Execute: true, Drop: true},
		vendortest.Answer{Status: http.StatusConflict, Body: `{"error":"in progress"}`, Busy: true})
	_, err := l.run(operation(), t, refundPost, refund())
	parksOnce(t, l, err, 2)
}

func TestAC14AReaskAnswered503PastTheRetriesParksAndExecutesOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Execute: true, Drop: true},
			vendortest.Answer{Status: http.StatusServiceUnavailable, Busy: true})
		_, err := l.run(operation(), t, refundPost, refund())
		parksOnce(t, l, err, 3)
	})
}

func TestAC14AReaskThatRunsToTheDeadlineParksAndExecutesOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Execute: true, Drop: true}, vendortest.Answer{
			Status: http.StatusServiceUnavailable, Busy: true, Header: map[string]string{retryHeader: "30"},
		})
		ctx, cancel := context.WithTimeout(operation(), 10*time.Second)
		defer cancel()
		_, err := l.run(ctx, t, refundPost, refund())
		parksOnce(t, l, err, 2)
		if err != nil && !strings.Contains(err.Error(), "time limit") {
			t.Errorf("the sentence must name the time limit, got %v", err)
		}
	})
}

func TestAC16AReadWaitsAsRetryAfterSaysAndA400IsNotRetried(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Status: 503, Header: map[string]string{"Retry-After": "7"}},
			vendortest.Answer{Body: answerA})
		start := time.Now()
		if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); err != nil ||
			time.Since(start) != 7*time.Second {
			t.Errorf("the read must succeed after 7s, got %v after %s", err, time.Since(start))
		}
	})
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Status: 400})
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); !isStated(err) ||
		len(l.server.Seen()) != 1 {
		t.Errorf("a 400 must fail once as stated, got %v after %d", err, len(l.server.Seen()))
	}
}

func TestAC17AReadThatKeepsFailingStopsAtTheTimeLimitWithTheRedactedLastFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		five := 5
		l := newLive(t, &connections.Live{Retries: &five})
		l.server.Script(vendortest.Answer{Status: 503, Header: map[string]string{"Retry-After": "4"}})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := l.run(ctx, t, thingGet, map[string]any{"id": "a"})
		if !isStated(err) || !strings.Contains(err.Error(), "reached the step's time limit") ||
			!strings.Contains(err.Error(), "answered 503") || strings.Contains(err.Error(), vendorKey) {
			t.Errorf("the read must end with the time limit and the last failure, got %v", err)
		}
		if len(l.server.Seen()) != 3 {
			t.Errorf("three attempts fit in 10s with 4s waits, got %d", len(l.server.Seen()))
		}
	})
}

func TestAC7AnAnswerAt45sUnderA60sDeadlineFinishesWithTheDeadlineOnTheRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Delay: 45 * time.Second, Body: answerA})
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		deadline, _ := ctx.Deadline()
		var seen time.Time
		l.executor.Doer = func(name string) connector.Doer {
			return doerFunc(func(request *http.Request) (*http.Response, error) {
				seen, _ = request.Context().Deadline()
				client := &http.Client{Transport: l.executor.Source.Table.Network(name, l.executor.Source.Fence, 0)}
				return client.Do(request) //nolint:gosec // the fixture vendor, reached through the fence
			})
		}
		if _, err := l.run(ctx, t, thingGet, map[string]any{"id": "a"}); err != nil || !seen.Equal(deadline) {
			t.Errorf("the call must finish with the plan's deadline, got %v and %s for %s", err, seen, deadline)
		}
	})
}

func TestAC8AnAnswerAt20sUnderA10sDeadlineFailsAt10sWithTheTimeLimitSentence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Delay: 20 * time.Second, Body: answerA})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		start := time.Now()
		_, err := l.run(ctx, t, thingGet, map[string]any{"id": "a"})
		if !isStated(err) || !strings.Contains(err.Error(), "time limit") || time.Since(start) != 10*time.Second {
			t.Errorf("the step must fail at 10s with the time limit, got %v after %s", err, time.Since(start))
		}
	})
}

func TestACallLeavesNoIdleConnectionAndNoGoroutineBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		l.server.Script(vendortest.Answer{Status: http.StatusServiceUnavailable}, vendortest.Answer{Body: answerA})
		synctest.Wait()
		before := callGoroutines()
		if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); err != nil {
			t.Fatalf("the read must succeed on its second attempt, got %v", err)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if open, after := l.server.Open(), callGoroutines(); open != 0 || after > before {
			t.Errorf("no connection and no goroutine may stay, got %d open and %d goroutines over %d", open, after,
				before)
		}
	})
}

func callGoroutines() int {
	buf := make([]byte, 1<<20)
	stacks := string(buf[:runtime.Stack(buf, true)])
	count := 0
	for stack := range strings.SplitSeq(stacks, "\n\n") {
		if strings.Contains(stack, "net/http.(*persistConn)") || strings.Contains(stack, "connector/vendortest.") {
			count++
		}
	}
	return count
}

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestAReadRateLimitedWithNoRetryAfterIsRetriedAsBeforeForAConnectorThatOptsOutOfNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		busy := vendortest.Answer{Status: http.StatusTooManyRequests, Body: `{"error":{"type":"rate_limit_error"}}`}
		l.server.Script(busy, busy, vendortest.Answer{Body: answerA})
		if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); err != nil ||
			len(l.server.Seen()) != 3 {
			t.Errorf("the read must succeed on its third request, got %v after %d", err, len(l.server.Seen()))
		}
		l.server.Script(busy, busy, busy)
		_, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"})
		if !isStated(err) || !strings.Contains(err.Error(), "rate limited") || strings.Contains(err.Error(), "Try") ||
			len(l.server.Seen()) != 6 {
			t.Errorf("the retries must run out as before, got %v after %d", err, len(l.server.Seen()))
		}
	})
}

// @obligation AC-20
// TestAC20A403NamingAScopeOrARecordStatesThatCauseAndNotTheCredentials proves a 403 that says what is missing is told
// as that, without the vendor's own words, and that one which says nothing keeps pointing at the credentials.
func TestAC20A403NamingAScopeOrARecordStatesThatCauseAndNotTheCredentials(t *testing.T) {
	const scope, record, silent = "lacks a scope", "no right to this record", "Check its credentials"
	for name, c := range map[string]struct {
		header map[string]string
		body   string
		want   string
	}{
		"the OAuth challenge": {
			map[string]string{"WWW-Authenticate": `Bearer error="insufficient_scope", scope="refunds:write"`}, "", scope,
		},
		"HubSpot":           {nil, `{"category":"MISSING_SCOPES","message":"vendor-words"}`, scope},
		"Google":            {nil, `{"error":{"message":"Request had insufficient authentication scopes."}}`, scope},
		"Telegram":          {nil, `{"ok":false,"description":"Forbidden: bot is not a member of the channel chat"}`, record},
		"GitHub":            {nil, `{"message":"Resource not accessible by integration"}`, record},
		"a denied record":   {nil, `{"error":"You do not have permission to view this ticket"}`, record},
		"a silent 403":      {nil, `{"error":"Forbidden","description":"vendor-words"}`, silent},
		"a 403 not in JSON": {nil, "", silent},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLive(t, nil)
			l.server.Script(vendortest.Answer{Status: http.StatusForbidden, Header: c.header, Body: c.body})
			_, err := l.run(operation(), t, refundPost, refund())
			if !isStated(err) || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "403") {
				t.Fatalf("got %v, want a stated 403 holding %q", err, c.want)
			}
			blamed := strings.Contains(err.Error(), "credentials")
			if want := c.want == silent; blamed != want || errors.Is(err, connector.ErrSignIn) != want {
				t.Errorf("told as a sign-in fault: %v, want %v: %v", blamed, want, err)
			}
			if strings.Contains(err.Error(), "vendor-words") {
				t.Errorf("the vendor's own words reached the sentence: %v", err)
			}
		})
	}
}

// @obligation AC-59
func TestAC59A429OfAToolCallIsToldToTheLoopItIsMadeInEvenWhenARetrySucceeds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLive(t, nil)
		busy := vendortest.Answer{Status: http.StatusTooManyRequests, Header: map[string]string{retryHeader: "2"}}
		l.server.Script(busy, vendortest.Answer{Body: answerA}, vendortest.Answer{Body: answerA})
		ctx, seen := ratelimit.Watch(context.Background())
		for _, want := range []bool{true, false} {
			if _, err := l.run(ctx, t, thingGet, map[string]any{"id": "a"}); err != nil || seen.Take() != want {
				t.Errorf("the read gave %v, want a rate limit told: %v", err, want)
			}
		}
	})
}
