package server_test

import (
	"net/http"
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

// loadThresholds reads the runs, the p95 and how many answer at once, as test/guard-load-acceptance.test.ts states
// them; the test runs only when that suite gives them, without the race detector.
func loadThresholds(t *testing.T) (int, time.Duration, int) {
	t.Helper()
	runs, runsErr := strconv.Atoi(os.Getenv("BAORI_LOAD_RUNS"))
	p95, p95Err := strconv.Atoi(os.Getenv("BAORI_LOAD_ANSWER_P95_MS"))
	answerers, answerersErr := strconv.Atoi(os.Getenv("BAORI_LOAD_ANSWERERS"))
	if runsErr != nil || p95Err != nil || answerersErr != nil {
		t.Skip("test/guard-load-acceptance.test.ts runs this with its stated thresholds")
	}
	return runs, time.Duration(p95) * time.Millisecond, answerers
}

func TestNFR1NFR4ApprovalAnswersUnderConcurrentLoadOnTheEmbeddedStoreAreAcknowledgedWithinTheP95(t *testing.T) {
	runs, threshold, answerers := loadThresholds(t)
	t.Setenv(storetest.Variable, storetest.Embedded)
	s := newSite(t)
	for range runs {
		s.startRefund()
	}
	s.engine.Wait()
	pending, err := s.store.PendingApprovals()
	if err != nil || len(pending) != runs {
		t.Fatalf("%d runs left %d approvals pending (%v)", runs, len(pending), err)
	}
	took := answerTogether(t, s, pending, answerers)
	s.engine.Wait()
	slices.Sort(took)
	p95 := took[len(took)*95/100]
	t.Logf("%d runs on the embedded store, %d answering at once: p95 %s, threshold %s", runs, answerers, p95, threshold)
	if p95 > threshold {
		t.Fatalf("approval answers took %s at p95 over %d runs, the threshold is %s", p95, runs, threshold)
	}
}

// answerTogether answers every approval through the API, the given number of people at once released together, and
// gives how long each answer took to be acknowledged.
func answerTogether(t *testing.T, s *site, pending []store.Approval, answerers int) []time.Duration {
	t.Helper()
	queue := make(chan string, len(pending))
	for _, approval := range pending {
		queue <- approval.ID
	}
	close(queue)
	took := make([]time.Duration, 0, len(pending))
	var mu sync.Mutex
	var answering sync.WaitGroup
	barrier := make(chan struct{})
	for range answerers {
		answering.Go(func() {
			<-barrier
			for id := range queue {
				started := time.Now()
				status, body := s.do(http.MethodPost, "/api/approvals/"+id, `{"decision":"approved","by":"sara","revision":1}`)
				spent := time.Since(started)
				if status != http.StatusOK {
					t.Errorf("answering %s gave %d %s", id, status, body)
				}
				mu.Lock()
				took = append(took, spent)
				mu.Unlock()
			}
		})
	}
	close(barrier)
	answering.Wait()
	return took
}
