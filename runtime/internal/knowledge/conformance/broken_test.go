package conformance

import (
	"context"
	"errors"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

var errBroken = errors.New("broken on purpose")

// broken is a driver that breaks one call: from its nth time on, the call fails, or answers nothing with no error.
type broken struct {
	wire.Driver
	call  string
	from  int
	fails bool
	mu    sync.Mutex
	seen  int
}

// hit counts a call and says whether it breaks, and gives the error it breaks with.
func (b *broken) hit(call string) (bool, error) {
	if call != b.call {
		return false, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seen++
	if b.seen < b.from {
		return false, nil
	}
	if b.fails {
		return true, errBroken
	}
	return true, nil
}

// calls names every call broken can break.
func calls() []string {
	return []string{
		"Declare",
		"StoreDocument",
		"DeleteDocument",
		"DeleteSubject",
		"SearchWords",
		"SearchMeaning",
		"ListDocuments",
		"Count",
	}
}

func (b *broken) Declare() wire.Declaration {
	if broke, _ := b.hit("Declare"); broke {
		return wire.Declaration{}
	}
	return b.Driver.Declare()
}

func (b *broken) StoreDocument(ctx context.Context, tenant string, document wire.Document) (int, int, error) {
	if broke, err := b.hit("StoreDocument"); broke {
		return 0, 0, err
	}
	return b.Driver.StoreDocument(ctx, tenant, document)
}

func (b *broken) DeleteDocument(ctx context.Context, scope wire.Scope, document string) (int, error) {
	if broke, err := b.hit("DeleteDocument"); broke {
		return 0, err
	}
	return b.Driver.DeleteDocument(ctx, scope, document)
}

func (b *broken) DeleteSubject(ctx context.Context, tenant, subjectKind, subjectDigest string) (int, error) {
	if broke, err := b.hit("DeleteSubject"); broke {
		return 0, err
	}
	return b.Driver.DeleteSubject(ctx, tenant, subjectKind, subjectDigest)
}

func (b *broken) SearchWords(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	if broke, err := b.hit("SearchWords"); broke {
		return nil, err
	}
	return b.Driver.SearchWords(ctx, search)
}

func (b *broken) SearchMeaning(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	if broke, err := b.hit("SearchMeaning"); broke {
		return nil, err
	}
	return b.Driver.SearchMeaning(ctx, search)
}

func (b *broken) ListDocuments(ctx context.Context, scope wire.Scope) ([]wire.DocumentRef, error) {
	if broke, err := b.hit("ListDocuments"); broke {
		return nil, err
	}
	return b.Driver.ListDocuments(ctx, scope)
}

func (b *broken) Count(ctx context.Context, scope wire.Scope) (wire.Counted, error) {
	if broke, err := b.hit("Count"); broke {
		return wire.Counted{}, err
	}
	return b.Driver.Count(ctx, scope)
}
