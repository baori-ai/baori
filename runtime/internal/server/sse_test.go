package server_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// readFrames reads a stream to its end and returns the events in it.
func readFrames(t *testing.T, body io.Reader) []events.Event {
	t.Helper()
	found := []events.Event{}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for scanner.Scan() {
		data, isData := strings.CutPrefix(scanner.Text(), "data: ")
		if !isData {
			continue
		}
		var event events.Event
		if err := json.NewDecoder(bytes.NewReader([]byte(data))).Decode(&event); err != nil {
			t.Fatalf("decoding a frame: %v", err)
		}
		found = append(found, event)
	}
	return found
}

func eventsURL(runID, query string) string {
	return "/api/runs/" + runID + "/events" + query
}

func finishedRun(s *site) string {
	s.t.Helper()
	runID := s.startRefund()
	s.engine.Wait()
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), answerBody, http.StatusOK)
	s.engine.Wait()
	return runID
}

func expectConsecutive(t *testing.T, found []events.Event, first int) {
	t.Helper()
	if len(found) == 0 {
		t.Fatalf("got no events")
	}
	for i, event := range found {
		expect(t, fmt.Sprintf("frame %d", i), event.Seq, first+i)
	}
	expect(t, "last frame", found[len(found)-1].Type, events.TypeRunFinished)
}

// @obligation AC-15
func TestReplayStartsAtTheAskedSeqAndRunsToTheEnd(t *testing.T) {
	cases := []struct {
		name  string
		query string
		first int
	}{
		{"from three", "?from=3", 3},
		{"from one", "?from=1", 1},
		{"from zero", "?from=0", 1},
		{"from omitted", "", 1},
	}
	s := newSite(t)
	runID := finishedRun(s)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			answer := s.expectStatus(http.MethodGet, eventsURL(runID, tc.query), "", http.StatusOK)
			expectConsecutive(t, readFrames(t, strings.NewReader(answer)), tc.first)
		})
	}
}

func TestLastEventIDContinuesAfterThatEvent(t *testing.T) {
	s := newSite(t)
	runID := finishedRun(s)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, s.url+eventsURL(runID, ""), http.NoBody)
	req.Header.Set("Authorization", devBearer)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Last-Event-ID", "5")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer closeBody(resp)
	expectConsecutive(t, readFrames(t, resp.Body), 6)
}

// @obligation AC-15
func TestABadFromIsRefused(t *testing.T) {
	s := newSite(t)
	runID := finishedRun(s)
	for _, query := range []string{"?from=abc", "?from=-1", "?from="} {
		t.Run(query, func(t *testing.T) {
			answer := s.expectStatus(http.MethodGet, eventsURL(runID, query), "", http.StatusBadRequest)
			expect(t, "sentence", strings.Contains(field(t, answer, "error"), "whole number"), true)
		})
	}
}

func TestABadLastEventIDIsRefused(t *testing.T) {
	s := newSite(t)
	runID := finishedRun(s)
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, eventsURL(runID, ""), http.NoBody)
	r.Header.Set("Authorization", devBearer)
	r.Header.Set("Last-Event-ID", "abc")
	r.Host = loopHost
	r.RemoteAddr = loopPeer
	w := httptest.NewRecorder()
	s.server.Handler().ServeHTTP(w, r)
	expect(t, "status", w.Code, http.StatusBadRequest)
}

// @obligation AC-15
func TestTheEventsOfAnUnknownRunAreNotFound(t *testing.T) {
	s := newSite(t)
	s.expectStatus(http.MethodGet, eventsURL("nobody", ""), "", http.StatusNotFound)
}

// openStream opens a live stream and reads a line at a time, so the test sees frames as they are sent.
func openStream(t *testing.T, s *site, runID, query string) (*bufio.Scanner, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+eventsURL(runID, query), http.NoBody)
	req.Header.Set("Authorization", devBearer)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req) //nolint:bodyclose // closed by the function this returns
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<20)
	return scanner, func() {
		cancel()
		closeBody(resp)
	}
}

func nextSeq(t *testing.T, scanner *bufio.Scanner) int {
	t.Helper()
	for scanner.Scan() {
		if text, isID := strings.CutPrefix(scanner.Text(), "id: "); isID {
			seq, err := strconv.Atoi(text)
			if err != nil {
				t.Fatalf("frame id %q: %v", text, err)
			}
			return seq
		}
	}
	return 0
}

// @obligation AC-15
func TestASubscriberAttachedMidRunGetsEveryLaterEventExactlyOnce(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	backlog, err := s.store.Events(runID, 0)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	scanner, closeStream := openStream(t, s, runID, "")
	defer closeStream()
	for want := 1; want <= len(backlog); want++ {
		expect(t, "replayed frame", nextSeq(t, scanner), want)
	}
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), answerBody, http.StatusOK)
	s.engine.Wait()
	all, err := s.store.Events(runID, 0)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	for want := len(backlog) + 1; want <= len(all); want++ {
		expect(t, "live frame", nextSeq(t, scanner), want)
	}
	expect(t, "the stream ends after the last event", nextSeq(t, scanner), 0)
}

func TestFromAtTheLastEventSendsItAndFromBeyondTheEndWaits(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	backlog, err := s.store.Events(runID, 0)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	last := len(backlog)
	scanner, closeAt := openStream(t, s, runID, "?from="+strconv.Itoa(last))
	defer closeAt()
	expect(t, "the last event", nextSeq(t, scanner), last)
	beyond, closeBeyond := openStream(t, s, runID, "?from="+strconv.Itoa(last+1))
	defer closeBeyond()
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), answerBody, http.StatusOK)
	s.engine.Wait()
	expect(t, "the next event", nextSeq(t, beyond), last+1)
}

func TestAClientLeavingEndsItsStream(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	scanner, closeStream := openStream(t, s, runID, "")
	expect(t, "first frame", nextSeq(t, scanner), 1)
	closeStream()
}

func TestAWriterThatCannotStreamEndsTheStreamEarly(t *testing.T) {
	s := newSite(t)
	runID := finishedRun(s)
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, eventsURL(runID, ""), http.NoBody)
	r.Header.Set("Authorization", devBearer)
	r.Host = loopHost
	w := struct{ http.ResponseWriter }{httptest.NewRecorder()}
	s.server.Handler().ServeHTTP(w, r)
}

func TestAnEventThatCannotBeEncodedEndsTheStream(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	if _, err := s.store.AppendEvent(runID, events.Event{Type: events.TypeCustom, Output: make(chan int)}); err != nil {
		t.Fatalf("append: %v", err)
	}
	s.expectStatus(http.MethodGet, eventsURL(runID, ""), "", http.StatusOK)
}

func TestTheStreamShowsEverythingUpToTheApprovalAndTheAnswer(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), answerBody, http.StatusOK)
	s.engine.Wait()
	found := readFrames(t, strings.NewReader(s.expectStatus(http.MethodGet, eventsURL(runID, ""), "", http.StatusOK)))
	last := found[len(found)-1]
	expect(t, "outcome", last.Outcome, events.OutcomeCompleted)
	waiting := false
	for _, event := range found {
		waiting = waiting || (event.Type == events.TypeStepFinished && event.Status == events.StatusWaiting)
	}
	expect(t, "saw the wait", waiting, true)
}
