package sqlstore_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func newerKey() wire.Key {
	return wire.Key{Tenant: "t", Memory: "m", SubjectKind: "k", SubjectDigest: "e"}
}

// @obligation AC-46
// TestAc46ARekeyingPutMovesTheRecordAndAScanPagesItInDigestOrder proves the SQL driver's re-lock seam: a put that
// replaces an older key stores the new key and deletes the old in one transaction, a replace into another tenant is
// refused, and the scan gives the moved record after the cursor.
func TestAc46ARekeyingPutMovesTheRecordAndAScanPagesItInDigestOrder(t *testing.T) {
	s, _ := seeded(t)
	ctx := context.Background()
	memory := s.Memory(embedded.Name)
	old, other := memoryKey(), wire.Key{Tenant: "u", Memory: "m", SubjectKind: "k", SubjectDigest: "d"}
	if _, err := memory.PutIfVersion(ctx, wire.Put{Key: newerKey(), Replaces: &other}); !errors.Is(err,
		wire.ErrReplaces) {
		t.Fatalf("a replace into another tenant gave %v", err)
	}
	result, err := memory.PutIfVersion(ctx, wire.Put{Key: newerKey(), Replaces: &old})
	if err != nil || result.Outcome != wire.OutcomeStored {
		t.Fatalf("the re-keying put gave %+v, %v", result, err)
	}
	if _, found, err := memory.Get(ctx, old); found || err != nil {
		t.Fatalf("the replaced record is still there: %v, %v", found, err)
	}
	page, err := memory.ScanRelock(ctx, wire.RelockScan{Tenant: "t", Memory: "m", Kind: "k", After: "d", Limit: 1})
	if err != nil || len(page.Records) != 1 || page.Records[0].Key != newerKey() || !page.Done {
		t.Fatalf("the scan gave %+v, %v", page, err)
	}
}

// @obligation AC-46
// TestAc46ARekeyingPutWhoseDeleteIsRefusedAndAScanThatCannotReadAreErrors proves the re-lock seam passes a refused
// delete and an unreadable page on as errors, never as a moved record or an empty page.
func TestAc46ARekeyingPutWhoseDeleteIsRefusedAndAScanThatCannotReadAreErrors(t *testing.T) {
	s, raw := seeded(t)
	ctx := context.Background()
	memory := s.Memory(embedded.Name)
	exec(t, raw, `CREATE TRIGGER refuse_delete_memory BEFORE DELETE ON memory_records
		BEGIN SELECT RAISE(FAIL, 'refused'); END`)
	old := memoryKey()
	if _, err := memory.PutIfVersion(ctx, wire.Put{Key: newerKey(), Replaces: &old}); err == nil {
		t.Fatal("a re-keying put whose delete was refused gave no error")
	}
	exec(t, raw, `UPDATE memory_records SET body = '{'`)
	if _, err := memory.ScanRelock(ctx, wire.RelockScan{Tenant: "t", Memory: "m", Kind: "k"}); err == nil {
		t.Fatal("a scan over an unreadable record gave no error")
	}
}
