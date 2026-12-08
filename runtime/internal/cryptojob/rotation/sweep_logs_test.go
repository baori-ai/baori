package rotation_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

func TestAC49RotationAndSweepLogsHoldKeyIDsAlgorithmsEventsAndCountsOnly(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	back := fake.New()
	w := newWorld(t, back, 13)
	c := &clock{}
	s := scheduleOn(t, w.store, c, log)
	for _, days := range []int{0, 2, 90, 93, 365} {
		tickAt(t, s, c, days)
	}
	if _, err := sweepAt(w, back, log).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	_ = retirement(w, back, log).Retire(context.Background(), newID)
	if err := retirement(w, back, log).Retire(context.Background(), w.memoryID); err != nil {
		t.Fatal(err)
	}
	events := onlyAllowedFields(t, buf.String())
	for _, want := range []string{
		rotation.EventAdded, rotation.EventAnnounced, rotation.EventFirstUsed, rotation.EventRetired, "page", "finished",
	} {
		if !events[want] {
			t.Errorf("no %q event was logged: %v", want, events)
		}
	}
	for _, f := range forbiddenIn(w, back) {
		if strings.Contains(buf.String(), f) {
			t.Errorf("the logs hold %q", f)
		}
	}
}

// onlyAllowedFields checks every log line carries only key ids, algorithms, events and counts, and gives the events.
func onlyAllowedFields(t *testing.T, text string) map[string]bool {
	t.Helper()
	allowed := map[string]bool{
		"time": true, "level": true, "msg": true, "event": true, "keyId": true, "algorithm": true, "resealed": true,
		"conflicts": true,
	}
	events := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("not a log line: %s", line)
		}
		for name := range entry {
			if !allowed[name] {
				t.Errorf("a log line carries %q: %s", name, line)
			}
		}
		events[fmt.Sprint(entry["event"])] = true
	}
	return events
}

// forbiddenIn lists what no log line may hold: personal values, tenants, memory names, digests, sealed text and key
// material.
func forbiddenIn(w *world, d wire.Driver) []string {
	forbidden := []string{"example.com", tenant, acme, notes, "hmac-sha256:", "person-"}
	for _, m := range w.material {
		forbidden = append(forbidden, hex.EncodeToString(m), base64.StdEncoding.EncodeToString(m))
	}
	for _, key := range w.keys {
		record, _, _ := d.Get(context.Background(), key)
		forbidden = append(forbidden, fmt.Sprint(record.Body.Fields[field]), key.SubjectDigest)
	}
	return forbidden
}

func TestFR56TheRelockScanAndAReplacingPutMatchTheMemoryWireContract(t *testing.T) {
	s, err := schema.CompileWithFormats("", wire.Schema(), plan.ContractSchema())
	if err != nil {
		t.Fatal(err)
	}
	digest := "hmac-sha256:" + strings.Repeat("ab", 32)
	key := wire.Key{Tenant: tenant, Memory: notes, SubjectKind: kind, SubjectDigest: digest}
	moved := key
	moved.SubjectDigest = "hmac-sha256:" + strings.Repeat("cd", 32)
	record := wire.Record{Key: key, Version: 1, Body: wire.Body{Fields: map[string]any{}, Envelope: wire.Envelope{
		Written: start(), Run: "run_1", Agent: "refund", AgentVersion: "1.0.0", Trust: map[string]string{},
		Ops: []string{"op_1"},
	}}}
	messages := []any{
		wire.RelockScan{Tenant: tenant, Memory: notes, Kind: kind, Limit: 50}.Request(),
		wire.RelockScan{Tenant: tenant, Memory: notes, Kind: kind, After: digest}.Request(),
		wire.RelockPage{Records: []wire.Record{record}, Next: digest}.Answer(),
		wire.RelockPage{Done: true}.Answer(),
		wire.Put{Key: moved, Body: record.Body, Replaces: &key}.Request(),
	}
	for i, message := range messages {
		data, _ := json.Marshal(message)
		var decoded any
		_ = json.Unmarshal(data, &decoded)
		if problems := s.Validate(decoded); len(problems) != 0 {
			t.Errorf("message %d %s: %v", i, data, problems)
		}
	}
	if wire.Calls()[len(wire.Calls())-1] != wire.CallScanRelock {
		t.Errorf("the calls %v do not end with scanRelock", wire.Calls())
	}
}
