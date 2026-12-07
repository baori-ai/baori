package sqs_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/sqs"
)

const (
	region  = "eu-west-1"
	account = "123456789012"
)

// fakeSQS answers as SQS does: CreateQueue with the same name and attributes gives the queue there, other attributes
// are refused with QueueNameExists, and SetQueueAttributes changes them.
type fakeSQS struct {
	mu     sync.Mutex
	queues map[string]map[string]string
	tags   map[string]map[string]string
	calls  []string
	kinds  []string
}

func (f *fakeSQS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       string            `json:"QueueName"`
		URL        string            `json:"QueueUrl"`
		Attributes map[string]string `json:"Attributes"`
		Tags       map[string]string `json:"tags"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	f.mu.Lock()
	defer f.mu.Unlock()
	operation := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "AmazonSQS.")
	f.calls = append(f.calls, operation)
	f.kinds = append(f.kinds, r.Header.Get("Content-Type"))
	switch operation {
	case "CreateQueue":
		held, there := f.queues[in.Name]
		if there && !maps.Equal(held, in.Attributes) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"com.amazonaws.sqs#QueueNameExists"}`))
			return
		}
		f.queues[in.Name], f.tags[in.Name] = in.Attributes, in.Tags
		_, _ = w.Write([]byte(`{"QueueUrl":"https://sqs.local/` + account + `/` + in.Name + `"}`))
	case "GetQueueUrl":
		_, _ = w.Write([]byte(`{"QueueUrl":"https://sqs.local/` + account + `/` + in.Name + `"}`))
	case "SetQueueAttributes":
		name := in.URL[strings.LastIndex(in.URL, "/")+1:]
		maps.Copy(f.queues[name], in.Attributes)
		_, _ = w.Write([]byte(`{}`))
	}
}

func newSQS(t *testing.T) (*fakeSQS, sqs.Client) {
	t.Helper()
	fake := &fakeSQS{queues: map[string]map[string]string{}, tags: map[string]map[string]string{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, sqs.Client{Call: &call.Client{
		Settings: aws.Settings{Region: region, Endpoint: server.URL}, Host: sqs.Service, Service: sqs.Service,
		Credentials: func(string) string { return "x" },
	}}
}

func queues() sqs.Queues {
	return sqs.Queues{
		Region: region, Account: account, Queue: "baori-acme-staging-1-queue", Dead: "baori-acme-staging-1-dead",
		Tags: map[string]string{"baori:environment": "baori-acme-staging-1"},
	}
}

// @obligation AC-30
// TestAC30AnEnvironmentGetsOneQueueWithOneDeadLetterQueue proves the dead-letter queue is made first, both are SSE-SQS
// and tagged, the queue sends to the dead-letter queue by its ARN after a bounded number of receives, through the
// JSON 1.0 protocol, and a re-run makes no third queue.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC30AnEnvironmentGetsOneQueueWithOneDeadLetterQueue(t *testing.T) {
	fake, client := newSQS(t)
	q := queues()
	for range 2 {
		if err := client.Ensure(t.Context(), q); err != nil {
			t.Fatalf("AC-30 making the queues: %v", err)
		}
	}
	if len(fake.queues) != 2 || fake.calls[0] != "CreateQueue" || fake.kinds[0] != "application/x-amz-json-1.0" {
		t.Fatalf("AC-30 the queues are %v after %v as %v", fake.queues, fake.calls, fake.kinds)
	}
	var redrive map[string]string
	if err := json.Unmarshal([]byte(fake.queues[q.Queue]["RedrivePolicy"]), &redrive); err != nil {
		t.Fatalf("AC-30 the redrive policy is %q: %v", fake.queues[q.Queue]["RedrivePolicy"], err)
	}
	if redrive["deadLetterTargetArn"] != "arn:aws:sqs:"+region+":"+account+":"+q.Dead ||
		redrive["maxReceiveCount"] != "5" {
		t.Fatalf("AC-30 the redrive policy is %v", redrive)
	}
	for _, name := range []string{q.Queue, q.Dead} {
		if fake.queues[name]["SqsManagedSseEnabled"] != "true" || fake.tags[name]["baori:environment"] == "" {
			t.Fatalf("AC-30 %s is %v tagged %v", name, fake.queues[name], fake.tags[name])
		}
	}
	if _, redriven := fake.queues[q.Dead]["RedrivePolicy"]; redriven {
		t.Fatal("AC-30 the dead-letter queue sends on to another queue")
	}
}

// @obligation AC-34
// TestAC34AQueueThereWithOtherAttributesIsBroughtToTheseNotMadeAgain proves a queue made before, with no redrive,
// is found by its name and set, never made twice.
func TestAC34AQueueThereWithOtherAttributesIsBroughtToTheseNotMadeAgain(t *testing.T) {
	fake, client := newSQS(t)
	q := queues()
	fake.queues[q.Queue] = map[string]string{"SqsManagedSseEnabled": "false"}
	if err := client.Ensure(t.Context(), q); err != nil {
		t.Fatalf("AC-34 converging the queue: %v", err)
	}
	_, want, _ := sqs.Attributes(q)
	if !maps.Equal(fake.queues[q.Queue], want) || len(fake.queues) != 2 {
		t.Fatalf("AC-34 the queue holds %v, want %v", fake.queues[q.Queue], want)
	}
	if got := strings.Join(fake.calls, ","); got != "CreateQueue,CreateQueue,GetQueueUrl,SetQueueAttributes" {
		t.Fatalf("AC-34 the calls were %s", got)
	}
}
