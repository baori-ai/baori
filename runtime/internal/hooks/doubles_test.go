package hooks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookstest"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

var errDown = errors.New("the store is down")

// fakeStores are the fake drivers of fakes mode with the in-memory versions.
func fakeStores() hookscheck.Stores {
	return hookscheck.Stores{Memory: memoryfake.New(), Knowledge: knowledgefake.New(), Versions: hookstest.NewVersions()}
}

// downMemory is a memory driver whose reads, puts or lists fail.
type downMemory struct {
	memwire.Driver
	gets, puts, lists, conflicts bool
}

func (d downMemory) Get(ctx context.Context, key memwire.Key) (memwire.Record, bool, error) {
	if d.gets {
		return memwire.Record{}, false, errDown
	}
	return d.Driver.Get(ctx, key)
}

func (d downMemory) PutIfVersion(ctx context.Context, put memwire.Put) (memwire.PutResult, error) {
	switch {
	case d.puts:
		return memwire.PutResult{}, errDown
	case d.conflicts:
		return memwire.PutResult{Outcome: memwire.OutcomeConflict, Version: put.Expected + 1}, nil
	default:
		return d.Driver.PutIfVersion(ctx, put)
	}
}

func (d downMemory) ListSubject(ctx context.Context, subject memwire.Subject) ([]memwire.Record, error) {
	if d.lists {
		return nil, errDown
	}
	return d.Driver.ListSubject(ctx, subject)
}

// downKnowledge is a knowledge driver whose stores fail.
type downKnowledge struct {
	kwire.Driver
}

func (downKnowledge) StoreDocument(context.Context, string, kwire.Document) (int, int, error) {
	return 0, 0, errDown
}

// downVersions are entry versions whose records or lists fail.
type downVersions struct {
	hooks.Versions
	records, lists bool
}

func (d downVersions) Record(ctx context.Context, v hooks.Version) error {
	if d.records {
		return errDown
	}
	return d.Versions.Record(ctx, v)
}

func (d downVersions) List(ctx context.Context, ref hooks.EntryRef, limit int) ([]hooks.Version, error) {
	if d.lists {
		return nil, errDown
	}
	return d.Versions.List(ctx, ref, limit)
}

func wantErr(t *testing.T, err, target error, what string) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("%s gave %v, want %v", what, err, target)
	}
}
