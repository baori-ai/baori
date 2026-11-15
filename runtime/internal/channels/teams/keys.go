package teams

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// KeysAddress is where Microsoft publishes the keys that sign the Bot Framework's tokens.
const KeysAddress = "https://login.botframework.com/v1/.well-known/keys"

// The bounds of the key set: how much of it is read, how long a fetch may take, how long it is kept, and how soon an
// unknown key id may fetch it again.
const (
	keysLimit   = 1 << 20
	keysTimeout = 10 * time.Second
	keysKept    = 24 * time.Hour
	keysAgain   = time.Minute
)

// ErrNoKey marks a key id the published set does not hold.
var ErrNoKey = errors.New("the published key set holds no such key")

// KeySet is Microsoft's published keys, fetched through the connection's fence and kept a day; an unknown key id or a
// failed fetch tries the set again at most once a minute, so a forged id cannot flood Microsoft.
type KeySet struct {
	http    *http.Client
	address string
	now     func() time.Time
	mu      sync.Mutex
	keys    map[string]signing.TeamsKey
	fetched time.Time
	tried   time.Time
}

// NewKeySet returns a key set read from the address through the transport, KeysAddress when none is given.
func NewKeySet(transport http.RoundTripper, address string, now func() time.Time) *KeySet {
	if address == "" {
		address = KeysAddress
	}
	return &KeySet{http: &http.Client{Transport: transport, Timeout: keysTimeout}, address: address, now: now}
}

// Key gives the published key of a key id.
func (k *KeySet) Key(kid string) (signing.TeamsKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	key, held := k.keys[kid]
	if held && now.Sub(k.fetched) < keysKept {
		return key, nil
	}
	if !k.tried.IsZero() && now.Sub(k.tried) < keysAgain {
		return signing.TeamsKey{}, ErrNoKey
	}
	k.tried = now
	if err := k.fetch(); err != nil {
		return signing.TeamsKey{}, err
	}
	if key, held = k.keys[kid]; !held {
		return signing.TeamsKey{}, ErrNoKey
	}
	return key, nil
}

func (k *KeySet) fetch() error {
	ctx, cancel := context.WithTimeout(context.Background(), keysTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, k.address, http.NoBody)
	if err != nil {
		return err
	}
	response, err := k.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, keysLimit))
	if err != nil || response.StatusCode != http.StatusOK {
		return signing.ErrRefused
	}
	keys, err := signing.ParseTeamsKeys(data)
	if err != nil {
		return err
	}
	k.keys, k.fetched = keys, k.now()
	return nil
}
