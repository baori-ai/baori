package egret

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// pageKey is a set-up page key: 64 lowercase hex characters, used as text.
const pageBlock = "0f1e2d3c4b5a6978"

const pageKey = pageBlock + pageBlock + pageBlock + pageBlock

// waitedEnrolment is a machine enrolment whose proof key comes from the set-up page's wait: the wait says it started,
// then gives the key only when the test sends it.
type waitedEnrolment struct {
	*machineEnrolment
	mu      sync.Mutex
	waits   int
	saved   int
	waiting chan struct{}
	key     chan []byte
}

func newWaitedEnrolment(t *testing.T) *waitedEnrolment {
	t.Helper()
	m := newMachineEnrolment(t)
	delete(m.env, "BAORI_ENROL_PROOF_KEY_FILE")
	return &waitedEnrolment{machineEnrolment: m, waiting: make(chan struct{}, 1), key: make(chan []byte, 1)}
}

// parkedClock is the run's clock: every sleep says it started, then lasts until its context ends, so the sync loop
// never reaches out and a test knows the connector got past enrolment.
type parkedClock struct {
	fixedClock
	asleep chan struct{}
}

func (c parkedClock) Sleep(ctx context.Context, _ time.Duration) error {
	select {
	case c.asleep <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return ctx.Err()
}

// run runs the connector over a wiring whose parts are the recording enrol request and the page's wait, until the
// sync loop first sleeps or the run ends.
func (w *waitedEnrolment) run(ctx context.Context) (chan error, chan struct{}) {
	wire := func(Settings) (Parts, error) {
		return Parts{
			Enrol: func(_ context.Context, _ *http.Client, request EnrolRequest) error {
				w.mu.Lock()
				defer w.mu.Unlock()
				w.ran = append(w.ran, "enrol")
				w.requests = append(w.requests, request)
				return nil
			},
			ProofKey: func(ctx context.Context) ([]byte, error) {
				w.mu.Lock()
				w.waits++
				w.mu.Unlock()
				w.waiting <- struct{}{}
				select {
				case key := <-w.key:
					return key, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
			Enrolled: func() {
				w.mu.Lock()
				defer w.mu.Unlock()
				w.saved++
			},
		}, nil
	}
	clock := parkedClock{fixedClock: fixedClock{now: time.Unix(1000, 0)}, asleep: make(chan struct{}, 1)}
	done := make(chan error, 1)
	go func() { done <- run(ctx, envOf(w.env), clock, wire) }()
	return done, clock.asleep
}

func (w *waitedEnrolment) seen() (int, []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.waits, slices.Clone(w.ran)
}

// @obligation AC-10
// TestAC10TheConnectorEnrolsOnlyOnceThePageHoldsTheKey proves the connector with no settings key waits for the key the
// set-up page holds before it trusts or enrols, sends nothing while it waits, and then enrols with that key: machine
// trust and the request proved by HMAC-SHA256 of the server public key under the key.
func TestAC10TheConnectorEnrolsOnlyOnceThePageHoldsTheKey(t *testing.T) {
	w := newWaitedEnrolment(t)
	ctx, cancel := context.WithCancel(t.Context())
	done, asleep := w.run(ctx)
	<-w.waiting
	if _, ran := w.seen(); len(ran) != 0 {
		t.Fatalf("the connector enrolled before the page held the key: %v", ran)
	}
	if state, _ := NewFileStore(w.env[keyConnState]).Load(); state.Enrolled || state.Trust == Confirmed {
		t.Fatalf("the connector trusted or enrolled while it waited")
	}
	w.key <- []byte(pageKey)
	<-asleep
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("enrolling with the held key was refused: %v", err)
	}
	state, _ := NewFileStore(w.env[keyConnState]).Load()
	if state.Trust != Confirmed || !state.Enrolled || w.saved != 1 {
		t.Fatalf("the held key did not give machine trust and a saved enrolment: %+v, %d", state.Trust, w.saved)
	}
	der, _ := base64.StdEncoding.DecodeString(w.requests[0].PublicKey)
	mac := hmac.New(sha256.New, []byte(pageKey))
	_, _ = mac.Write(der)
	_, _ = mac.Write([]byte("\n" + w.requests[0].Suite))
	if w.requests[0].Proof != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("the enrol request was not proved with the held key")
	}
}

// @obligation AC-13
// @obligation AC-14
// TestAC13TheSettingsKeyWinsOverThePage proves a settings key is used with no wait, and a wait that ends with its
// context stops the start cleanly, like any normal stop, with nothing sent.
func TestAC13TheSettingsKeyWinsOverThePage(t *testing.T) {
	settings := newWaitedEnrolment(t)
	settings.env["BAORI_ENROL_PROOF_KEY"] = pageKey
	ctx, cancel := context.WithCancel(t.Context())
	done, asleep := settings.run(ctx)
	<-asleep
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("the settings key did not enrol: %v", err)
	}
	if waits, ran := settings.seen(); waits != 0 || !slices.Equal(ran, []string{"enrol"}) {
		t.Fatalf("the settings key waited on the page: %d waits, %v", waits, ran)
	}
	stopped := newWaitedEnrolment(t)
	ctx, cancel = context.WithCancel(t.Context())
	done, _ = stopped.run(ctx)
	<-stopped.waiting
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("a stopped wait gave %v, want a clean stop", err)
	}
	if _, ran := stopped.seen(); len(ran) != 0 {
		t.Fatalf("a stopped wait still enrolled: %v", ran)
	}
}

// TestAFailedWaitStillStopsTheStartWithItsError proves only a stop signal ends the set-up wait cleanly: a wait that
// fails while the connector is still running stops the start with that error and nothing sent.
func TestAFailedWaitStillStopsTheStartWithItsError(t *testing.T) {
	w := newMachineEnrolment(t)
	delete(w.env, "BAORI_ENROL_PROOF_KEY_FILE")
	failed := errors.New("the set-up page could not keep the key")
	wire := func(Settings) (Parts, error) {
		return Parts{ProofKey: func(context.Context) ([]byte, error) { return nil, failed }}, nil
	}
	clock := parkedClock{fixedClock: fixedClock{now: time.Unix(1000, 0)}, asleep: make(chan struct{}, 1)}
	if err := run(t.Context(), envOf(w.env), clock, wire); !errors.Is(err, failed) {
		t.Fatalf("a failed wait gave %v, want its error", err)
	}
	if len(w.ran) != 0 {
		t.Fatalf("a failed wait still enrolled: %v", w.ran)
	}
}

// @obligation AC-18
// TestAC18AFailedStateSaveKeepsTheHeldKey proves the page's enrolled hook, which deletes the held key, runs only once
// the enrolled state is saved: Egret accepts the enrolment, the save fails, the start stops with that error and the
// hook never runs, so the key is kept for the next start.
func TestAC18AFailedStateSaveKeepsTheHeldKey(t *testing.T) {
	w := newWaitedEnrolment(t)
	state := filepath.Join(t.TempDir(), "state.json")
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone", "state.json"), state); err != nil {
		t.Fatalf("pointing the state at a folder that is not there: %v", err)
	}
	w.env[keyConnState] = state
	w.key <- []byte(pageKey)
	done, _ := w.run(t.Context())
	if err := <-done; err == nil {
		t.Fatalf("a state that could not be saved did not stop the start")
	}
	if _, ran := w.seen(); w.saved != 0 || len(ran) != 1 {
		t.Fatalf("the enrolled hook ran without a saved state: %d, %v", w.saved, ran)
	}
}
