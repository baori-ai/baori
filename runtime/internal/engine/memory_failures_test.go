package engine_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	replyID     = "reply"
	twoTries    = `,"retry":{"tries":2}}`
	failedRun   = "failed"
	finishedRun = "completed"
	subjectKind = "customer"
	emailField  = "email"
)

var errUnreachable = errors.New("the memory store is unreachable")

type downDriver struct {
	*fake.Driver
	getDown bool
	putDown bool
	gets    int
}

func (d *downDriver) Get(ctx context.Context, key mwire.Key) (mwire.Record, bool, error) {
	if d.getDown && key.Memory != memory.MarkerMemory {
		d.gets++
		return mwire.Record{}, false, errUnreachable
	}
	return d.Driver.Get(ctx, key)
}

func (d *downDriver) PutIfVersion(ctx context.Context, put mwire.Put) (mwire.PutResult, error) {
	if d.putDown {
		return mwire.PutResult{}, errUnreachable
	}
	return d.Driver.PutIfVersion(ctx, put)
}

func withDriver(t *testing.T, driver mwire.Driver, key []byte, logs *bytes.Buffer, body func(b *bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		sealer, err := memory.NewSealer(key, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		store := &memorystep.Store{Driver: driver, Name: fake.Name, Key: key, Sealer: sealer}
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids, Memory: store,
			Logger: slog.New(slog.NewJSONHandler(logs, nil)),
		})
		defer b.engine.Close()
		body(b)
	})
}

const personalShape = `"shape":{"type":"object","properties":{"lastTopic":{"type":"string"},` +
	`"email":{"type":"string","dataClass":"personal"},`

func personalLine(id, verb string) string {
	return strings.Replace(notesLine(id, verb), `"shape":{"type":"object","properties":{"lastTopic":{"type":"string"},`,
		personalShape, 1)
}

func sealedPlan() string {
	return notesHead + `,"memory":` + bothGrants + `,"steps":[` + personalLine(recallID, "recall") + `,{"id":"` +
		replyID + `","kind":"code"},` + personalLine(keepID, "remember") + `]}`
}

func personalReads(b *bench) {
	aboutReads(b, recallID, "input.customerId")
	b.stub.On(keepID, workertest.Script{Map: func(req wire.MapRequest) (wire.MapResponse, error) {
		if req.Part == wire.PartWith {
			return wire.MapResponse{Input: map[string]any{emailField: "ann@example.com"}, Reads: []string{bodyRead}}, nil
		}
		return wire.MapResponse{Input: customerID, Reads: []string{"input." + customerKey}}, nil
	}})
}

func keyOf(name string) []byte {
	return []byte(fmt.Sprintf("%-32s", name))
}

func replyPlan(recallTail, rememberTail string) string {
	recall := strings.TrimSuffix(notesLine(recallID, "recall"), "}") + recallTail
	keep := strings.TrimSuffix(notesLine(keepID, "remember"), "}") + rememberTail
	return notesHead + `,"memory":` + bothGrants + `,"steps":[` + recall + `,{"id":"` + replyID +
		`","kind":"code"},` + keep + `]}`
}

func countReplies(b *bench) *int {
	replies := 0
	b.stub.On(replyID, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			replies++
			return wire.ExecuteResponse{Output: map[string]any{"reply": "sent"}}, nil
		},
	})
	return &replies
}

func TestAc71ARememberAfterTheReplyWithOrContinueThatFailsSendsTheReplyOnceAndEndsDone(t *testing.T) {
	var logs bytes.Buffer
	driver := &downDriver{Driver: fake.New(), putDown: true}
	withDriver(t, driver, keyOf("session"), &logs, func(b *bench) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		replies := countReplies(b)
		runID := b.runToRest(decodePlan(b.t, replyPlan("}", continuesOn)), map[string]any{customerKey: customerID})
		expect(b.t, "the run", b.status(runID), finishedRun)
		expect(b.t, "the replies sent", *replies, 1)
		expect(b.t, "the remember line", b.stepResult(runID, keepID).Status, events.StatusFailed)
		if !strings.Contains(logs.String(), keepID) {
			b.t.Fatalf("the failed remember is not logged: %s", logs.String())
		}
	})
}

func TestAc72ARecallWhoseStoreStaysUnreachableFailsTheRunAndNeverGivesDefaults(t *testing.T) {
	var logs bytes.Buffer
	driver := &downDriver{Driver: fake.New(), getDown: true}
	withDriver(t, driver, keyOf("session"), &logs, func(b *bench) {
		aboutReads(b, recallID, "input.customerId")
		replies := countReplies(b)
		runID := b.runToRest(decodePlan(b.t, replyPlan(twoTries, "}")), map[string]any{customerKey: customerID})
		expect(b.t, "the run", b.status(runID), failedRun)
		expect(b.t, "the replies sent", *replies, 0)
		if driver.gets < 2 || b.stepResult(runID, recallID).Output != nil {
			b.t.Fatalf("the recall tried %d times and gave %v", driver.gets, b.stepResult(runID, recallID).Output)
		}
	})
}

func TestAc72ARecallWithOrContinueCarriesTheRunOnWhenItsStoreIsUnreachable(t *testing.T) {
	var logs bytes.Buffer
	driver := &downDriver{Driver: fake.New(), getDown: true}
	withDriver(t, driver, keyOf("session"), &logs, func(b *bench) {
		aboutReads(b, recallID, "input.customerId")
		aboutReads(b, keepID, "input.customerId")
		replies := countReplies(b)
		runID := b.runToRest(decodePlan(b.t, replyPlan(continuesOn, continuesOn)), map[string]any{customerKey: customerID})
		expect(b.t, "the run", b.status(runID), finishedRun)
		expect(b.t, "the replies sent", *replies, 1)
	})
}

func TestAc73ARecordSealedUnderAnotherKeyFailsTheRecallAndIsNotOverwritten(t *testing.T) {
	var logs bytes.Buffer
	driver := &downDriver{Driver: fake.New()}
	run := func(key, want string) {
		withDriver(t, driver, keyOf(key), &logs, func(b *bench) {
			personalReads(b)
			countReplies(b)
			runID := b.runToRest(decodePlan(b.t, sealedPlan()), map[string]any{customerKey: customerID})
			expect(b.t, "the run under "+key, b.status(runID), want)
			if want == failedRun && !strings.Contains(b.stepResult(runID, recallID).Error, "key") {
				b.t.Fatalf("the recall failed with %q, want the key mismatch sentence", b.stepResult(runID, recallID).Error)
			}
		})
	}
	subject := mwire.Subject{
		Tenant: memory.DefaultTenant, SubjectKind: subjectKind,
		SubjectDigest: memorytest.Digest(t, keyOf("first key"), subjectKind, customerID),
	}
	run("first key", finishedRun)
	before, _ := driver.ListSubject(context.Background(), subject)
	moved := subject
	moved.SubjectDigest = memorytest.Digest(t, keyOf("other key"), subjectKind, customerID)
	for _, record := range before {
		record.Key.SubjectDigest = moved.SubjectDigest
		if _, err := driver.PutIfVersion(context.Background(), mwire.Put{Key: record.Key, Body: record.Body}); err != nil {
			t.Fatal(err)
		}
	}
	run("other key", failedRun)
	after, _ := driver.ListSubject(context.Background(), moved)
	if len(before) != 1 || len(after) != 1 || after[0].Version != 1 {
		t.Fatalf("the record changed: %+v then %+v", before, after)
	}
}
