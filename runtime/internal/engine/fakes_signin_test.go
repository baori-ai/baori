package engine_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const withdrawnSentence = "connection tracker needs sam to sign in again, because the sign-in was withdrawn: " +
	"open https://guard.example/sign-in/start?link=x, then start the run again"

// heldSignIns is the SignIns seam as a test plays it: it refuses the people it is told were withdrawn and records
// every question it was asked.
type heldSignIns struct {
	mu        sync.Mutex
	withdrawn map[string]bool
	asked     []string
}

func (h *heldSignIns) Held(connection, tenant, actor string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, connection+" "+tenant+" "+actor)
	if h.withdrawn[actor] {
		return &withdrawnError{}
	}
	return nil
}

func (h *heldSignIns) questions() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.asked...)
}

type withdrawnError struct{}

func (*withdrawnError) Error() string { return withdrawnSentence }

// onSignInsEngine rebuilds the bench's engine on fakes with the connector tables and the given sign-ins, nil for none.
func onSignInsEngine(b *bench, held engine.Options) {
	b.engine.Close()
	held.Store, held.Worker, held.Hub, held.Mode, held.IDs = b.store, b.stub, b.hub, engine.ModeFakes, b.ids
	held.Connections, held.Tools, held.Logger = trackerConnections(), trackerTools(), discardLogger()
	b.engine = engine.New(held)
}

// signInSteps is a connector read tried up to three times, then a connector write that must never be reached.
func signInSteps() string {
	read := strings.Replace(searchStep(), `"kind":"tool",`, `"kind":"tool","retry":{"tries":3},`, 1)
	return read + "," + connectorStep(createIssue, trackerName, "write")
}

func runAsSam(b *bench) string {
	b.t.Helper()
	runID, err := b.engine.Start(engine.StartRequest{
		Plan:  decodePlan(b.t, grantedPlan(trackerGrants, signInSteps())),
		Actor: events.Actor{Kind: events.ActorKey, Name: "sam"}, Entry: "http",
	})
	if err != nil {
		b.t.Fatalf("starting the run: %v", err)
	}
	b.engine.Wait()
	return runID
}

// @obligation AC-21
func TestAC21F9AWithdrawnPersonFailsTheConnectorStepAtAttemptOneAndTheWorkerIsNeverCalled(t *testing.T) {
	inBubble(t, func(b *bench) {
		held := &heldSignIns{withdrawn: map[string]bool{"api-key:sam": true}}
		onSignInsEngine(b, engine.Options{SignIns: held})
		b.stub.On(searchPath, sourced("fake"))
		b.stub.On(createPath, titled("x"))
		runID := runAsSam(b)
		expect(t, "status", b.status(runID), store.RunFailed)
		failed := b.stepResult(runID, searchPath)
		expect(t, "step status", failed.Status, events.StatusFailed)
		expect(t, "attempt", failed.Attempt, 1)
		expect(t, "error", failed.Error, withdrawnSentence)
		expect(t, "execute calls", len(b.stub.CallsTo(workertest.EndpointExecute, searchPath)), 0)
		expect(t, "write execute calls", len(b.stub.CallsTo(workertest.EndpointExecute, createPath)), 0)
		found := b.events(runID)
		expect(t, "write.sent events", len(named(found, events.NameWriteSent)), 0)
		asked := held.questions()
		if len(asked) != 1 || asked[0] != "tracker default api-key:sam" {
			t.Fatalf("AC-21 the seam is asked once, for the step's connection and the run's person, got %q", asked)
		}
		called := connectorEvents(b, runID)
		if len(called) != 1 || called[0][outcomeKey] != "refused" || called[0]["reason"] != withdrawnSentence {
			t.Fatalf("AC-21 the refusal leaves one refused connector event with its sentence, got %+v", called)
		}
	})
}

// @obligation AC-21
func TestAC21F9APersonTheSignInsHoldAndANilSeamRunTheStepAsBefore(t *testing.T) {
	for _, seam := range []struct {
		name string
		held *heldSignIns
	}{{"held", &heldSignIns{}}, {"nil", nil}} {
		t.Run(seam.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				options := engine.Options{}
				if seam.held != nil {
					options.SignIns = seam.held
				}
				onSignInsEngine(b, options)
				b.stub.On(searchPath, sourced("fake"))
				runID := runAsSam(b)
				done := b.stepResult(runID, searchPath)
				expect(t, "step status", done.Status, events.StatusDone)
				expect(t, "execute calls", len(b.stub.CallsTo(workertest.EndpointExecute, searchPath)), 1)
				if seam.held != nil && len(seam.held.questions()) == 0 {
					t.Fatal("AC-21 a held person is still asked about before the worker")
				}
			})
		})
	}
}

// @obligation AC-21
func TestAC21F9ARunWithNoPersonIsNeverAskedAbout(t *testing.T) {
	inBubble(t, func(b *bench) {
		held := &heldSignIns{withdrawn: map[string]bool{"": true}}
		onSignInsEngine(b, engine.Options{SignIns: held})
		b.stub.On(searchPath, sourced("fake"))
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, searchStep())), map[string]any{})
		expect(t, "step status", b.stepResult(runID, searchPath).Status, events.StatusDone)
		expect(t, "questions", len(held.questions()), 0)
	})
}
