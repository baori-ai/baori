package server_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

func (h *hookSite) keyed(body, key string) answer {
	return h.post("/support/refunds", body, map[string]string{
		"Authorization": "Bearer " + keys.DevKey, door.IdempotencyKey: key,
	})
}

func TestAC7AC9FiftyParallelPostsWithOneIdempotencyKeyGetOneRun(t *testing.T) {
	h := newHookSite(t)
	var group sync.WaitGroup
	ids := make([]string, 50)
	for i := range 50 {
		group.Go(func() { ids[i] = field(t, h.keyed(ticketInput(), "order-1042").body, "runId") })
	}
	group.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("got run ids %v, want one", ids)
		}
	}
	if h.runCount() != 1 {
		t.Errorf("%d runs started, want 1", h.runCount())
	}
	if got := h.keyed(ticketInput(), "order-1042"); got.header.Get(door.Replayed) != trueText {
		t.Errorf("a replay was not marked: %v", got.header)
	}
	h.clock.move(door.RepeatWindow)
	if got := field(t, h.keyed(ticketInput(), "order-1042").body, "runId"); got == ids[0] {
		t.Error("a key after the window answered the old run")
	}
}

func TestAC12AnIdempotencyKeyWithADifferentBodyIs422(t *testing.T) {
	h := newHookSite(t)
	expect(t, "the first call", h.keyed(ticketInput(), "k-1").status, http.StatusAccepted)
	other := strings.Replace(ticketInput(), `"subject":"s"`, `"subject":"t"`, 1)
	got := h.keyed(other, "k-1")
	if got.status != http.StatusUnprocessableEntity || got.body != sentenceOf(door.OtherRequest) {
		t.Errorf("got %d %s", got.status, got.body)
	}
	changed := h.send(h.signed(ticketInput(), "inv-1"))
	expect(t, "the first delivery", changed.status, http.StatusAccepted)
	h.clock.move(time.Second)
	again := h.send(h.signed(other, "inv-1"))
	expect(t, "a delivery id with another body", again.body, sentenceOf(door.OtherDelivery))
}

func TestAC29FR39HTTPInputThatFailsIsStill400AndNoKeyBehavesAsBefore(t *testing.T) {
	h := newHookSite(t)
	got := h.keyed(`{"id":"1"}`, "")
	expect(t, "a bad http input", got.status, http.StatusBadRequest)
	first, second := h.keyed(ticketInput(), ""), h.keyed(ticketInput(), "")
	if field(t, first.body, "runId") == field(t, second.body, "runId") || second.header.Get(door.Replayed) != "" {
		t.Error("two calls with no key were treated as a repeat")
	}
}

func TestINV6OneIdempotencyKeyFromTwoCallersStartsTwoRuns(t *testing.T) {
	s, _, _ := routedSite(t)
	post := func(key string) string {
		got := s.fetchKeyed("/support/refunds", key, ticketInput(), "shared-key")
		return field(t, got.body, "runId")
	}
	desk, refundOnly := post(s.keys.desk), post(s.keys.refundOnly)
	if desk == "" || desk == refundOnly {
		t.Errorf("got %q and %q, want two runs", desk, refundOnly)
	}
	if again := post(s.keys.desk); again != desk {
		t.Errorf("the first caller's repeat got %q, want %q", again, desk)
	}
}

func (s *site) fetchKeyed(path, bearer, body, idempotency string) answer {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set(door.IdempotencyKey, idempotency)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(resp)
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	return answer{status: resp.StatusCode, body: string(data), header: resp.Header}
}
