package keystore

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// ring is the key ring of one purpose over a store. The store is asked on each use, so a key announced or retired by
// another replica is seen without a restart.
type ring struct {
	store   Store
	purpose Purpose
}

func (r *ring) Current(now time.Time) (cryptojob.SecretKey, error) {
	keys, err := r.store.Current(context.Background(), r.purpose, now)
	if err != nil {
		return nil, err
	}
	chosen := keys[0]
	if s, err := suite.Load(); err == nil {
		for _, k := range keys {
			if k.Algorithm == s.Sealing.Cipher {
				chosen = k
			}
		}
	}
	return chosen.Secret(now, false)
}

func (r *ring) ByID(id cryptojob.KeyID) (cryptojob.SecretKey, error) {
	k, err := r.store.Get(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if k.Purpose != r.purpose {
		return nil, refusal(id, "it is a "+string(k.Purpose)+" key, not a "+string(r.purpose)+" key",
			cryptojob.ErrKeyNotFound)
	}
	return k.Secret(time.Time{}, true)
}

// Legacy gives the keys imported from the environment, live first, then previous, then older in list order: the keys
// a value sealed before the header existed was sealed under.
func (r *ring) Legacy() []cryptojob.SecretKey {
	entries, err := r.store.List(context.Background(), r.purpose)
	if err != nil {
		return nil
	}
	entries = slices.DeleteFunc(entries, func(e Entry) bool { return !strings.HasPrefix(string(e.ID), EnvPrefix) })
	slices.SortStableFunc(entries, func(a, b Entry) int { return envRank(a.ID) - envRank(b.ID) })
	out := make([]cryptojob.SecretKey, 0, len(entries))
	for _, e := range entries {
		k, err := r.ByID(e.ID)
		if err == nil {
			out = append(out, k)
		}
	}
	return out
}

// envRank orders the environment labels: live, previous, then older-1, older-2 and on.
func envRank(id cryptojob.KeyID) int {
	label := strings.TrimPrefix(string(id), EnvPrefix)
	switch label {
	case "live":
		return 0
	case "previous":
		return 1
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(label, "older-")); err == nil && n > 0 {
		return 1 + n
	}
	return 1 << 20
}
