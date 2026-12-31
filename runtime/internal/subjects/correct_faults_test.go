package subjects_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// recordAbout stores a record about another customer straight in the memory store and gives its records as stored.
func (k kept) recordAbout(t *testing.T, id, name string, fields map[string]any) []byte {
	t.Helper()
	return k.putAbout(t, id, name, mwire.Body{Fields: fields, Envelope: mwire.Envelope{Written: nowOf()}})
}

// putAbout writes a body over whatever record a customer has under a memory name.
func (k kept) putAbout(t *testing.T, id, name string, body mwire.Body) []byte {
	t.Helper()
	key := memory.KeyOf(name, customer, memorytest.Digest(t, k.service.Memory.Key, customer, id))
	live, _, err := k.service.Memory.Driver.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	put := mwire.Put{Key: key, Expected: live.Version, Body: body}
	if stored, err := k.service.Memory.Driver.PutIfVersion(context.Background(), put); err != nil ||
		stored.Outcome != mwire.OutcomeStored {
		t.Fatalf("put %+v, %v", stored, err)
	}
	return k.subjectRecords(t, id)
}

// subjectRecords gives every memory record about a customer as the store keeps it.
func (k kept) subjectRecords(t *testing.T, id string) []byte {
	t.Helper()
	found, err := k.service.Memory.Driver.ListSubject(context.Background(), mwire.Subject{
		Tenant: memory.DefaultTenant, SubjectKind: customer,
		SubjectDigest: memorytest.Digest(t, k.service.Memory.Key, customer, id),
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(found)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type unread struct{ *fake.Driver }

func (unread) Get(context.Context, mwire.Key) (mwire.Record, bool, error) {
	return mwire.Record{}, false, errDown
}

type unwritten struct{ *fake.Driver }

func (unwritten) PutIfVersion(context.Context, mwire.Put) (mwire.PutResult, error) {
	return mwire.PutResult{}, errDown
}

type raced struct{ *fake.Driver }

func (raced) PutIfVersion(context.Context, mwire.Put) (mwire.PutResult, error) {
	return mwire.PutResult{Outcome: mwire.OutcomeConflict}, nil
}

func TestCorrectFailsWithASentenceWhenTheStoreOrTheRecordDoesNotAllowIt(t *testing.T) {
	asked := subjects.Correction{Kind: customer, ID: c42, Record: emailField, Text: newAddress, Who: privacy}
	driven := func(k kept) *fake.Driver { return k.service.Memory.Driver.(*fake.Driver) }
	for name, c := range map[string]struct {
		broken func(k kept)
		want   string
	}{
		"read":     {func(k kept) { k.service.Memory.Driver = unread{driven(k)} }, "could not read"},
		"write":    {func(k kept) { k.service.Memory.Driver = unwritten{driven(k)} }, "could not correct"},
		"race":     {func(k kept) { k.service.Memory.Driver = raced{driven(k)} }, "send the correction again"},
		"unopened": {func(k kept) { k.service.Memory.Sealer = otherSealer(t) }, "key changed"},
		"no key":   {func(k kept) { k.service.Memory.Key = nil }, "no memory key"},
		"not text": {func(k kept) { k.recordAbout(t, c42, "customer-notes", map[string]any{email: 3}) }, "holds no text"},
		"waiting": {func(k kept) {
			k.putAbout(t, c42, "customer-notes", mwire.Body{
				Fields:   map[string]any{email: oldAddress},
				Envelope: mwire.Envelope{Learning: &mwire.Learning{State: "waiting", Origin: "learned"}},
			})
		}, noSuch},
	} {
		k := keptAbout(t)
		c.broken(k)
		if _, err := k.service.Correct(context.Background(), asked); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestACorrectionAnswersEachRefusalWithItsStatusAndTheUnknownActionIsNotFound(t *testing.T) {
	k := keptAbout(t)
	k.recordAbout(t, c42, "customer-notes", map[string]any{email: 3})
	if answer := correctOn(t, k.service, correctBody(emailField, "x")); answer.Code != http.StatusBadRequest {
		t.Fatalf("not text: %d", answer.Code)
	}
	if got := ask(t, k.service, "forget", `{"kind":"customer","id":"c-42"}`); got != http.StatusNotFound {
		t.Fatalf("forget: %d", got)
	}
	k.service.Memory.Driver = unread{fake.New()}
	if answer := correctOn(t, k.service, correctBody(emailField, "x")); answer.Code != http.StatusInternalServerError {
		t.Fatalf("store down: %d", answer.Code)
	}
}

func TestACorrectionWithNoSealerWritesThePlainRecord(t *testing.T) {
	k := keptAbout(t)
	k.service.Memory.Sealer = nil
	k.recordAbout(t, c42, "plain-notes", map[string]any{"topic": billing})
	correction := subjects.Correction{Kind: customer, ID: c42, Record: "plain-notes.topic", Text: "refunds"}
	if _, err := k.service.Correct(context.Background(), correction); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(k.subjectRecords(t, c42)), `"topic":"refunds"`) {
		t.Fatalf("records %s", k.subjectRecords(t, c42))
	}
}

func TestACorrectionOfTextThatChangedMeanwhileIsRefusedWithTheTextOfNow(t *testing.T) {
	k := keptAbout(t)
	body := strings.TrimSuffix(correctBody(emailField, newAddress), "}")
	answer := correctOn(t, k.service, body+`,"expected":"what.i.saw@example.com"}`)
	var said map[string]any
	if err := json.Unmarshal(answer.Body.Bytes(), &said); err != nil {
		t.Fatal(err)
	}
	if answer.Code != http.StatusConflict || said["current"] != oldAddress {
		t.Fatalf("a changed record answered %d %v", answer.Code, said)
	}
	if k.memoryHolds(t, newAddress) {
		t.Fatal("a refused correction was written")
	}
	if answer = correctOn(t, k.service, body+`,"expected":"`+oldAddress+`"}`); answer.Code != http.StatusOK {
		t.Fatalf("a correction of the text of now answered %d %s", answer.Code, answer.Body)
	}
	if !k.memoryHolds(t, newAddress) {
		t.Fatal("the correction was not written")
	}
}
