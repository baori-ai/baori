package cryptowire

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// LockSigner is the signer of this server's long-lived records, such as an audit record that stores a request: both
// locks of the current server-signing generation, read from the key store at each signature, so a generation the
// schedule announces is used without a restart. With none in the store yet, the first is added and announced now.
func (w *Wired) LockSigner(ctx context.Context) (dsse.Signer, error) {
	if _, err := w.schedule.First(ctx); err != nil {
		return nil, fmt.Errorf("%w: the first server-signing keys cannot be added: %w", ErrRefused, err)
	}
	signer := &locks{w: w}
	if _, err := signer.current(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return signer, nil
}

// locks signs with the current server-signing generation.
type locks struct{ w *Wired }

// KeyID names the first lock of the current generation, as the envelope's first signature does.
func (l *locks) KeyID() string {
	s, err := l.current(context.Background())
	if err != nil {
		return ""
	}
	return s.KeyID()
}

// Sign signs with both locks of the generation current now.
func (l *locks) Sign(pt dsse.PayloadType, payload []byte) ([]byte, error) {
	s, err := l.current(context.Background())
	if err != nil {
		return nil, err
	}
	return s.Sign(pt, payload)
}

func (l *locks) current(ctx context.Context) (dsse.Signer, error) {
	now := l.w.now()
	keys, err := l.w.Store.Current(ctx, keystore.PurposeServerSigning, now)
	if err != nil {
		return nil, err
	}
	g := twolock.Generation{ID: keys[0].Generation, Keys: make([]cryptojob.PrivateKey, 0, len(keys))}
	for _, k := range keys {
		private, err := k.Signer(now)
		if err != nil {
			return nil, err
		}
		g.Keys = append(g.Keys, private)
	}
	return dsse.NewLockSigner(g)
}
