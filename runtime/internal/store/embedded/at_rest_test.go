package embedded_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const (
	apiKey   = "bk_live_sentinel_api_key_0001"
	token    = "approval-token-sentinel-0002"
	personal = "ann.sentinel@example.com"
)

// rawBytes reads the store file and every side file beside it.
func rawBytes(t *testing.T, path string) []byte {
	t.Helper()
	matches, err := filepath.Glob(path + "*")
	if err != nil || len(matches) == 0 {
		t.Fatalf("no store files at %s (%v)", path, err)
	}
	var all []byte
	for _, name := range matches {
		data, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			t.Fatalf("reading %s: %v", name, err)
		}
		all = append(all, data...)
	}
	return all
}

func sealedRecord(t *testing.T, value string) (wire.Key, wire.Body) {
	t.Helper()
	sealer, err := memory.NewSealer(memorytest.Derive(t, make([]byte, 32)).Seal, rand.Reader)
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}
	key := wire.Key{Tenant: "t", Memory: "customers", SubjectKind: "customer", SubjectDigest: "d1"}
	body := wire.Body{Fields: map[string]any{"email": value}, Envelope: wire.Envelope{Written: time.Now().UTC()}}
	sealed, err := sealer.Seal(body, key, map[string]bool{"email": true})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	return key, sealed
}

// plant writes what the guard keeps: a run started by a key, known to the store by its hash only, an approval answered
// through a link whose token the store knows by its hash only, a run input sealed with a personal value in it, and a
// memory record with its personal field sealed.
func plant(t *testing.T, s *embedded.Store) wire.Key {
	t.Helper()
	inputs, err := memory.NewSealer(memorytest.Derive(t, make([]byte, 32)).Input, rand.Reader)
	if err != nil {
		t.Fatalf("sealer: %v", err)
	}
	s.SealInputs(inputs)
	run := store.Run{
		ID: "r1", Actor: events.Actor{Kind: "key", Name: keys.Hash(apiKey)}, Status: store.RunWaiting,
		Input: map[string]any{"contact": personal},
	}
	if err := s.CreateRun(run); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.CreateApproval(store.Approval{
		ID: "ap_1", RunID: "r1", Approvers: []string{"a"}, Count: 1,
		Status: store.ApprovalPending,
	}); err != nil {
		t.Fatalf("approval: %v", err)
	}
	if _, err := s.AnswerApproval("ap_1", store.Answer{
		By: "ann", Revision: 1, Decision: store.ApprovalApproved,
		Via: "link:" + keys.Hash(token),
	}); err != nil {
		t.Fatalf("answer: %v", err)
	}
	key, body := sealedRecord(t, personal)
	result, err := s.Memory(embedded.Name).PutIfVersion(context.Background(), wire.Put{Key: key, Body: body})
	if err != nil || result.Outcome != wire.OutcomeStored {
		t.Fatalf("put: %+v (%v)", result, err)
	}
	return key
}

func noneInClear(t *testing.T, raw []byte) {
	t.Helper()
	for _, sentinel := range []string{apiKey, token, personal} {
		if bytes.Contains(raw, []byte(sentinel)) {
			t.Fatalf("%q is in the store files in clear", sentinel)
		}
	}
}

func TestAC8AC9NoSecretOrPersonalFieldIsInTheStoreFilesInClear(t *testing.T) {
	path := pathIn(t)
	s := open(t, path)
	plant(t, s)
	noneInClear(t, rawBytes(t, path))
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	raw := rawBytes(t, path)
	noneInClear(t, raw)
	for _, hashed := range []string{keys.Hash(apiKey), keys.Hash(token)} {
		if !bytes.Contains(raw, []byte(hashed)) {
			t.Fatalf("the hash %s is not in the store, so the check proves nothing", hashed)
		}
	}
}

func TestAC18AnErasedRecordIsGoneFromTheFileBytesBeforeEraseIsDone(t *testing.T) {
	path := pathIn(t)
	s := open(t, path)
	key, body := sealedRecord(t, personal)
	sealed, _ := body.Fields["email"].(string)
	driver := s.Memory(embedded.Name)
	if _, err := driver.PutIfVersion(context.Background(), wire.Put{Key: key, Body: body}); err != nil {
		t.Fatalf("put: %v", err)
	}
	if !bytes.Contains(rawBytes(t, path), []byte(sealed)) {
		t.Fatalf("the sealed field is not in the file, so the check proves nothing")
	}
	if n, err := driver.DeleteSubject(context.Background(), wire.Subject{
		Tenant: "t", SubjectKind: "customer",
		SubjectDigest: "d1",
	}); err != nil || n != 1 {
		t.Fatalf("erase removed %d (%v)", n, err)
	}
	if bytes.Contains(rawBytes(t, path), []byte(sealed)) {
		t.Fatalf("the erased record is still in the file bytes when erase reports done")
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	again := open(t, path)
	defer func() { _ = again.Close() }()
	if bytes.Contains(rawBytes(t, path), []byte(sealed)) {
		t.Fatalf("the erased record is in the file bytes after a reopen")
	}
}
