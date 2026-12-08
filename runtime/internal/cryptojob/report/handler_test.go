package report_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/report"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

//nolint:gocognit,gocyclo,funlen // one proof of one criterion reads clearest as one test
func TestAC72TheHandlerServesGETReadOnlyAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	recorder := transit.NewFileRecorder(dir)
	store, held := seeded(t, now.Add(-time.Hour))
	handler := report.Handler(func(context.Context) (report.Report, error) {
		list, err := recorder.List()
		if err != nil {
			return report.Report{}, err
		}
		return report.Build(inputs(t, store, list...))
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, newRequest(http.MethodGet, "/api/crypto", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("AC-72: GET answered %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	doc := valid(t, rec.Body.Bytes())
	if doc["spareText"] != "no spare yet" {
		t.Errorf("AC-72: spareText %v", doc["spareText"])
	}
	if bytes.Contains(rec.Body.Bytes(), []byte(hex.EncodeToString(held.secret))) {
		t.Error("AC-72: key material was served")
	}
	head := httptest.NewRecorder()
	handler.ServeHTTP(head, newRequest(http.MethodHead, "/api/crypto", nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Errorf("AC-72: HEAD answered %d with %d bytes", head.Code, head.Body.Len())
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		refused := httptest.NewRecorder()
		handler.ServeHTTP(refused, newRequest(method, "/api/crypto", strings.NewReader("{}")))
		if refused.Code != http.StatusMethodNotAllowed || refused.Header().Get("Allow") == "" {
			t.Errorf("AC-72: %s answered %d, want 405", method, refused.Code)
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Errorf("AC-72: reading the report wrote to the state folder: %v %v", files, err)
	}
	if ids, err := store.List(context.Background(), keystore.PurposeMemorySeal); err != nil || len(ids) != 1 {
		t.Errorf("AC-72: the key store changed: %v %v", ids, err)
	}
}

func TestAC72ABuildFailureAnswers503WithoutDetail(t *testing.T) {
	handler := report.Handler(func(context.Context) (report.Report, error) {
		return report.Report{}, errors.New("key k1:secretish could not be listed")
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, newRequest(http.MethodGet, "/api/crypto", nil))
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "k1:") {
		t.Errorf("AC-72: want 503 with no detail, got %d %q", rec.Code, rec.Body.String())
	}
	unmarshalable := report.Handler(func(context.Context) (report.Report, error) {
		return report.Report{GeneratedAt: time.Date(-1, 1, 1, 0, 0, 0, 0, time.UTC)}, nil
	})
	rec = httptest.NewRecorder()
	unmarshalable.ServeHTTP(rec, newRequest(http.MethodGet, "/api/crypto", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("AC-72: an unprintable report must answer 503, got %d", rec.Code)
	}
}

func TestAC72BuildRefusesInOneSentence(t *testing.T) {
	if _, err := report.Build(report.Inputs{}); err == nil {
		t.Error("AC-72: no suite must be refused")
	}
	own := *shipped(t)
	spare := &own
	name := "ml-dsa-65"
	spare.Spare = &name
	in := inputs(t, nil)
	in.Suite = spare
	if _, err := report.Build(in); err == nil || !strings.Contains(err.Error(), "spare") {
		t.Errorf("AC-72: a named spare must be refused, got %v", err)
	}
	in = inputs(t, failing{})
	if _, err := report.Build(in); err == nil {
		t.Error("AC-72: a key store that cannot be listed must be refused")
	}
	in.Store = failing{current: true}
	if _, err := report.Build(in); err == nil {
		t.Error("AC-72: a key store with no current answer must be refused")
	}
}

func TestAC72DefaultsAndFloorNeverFallBelowTheShippedOne(t *testing.T) {
	in := inputs(t, nil)
	in.Now = time.Time{}
	in.EffectiveFloor = suite.Version{Year: 2020, Month: 1}
	in.Relock = report.RelockState{Remaining: -4}
	in.SingleLockRecords = -1
	built, err := report.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	valid(t, marshal(t, built))
	if built.EffectiveFloor != shippedVersion || built.Strict.RequestLocks != 1 || built.Strict.Floor != nil ||
		built.Relock.Remaining != 0 || built.SingleLockRecords != 0 || built.Relock.KeyID != nil ||
		time.Since(built.GeneratedAt) > time.Minute {
		t.Errorf("AC-72: defaults wrong: %+v", built)
	}
}

// failing is a key store that cannot list, or cannot name the current key.
type failing struct {
	keystore.Store
	current bool
}

func (f failing) List(context.Context, keystore.Purpose) ([]keystore.Entry, error) {
	if f.current {
		return nil, nil
	}
	return nil, errors.New("down")
}

func (failing) Current(context.Context, keystore.Purpose, time.Time) ([]keystore.Key, error) {
	return nil, errors.New("down")
}

func newRequest(method, target string, body io.Reader) *http.Request {
	return httptest.NewRequestWithContext(context.Background(), method, target, body)
}
