package conformance

import (
	"context"
	"errors"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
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
		"Declare", "Get", "PutIfVersion", "Delete", "DeleteSubject", "ListSubject", "ScanExpired", "Count",
		"ScanRelock",
	}
}

func (b *broken) Declare() wire.Declaration {
	if broke, _ := b.hit("Declare"); broke {
		return wire.Declaration{}
	}
	return b.Driver.Declare()
}

func (b *broken) Get(ctx context.Context, key wire.Key) (wire.Record, bool, error) {
	if broke, err := b.hit("Get"); broke {
		return wire.Record{}, false, err
	}
	return b.Driver.Get(ctx, key)
}

func (b *broken) PutIfVersion(ctx context.Context, put wire.Put) (wire.PutResult, error) {
	if broke, err := b.hit("PutIfVersion"); broke {
		return wire.PutResult{}, err
	}
	return b.Driver.PutIfVersion(ctx, put)
}

func (b *broken) Delete(ctx context.Context, key wire.Key) (int, error) {
	if broke, err := b.hit("Delete"); broke {
		return 0, err
	}
	return b.Driver.Delete(ctx, key)
}

func (b *broken) DeleteSubject(ctx context.Context, subject wire.Subject) (int, error) {
	if broke, err := b.hit("DeleteSubject"); broke {
		return 0, err
	}
	return b.Driver.DeleteSubject(ctx, subject)
}

func (b *broken) ListSubject(ctx context.Context, subject wire.Subject) ([]wire.Record, error) {
	if broke, err := b.hit("ListSubject"); broke {
		return nil, err
	}
	return b.Driver.ListSubject(ctx, subject)
}

func (b *broken) ScanExpired(ctx context.Context, scan wire.Scan) ([]wire.Key, error) {
	if broke, err := b.hit("ScanExpired"); broke {
		return nil, err
	}
	return b.Driver.ScanExpired(ctx, scan)
}

func (b *broken) Count(ctx context.Context, of wire.CountOf) (int, error) {
	if broke, err := b.hit("Count"); broke {
		return 0, err
	}
	return b.Driver.Count(ctx, of)
}

func (b *broken) ScanRelock(ctx context.Context, scan wire.RelockScan) (wire.RelockPage, error) {
	if broke, err := b.hit("ScanRelock"); broke {
		return wire.RelockPage{}, err
	}
	return b.Driver.ScanRelock(ctx, scan)
}
