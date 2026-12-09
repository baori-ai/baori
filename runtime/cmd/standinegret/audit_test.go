package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

func sampleAudit(t *testing.T) egret.AuditBatch {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "packages", "contract", "conformance", "samples",
		"sync-reply-audit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Audit egret.AuditBatch `json:"audit"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatal(err)
	}
	return reply.Audit
}

func batchOf(t *testing.T, raw json.RawMessage) egret.AuditBatch {
	t.Helper()
	var batch egret.AuditBatch
	if err := json.Unmarshal(raw, &batch); err != nil {
		t.Fatal(err)
	}
	return batch
}

// @obligation AC-22
// TestAC22TheStandInBatchHasTheChainEgretHashes proves the stand-in's first batch is the conformance sample's batch,
// event for event and hash for hash: the hashing matches Egret's ChainHasher.
func TestAC22TheStandInBatchHasTheChainEgretHashes(t *testing.T) {
	want := sampleAudit(t)
	got := batchOf(t, (&auditFeed{}).batch())
	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(got)
	if string(wantJSON) != string(gotJSON) {
		t.Fatalf("batch differs from the sample:\n got %s\nwant %s", gotJSON, wantJSON)
	}
}

// @obligation AC-22
// TestAC22TheStandInSendsAValidBatchThenTheSameThenABrokenChain proves the order of batches and that the third does
// not continue the chain while its own hashes stay correct.
func TestAC22TheStandInSendsAValidBatchThenTheSameThenABrokenChain(t *testing.T) {
	feed := &auditFeed{}
	first, again, broken := feed.batch(), feed.batch(), batchOf(t, feed.batch())
	if string(first) != string(again) {
		t.Errorf("the second batch is not the first again")
	}
	last := batchOf(t, first).Events[1].Hash
	if broken.Events[0].Sequence != 3 || broken.Events[0].PreviousHash == last {
		t.Errorf("the third batch continues the chain: %+v", broken.Events[0])
	}
	if broken.Events[0].Hash != auditHash(broken.Company, broken.Events[0]) {
		t.Errorf("the broken batch's own hash is wrong, so it would fail as a hash mismatch")
	}
	if feed.batch() != nil {
		t.Errorf("a fourth batch was sent")
	}
}

// @obligation AC-22
// TestAC22TheStandInKeepsTheConfirmationTheConnectorSendsBack proves the confirmation and the refusal the connector
// reports are kept apart and read at /stand-in/audit.
func TestAC22TheStandInKeepsTheConfirmationTheConnectorSendsBack(t *testing.T) {
	env, _ := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	const version = `"contract_version":"egret.audit.batch.v1"`
	stand.audit.note(json.RawMessage(`{"audit_confirmation":{` + version + `,"last_sequence":2}}`))
	stand.audit.note(json.RawMessage(`{"audit_confirmation":{` + version + `,"refused":"audit-chain-broken"}}`))
	stand.audit.note(json.RawMessage(`{"other":1}`))
	server := httptest.NewTLSServer(stand.routes())
	defer server.Close()
	_, out := send(t, server, "GET", "/stand-in/audit", nil)
	confirmation, _ := out["confirmation"].(map[string]any)
	refusal, _ := out["refusal"].(map[string]any)
	if confirmation["last_sequence"] != float64(2) || refusal["refused"] != "audit-chain-broken" {
		t.Fatalf("the report is %v", out)
	}
}
