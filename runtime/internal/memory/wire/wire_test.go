package wire_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

func compiled(t *testing.T) *schema.Schema {
	t.Helper()
	s, err := schema.CompileWithFormats("", wire.Schema(), plan.ContractSchema())
	if err != nil {
		t.Fatalf("compiling the memory wire schema: %v", err)
	}
	return s
}

func problemsOf(t *testing.T, s *schema.Schema, message any) []schema.Problem {
	t.Helper()
	data, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return s.Validate(decoded)
}

func TestTheEmbeddedMemorySchemaIsAByteCopyOfTheContracts(t *testing.T) {
	contract, err := os.ReadFile("../../../../packages/contract/schema/memory-driver.json")
	if err != nil {
		t.Fatalf("reading the contract: %v", err)
	}
	if !bytes.Equal(contract, wire.Schema()) {
		t.Error("memory-driver.schema.json differs from the contract; run go generate ./internal/memory/wire")
	}
}

func TestAc65TheGoWireHasTheSevenCallsOfTheContract(t *testing.T) {
	var doc struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(wire.Schema(), &doc); err != nil {
		t.Fatalf("reading the schema: %v", err)
	}
	if got := doc.Defs["memoryCall"].Enum; !slices.Equal(got, wire.Calls()) {
		t.Errorf("calls: the contract has %v, Go has %v", got, wire.Calls())
	}
}

func TestAc78ADriverOfAnotherWireVersionIsRefusedWithASentence(t *testing.T) {
	if err := wire.CheckDeclaration(wire.Declaration{Memory: 1, Driver: "fake"}); err != nil {
		t.Fatalf("memory: 1 must be accepted, got %v", err)
	}
	err := wire.CheckDeclaration(wire.Declaration{Memory: 2, Driver: "remote"})
	if !errors.Is(err, wire.ErrVersion) {
		t.Fatalf("got %v, want ErrVersion", err)
	}
	want := `the driver "remote" speaks memory: 2, and this guard speaks memory: 1`
	if !strings.Contains(err.Error(), want) {
		t.Errorf("got %q, want it to say %q", err, want)
	}
}

const (
	tenant        = "default"
	email         = "email"
	customerNotes = "customer-notes"
	customerKind  = "customer"
)

func record() wire.Record {
	written := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	expires := written.AddDate(1, 0, 0)
	return wire.Record{
		Key: wire.Key{
			Tenant: tenant, Memory: customerNotes, SubjectKind: customerKind,
			SubjectDigest: "hmac-sha256:" + strings.Repeat("3c", 32),
		},
		Version: 1, Expires: &expires,
		Body: wire.Body{
			Fields: map[string]any{"contacts": 1, email: "sealed:v1:abc"},
			Envelope: wire.Envelope{
				Written: written, Run: "run_1", Agent: "refund", AgentVersion: "1.0.0",
				Trust: map[string]string{"contacts": wire.TrustTrusted, email: wire.TrustUntrusted},
				Ops:   []string{"op_1"}, Dates: map[string][]time.Time{"topics": {written}}, Sealed: []string{email},
				Learning: &wire.Learning{State: "waiting", Origin: "run"},
			},
		},
	}
}

func requests() map[string]wire.Request {
	r := record()
	subject := wire.Subject{Tenant: r.Key.Tenant, SubjectKind: r.Key.SubjectKind, SubjectDigest: r.Key.SubjectDigest}
	return map[string]wire.Request{
		wire.CallGet:           r.Key.Request(wire.CallGet),
		wire.CallPutIfVersion:  wire.Put{Key: r.Key, Expires: r.Expires, Body: r.Body}.Request(),
		wire.CallDelete:        r.Key.Request(wire.CallDelete),
		wire.CallDeleteSubject: subject.Request(wire.CallDeleteSubject),
		wire.CallListSubject:   subject.Request(wire.CallListSubject),
		wire.CallScanExpired:   wire.Scan{Tenant: tenant, Now: r.Body.Envelope.Written, Limit: 10}.Request(),
		wire.CallCount:         wire.CountOf{Tenant: tenant, Memory: customerNotes}.Request(),
		wire.CallScanRelock:    wire.RelockScan{Tenant: tenant, Memory: customerNotes, Kind: customerKind}.Request(),
	}
}

func answers() []wire.Answer {
	r := record()
	one, none := 1, 0
	return []wire.Answer{
		{Memory: 1, Call: wire.CallGet, Record: &r},
		{Memory: 1, Call: wire.CallGet},
		{Memory: 1, Call: wire.CallPutIfVersion, Outcome: wire.OutcomeConflict, Version: &one},
		{Memory: 1, Call: wire.CallDelete, Deleted: &none},
		{Memory: 1, Call: wire.CallDeleteSubject, Deleted: &one},
		{Memory: 1, Call: wire.CallListSubject, Records: []wire.Record{}},
		{Memory: 1, Call: wire.CallScanExpired, Keys: []wire.Key{r.Key}},
		{Memory: 1, Call: wire.CallCount, Count: &none},
		{Memory: 1, Call: wire.CallCount, Error: &wire.Failure{Reason: wire.ReasonUnavailable, Message: "down"}},
	}
}

func TestFr5EveryGoMessageOfTheMemoryWireMatchesTheContract(t *testing.T) {
	s := compiled(t)
	for call, request := range requests() {
		if got := problemsOf(t, s, request); len(got) != 0 {
			t.Errorf("request %s: %v", call, got)
		}
	}
	for _, answer := range answers() {
		if got := problemsOf(t, s, answer); len(got) != 0 {
			t.Errorf("answer %s: %v", answer.Call, got)
		}
	}
	if got := problemsOf(t, s, wire.Declaration{Memory: 1, Driver: "fake"}); len(got) != 0 {
		t.Errorf("declaration: %v", got)
	}
	if len(requests()) != len(wire.Calls()) {
		t.Errorf("a request for each call: got %d", len(requests()))
	}
}

func TestFr7AKeyWithAPlainSubjectIDIsRefusedByTheContract(t *testing.T) {
	key := record().Key
	key.SubjectDigest = "c-42"
	if got := problemsOf(t, compiled(t), key.Request(wire.CallGet)); len(got) == 0 {
		t.Error("a subject id in place of the digest must be refused")
	}
}
