package sqs_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/sqs"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

const (
	accessDenied = "AccessDenied"
	createQueue  = "CreateQueue"
	getQueueURL  = "GetQueueUrl"
	off          = "false"
	targetPrefix = "AmazonSQS."
)

// newGuarded is newSQS with some operations refused with a code, as a refusing SQS answers them; every other
// operation reaches the fake SQS. The client never waits between retries.
func newGuarded(t *testing.T, refused map[string]string) (*fakeSQS, sqs.Client) {
	t.Helper()
	fake := &fakeSQS{queues: map[string]map[string]string{}, tags: map[string]map[string]string{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		operation := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), targetPrefix)
		code, refuse := refused[operation]
		if !refuse {
			fake.ServeHTTP(w, r)
			return
		}
		fake.mu.Lock()
		fake.calls = append(fake.calls, operation)
		fake.mu.Unlock()
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"__type":"com.amazonaws.sqs#` + code + `"}`))
	}))
	t.Cleanup(server.Close)
	return fake, sqs.Client{Call: &call.Client{
		Settings: aws.Settings{Region: region, Endpoint: server.URL}, Host: sqs.Service, Service: sqs.Service,
		Credentials: func(string) string { return "x" },
		Clock:       scheduler.NewManualClock(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)),
		Retry:       call.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
	}}
}

func TestARefusedDeadLetterQueueStopsBeforeTheQueueIsMade(t *testing.T) {
	fake, client := newGuarded(t, map[string]string{createQueue: accessDenied})
	if err := client.Ensure(t.Context(), queues()); !call.Is(err, accessDenied) {
		t.Fatalf("a refused dead-letter queue gave %v", err)
	}
	if got := strings.Join(fake.calls, ","); got != createQueue || len(fake.queues) != 0 {
		t.Fatalf("a refused dead-letter queue went on to %s with %v", got, fake.queues)
	}
}

func TestAQueueThereWhoseAddressCannotBeReadIsNotSet(t *testing.T) {
	fake, client := newGuarded(t, map[string]string{getQueueURL: accessDenied})
	q := queues()
	fake.queues[q.Dead] = map[string]string{"SqsManagedSseEnabled": off}
	if err := client.Ensure(t.Context(), q); !call.Is(err, accessDenied) {
		t.Fatalf("a queue whose address was refused gave %v", err)
	}
	if got := strings.Join(fake.calls, ","); got != createQueue+","+getQueueURL {
		t.Fatalf("the calls were %s", got)
	}
	if fake.queues[q.Dead]["SqsManagedSseEnabled"] != off || len(fake.queues) != 1 {
		t.Fatalf("the queues were changed to %v", fake.queues)
	}
}

func TestAQueueTakenUnderTheQueryNameIsAlsoBroughtToTheseAttributes(t *testing.T) {
	fake, client := newGuarded(t, map[string]string{createQueue: "QueueAlreadyExists"})
	q := queues()
	fake.queues[q.Dead] = map[string]string{}
	fake.queues[q.Queue] = map[string]string{}
	if err := client.Ensure(t.Context(), q); err != nil {
		t.Fatalf("a queue taken under the query name gave %v", err)
	}
	dead, queue := sqs.Attributes(q)
	if fake.queues[q.Dead]["MessageRetentionPeriod"] != dead["MessageRetentionPeriod"] ||
		fake.queues[q.Queue]["RedrivePolicy"] != queue["RedrivePolicy"] {
		t.Fatalf("the queues hold %v", fake.queues)
	}
}

func TestAThrottledCreateIsRetriedUntilSQSAnswers(t *testing.T) {
	fake, client := newSQS(t)
	throttled := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if throttled.Add(1) <= 2 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"com.amazonaws.sqs#ThrottlingException"}`))
			return
		}
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	client.Call.Settings.Endpoint = server.URL
	client.Call.Clock = scheduler.NewManualClock(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	client.Call.Retry = call.Retry{Jitter: func(time.Duration) time.Duration { return 0 }}
	if err := client.Ensure(t.Context(), queues()); err != nil || throttled.Load() != 4 || len(fake.calls) != 2 ||
		len(fake.queues) != 2 {
		t.Fatalf("a throttled create gave %v after %d calls with %v", err, throttled.Load(), fake.queues)
	}
}
