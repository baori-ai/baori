//go:build dockerproofs

package dataapi_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	knowledgewire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
)

// sleeper fronts the real emulator as a cluster that pauses: it answers the next `left` requests with the resuming
// error real AWS sends, in the header, and forwards the rest.
type sleeper struct {
	resumeOnce
	left   atomic.Int64
	refuse atomic.Int64
}

func (p *sleeper) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if p.left.Add(-1) >= 0 {
		_, _ = io.Copy(io.Discard, r.Body)
		p.refuse.Add(1)
		w.Header().Set("X-Amzn-Errortype",
			"DatabaseResumingException:http://internal.amazon.com/coral/com.amazon.rdsdataservice/")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"The database is resuming"}`))
		return
	}
	p.resumeOnce.ServeHTTP(w, r)
}

// pause puts the cluster to sleep for so many requests.
func (p *sleeper) pause(requests int64) {
	p.left.Store(requests)
	p.refuse.Store(0)
}

const firstModel = "test-embed"

// @obligation AC-140
// Covers AC-140 (test 19 of section 11.4): each of recall, search by words, search by meaning and remember is the
// first request a paused cluster gets. Each waits out the resume and gives the right record, remember writes once, and
// a cluster that stays asleep past the budget ends the call with ErrResuming in plain words.
func TestAC140TheFirstRequestOfAPausedClusterIsAnsweredForRecallSearchAndRemember(t *testing.T) {
	endpoint, admin := emulator(t)
	database := freshDatabase(t, admin)
	_ = openOn(t, endpoint, database).Close()
	proxy := &sleeper{resumeOnce: resumeOnce{target: endpoint, client: &http.Client{Timeout: 30 * time.Second}}}
	proxy.injected.Store(true)
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	clock := &fastClock{}
	clock.now.Store(time.Now().UnixNano())
	store, err := dataapi.Open(context.Background(), "aurora-first", dataapi.Config{
		Endpoint: server.URL, Region: "us-east-1", Database: database, Clock: clock,
		ResourceARN: getenv("BAORI_TEST_DATA_API_RESOURCE_ARN", "arn:aws:rds:us-east-1:000000000000:cluster:baori"),
		SecretARN:   getenv("BAORI_TEST_DATA_API_SECRET_ARN", "arn:aws:secretsmanager:us-east-1:000000000000:secret:baori"),
		Env: func(key string) string {
			return map[string]string{"AWS_ACCESS_KEY_ID": "local", "AWS_SECRET_ACCESS_KEY": "local"}[key]
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	memory, knowledge := store.Memory(dataapi.Name), store.Knowledge(dataapi.Name)
	key := memorywire.Key{Tenant: "t", Memory: "customer-notes", SubjectKind: "customer", SubjectDigest: "d-42"}
	remember := func(expected int, topic string) (memorywire.PutResult, error) {
		return memory.PutIfVersion(t.Context(), memorywire.Put{Key: key, Expected: expected, Body: memorywire.Body{
			Fields: map[string]any{"lastTopic": topic}, Envelope: memorywire.Envelope{Written: time.Now()},
		}})
	}
	if stored, err := remember(0, "ovens"); err != nil || stored.Outcome != memorywire.OutcomeStored {
		t.Fatalf("storing the record: %+v, %v", stored, err)
	}
	if _, _, err := knowledge.StoreDocument(t.Context(), "t", refundDocument()); err != nil {
		t.Fatal(err)
	}
	search := knowledgewire.Search{Tenant: "t", Set: "policies", Limit: 1}

	first := func(name string, ask func() error) {
		t.Run(name, func(t *testing.T) {
			proxy.pause(3)
			if err := ask(); err != nil {
				t.Fatal(err)
			}
			if proxy.refuse.Load() != 3 {
				t.Fatalf("the cluster answered resuming %d times, want 3", proxy.refuse.Load())
			}
		})
	}
	first("recall", func() error {
		record, held, err := memory.Get(t.Context(), key)
		if err == nil && (!held || record.Body.Fields["lastTopic"] != "ovens") {
			return errors.New("the recall did not give the stored record")
		}
		return err
	})
	first("search by words", func() error {
		asked := search
		asked.Words = "refund"
		return foundRefund(knowledge.SearchWords(t.Context(), asked))
	})
	first("search by meaning", func() error {
		asked := search
		asked.Vector, asked.Model = vectorOf(1), firstModel
		return foundRefund(knowledge.SearchMeaning(t.Context(), asked))
	})
	first("remember", func() error {
		stored, err := remember(1, "refunds")
		if err == nil && stored.Outcome != memorywire.OutcomeStored {
			return errors.New("the remember did not store")
		}
		return err
	})
	record, held, err := memory.Get(t.Context(), key)
	if err != nil || !held || record.Version != 2 || record.Body.Fields["lastTopic"] != "refunds" {
		t.Fatalf("after one remember the record is %+v, %v; want version 2, written once", record, err)
	}

	proxy.pause(1 << 40)
	for name, ask := range map[string]func() error{
		"recall": func() error { _, _, err := memory.Get(t.Context(), key); return err },
		"words": func() error {
			asked := search
			asked.Words = "x"
			_, err := knowledge.SearchWords(t.Context(), asked)
			return err
		},
		"remember": func() error { _, err := remember(2, "never"); return err },
	} {
		if err := ask(); !errors.Is(err, dataapi.ErrResuming) ||
			!strings.Contains(err.Error(), "was resuming and did not answer within the retry budget") {
			t.Errorf("%s past the budget gave %v", name, err)
		}
	}
	proxy.pause(0)
	if record, _, err := memory.Get(t.Context(), key); err != nil || record.Version != 2 {
		t.Fatalf("the remember that gave up left version %d, %v", record.Version, err)
	}
}

func vectorOf(first float64) []float64 {
	return []float64{first, 0, 0}
}

func refundDocument() knowledgewire.Document {
	passage := func(text, address string) knowledgewire.Passage {
		return knowledgewire.Passage{
			Text: text, Address: address, Document: "refunds.md", Source: knowledgewire.PassageSource{Name: "policies"},
			DataClass: "public", Date: time.Now(), Version: "v1", Untrusted: true,
		}
	}
	return knowledgewire.Document{
		Set: "policies", Source: "policies", Document: "refunds.md", Version: "v1", Model: firstModel,
		Passages: []knowledgewire.Passage{
			passage("A refund is paid within 14 days.", "refunds.md#1"), passage("Ovens ship on Monday.", "refunds.md#2"),
		},
		Vectors: [][]float64{vectorOf(1), {0, 1, 0}},
	}
}

func foundRefund(found []knowledgewire.Passage, err error) error {
	if err != nil {
		return err
	}
	if len(found) != 1 || found[0].Address != "refunds.md#1" {
		return errors.New("the search did not give the refund passage first")
	}
	return nil
}
