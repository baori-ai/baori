package picture

import (
	"context"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// Sealed is a Picture that digests every personal key value before anything is queued, parked or filed, so the tables
// never hold one. A key is personal when its kind lists its name under personal in brain.json, or when it says so.
type Sealed struct {
	brain.Picture
	Keys     *Keyring
	Settings brain.Settings
}

var _ brain.Picture = Sealed{}

func (s Sealed) sealed(ctx context.Context, tenant string, h brain.Happening) (brain.Happening, error) {
	touches := make([]brain.Touch, len(h.Touches))
	for n, touch := range h.Touches {
		touches[n] = touch
		touches[n].Keys = slices.Clone(touch.Keys)
		for at, key := range touch.Keys {
			personal := key.Personal || slices.Contains(s.Settings.Kinds[touch.Kind].Personal, key.Name)
			if !personal {
				continue
			}
			touches[n].Keys[at].Personal = true
			if strings.HasPrefix(key.Value, digestPrefix) {
				continue
			}
			digest, err := s.Keys.Digest(ctx, tenant, key.Name, key.Value)
			if err != nil {
				return h, err
			}
			touches[n].Keys[at].Value = digest
		}
	}
	h.Touches = touches
	return h, nil
}

// Queue queues the happenings with their personal key values digested.
func (s Sealed) Queue(ctx context.Context, tenant string, hs []brain.Happening) (int, error) {
	sealed := make([]brain.Happening, len(hs))
	for n, h := range hs {
		var err error
		if sealed[n], err = s.sealed(ctx, tenant, h); err != nil {
			return 0, err
		}
	}
	return s.Picture.Queue(ctx, tenant, sealed)
}

// File files a happening with its personal key values digested.
func (s Sealed) File(ctx context.Context, tenant string, h brain.Happening) (brain.Filed, error) {
	sealed, err := s.sealed(ctx, tenant, h)
	if err != nil {
		return brain.Filed{}, err
	}
	return s.Picture.File(ctx, tenant, sealed)
}

// Park parks a happening with its personal key values digested.
func (s Sealed) Park(ctx context.Context, tenant string, h brain.Happening, cause error) error {
	sealed, err := s.sealed(ctx, tenant, h)
	if err != nil {
		return err
	}
	return s.Picture.Park(ctx, tenant, sealed, cause)
}
