package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/keys"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

func liveServing(key string) serving {
	s := servingOn(embedded.DefaultPath)
	s.options.mode = engine.ModeLive
	s.env = func(name string) string {
		if name == memoryrules.KeyEnv {
			return key
		}
		return ""
	}
	return s
}

func liveMemoryAfterStart(t *testing.T, key string) (kept, memorywire.Driver) {
	t.Helper()
	s := liveServing(key)
	opened, err := startStore(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	remembered, err := memoryOf(s)
	if err != nil || remembered.Driver == nil || remembered.Name != embedded.Name || remembered.Sealer == nil {
		t.Fatalf("live memory is %+v (%v)", remembered, err)
	}
	return opened, remembered.Driver
}

func TestAC16LiveModeRemembersACustomerAcrossAGuardRestart(t *testing.T) {
	inProject(t, "storage/\n")
	key := hex.EncodeToString([]byte(strings.Repeat("k", 32)))
	record := memorywire.Key{Tenant: "default", Memory: "customer-notes", SubjectKind: "customer", SubjectDigest: "d1"}
	opened, driver := liveMemoryAfterStart(t, key)
	fields := map[string]any{topicField: refundAgent}
	body := memorywire.Body{Fields: fields, Envelope: memorywire.Envelope{Written: time.Now()}}
	if _, err := driver.PutIfVersion(context.Background(), memorywire.Put{Key: record, Body: body}); err != nil {
		t.Fatalf("remember: %v", err)
	}
	_ = opened.Close()
	reopened, again := liveMemoryAfterStart(t, key)
	defer func() { _ = reopened.Close() }()
	got, found, err := again.Get(context.Background(), record)
	if err != nil || !found || got.Body.Fields[topicField] != refundAgent {
		t.Fatalf("after the restart the recall gave %+v found %v (%v)", got, found, err)
	}
	if matches, _ := filepath.Glob("storage/*key*"); len(matches) != 0 {
		t.Fatalf("a memory key file is under storage/: %v", matches)
	}
}

const (
	topicField  = "lastTopic"
	spendFile   = ".baori/spend.jsonl"
	deskKey     = "bk_desk"
	refundAgent = "refund"
)

func spentOneStep(t *testing.T, now time.Time) {
	t.Helper()
	book, err := spend.Open(spendFile, now, nil)
	if err != nil {
		t.Fatalf("spend: %v", err)
	}
	entry := store.SpendEntry{
		Format: store.SpendFormat, Kind: store.SpendStep, Agent: refundAgent, Month: "2026-11", At: now,
	}
	if err := errors.Join(book.Append(entry), book.Close()); err != nil {
		t.Fatalf("append: %v", err)
	}
}

func filesAfterRestart(t *testing.T, now time.Time) {
	t.Helper()
	found, ok, err := keys.NewStore(".baori/keys.json").Lookup(deskKey, now)
	if err != nil || !ok || found.Name != "desk" {
		t.Fatalf("after the restart the key gives %+v %v (%v)", found, ok, err)
	}
	who, ok, err := approvers.File{Path: ".baori/approvers.json"}.Lookup("slack", "U01SUPPORT1")
	if err != nil || !ok || who.Name != "sara" {
		t.Fatalf("after the restart the approver link gives %+v %v (%v)", who, ok, err)
	}
	again, err := spend.Open(spendFile, now, nil)
	if err != nil {
		t.Fatalf("reopen spend: %v", err)
	}
	defer func() { _ = again.Close() }()
	if total, err := again.Month(refundAgent, "2026-11"); err != nil || total.Steps != 1 {
		t.Fatalf("after the restart the spend total is %+v (%v)", total, err)
	}
}

func TestAC20AKeyAnApproverLinkAndSpendSurviveARestart(t *testing.T) {
	inProject(t, "storage/\n")
	keysJSON := fmt.Sprintf(`{"keys":[{"name":"desk","hash":%q,"permissions":["operator"]}]}`, keys.Hash(deskKey))
	writeFile(t, ".baori/keys.json", keysJSON)
	writeFile(t, ".baori/approvers.json",
		`{"format":1,"people":{"sara":{"roles":["support-lead"],"channels":{"slack":"U01SUPPORT1"}}}}`)
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	spentOneStep(t, now)
	filesAfterRestart(t, now)
}
