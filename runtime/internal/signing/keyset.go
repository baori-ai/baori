package signing

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// The bounds of a key set: how much of it is read, how long a fetch may take, how long it is kept, and how soon an
// unknown key id may fetch it again.
const (
	keysLimit   = 1 << 20
	keysTimeout = 10 * time.Second
	keysKept    = 24 * time.Hour
	keysAgain   = time.Minute
)

// ErrNoKey marks a key id the published set does not hold.
var ErrNoKey = errors.New("the published key set holds no such key")

// KeySet is one issuer's published keys, fetched only from its one configured address through the fence the caller
// gives and kept a day; an unknown key id or a failed fetch tries the set again at most once a minute, so a forged id
// cannot flood the issuer. A fetch runs outside the lock, one at a time: a check for a kept key never waits on it, and
// checks that need the set while it is fetched wait for that one fetch.
type KeySet struct {
	http    *http.Client
	address string
	now     func() time.Time
	mu      sync.Mutex
	keys    map[string]JWK
	fetched time.Time
	tried   time.Time
	flight  *flight
}

// flight is one fetch of the set under way, done when its keys or its error are known.
type flight struct {
	done chan struct{}
	err  error
}

// NewKeySet returns a key set read from the address through the transport.
func NewKeySet(transport http.RoundTripper, address string, now func() time.Time) *KeySet {
	return &KeySet{http: &http.Client{Transport: transport, Timeout: keysTimeout}, address: address, now: now}
}

// Key gives the published key of a key id.
func (k *KeySet) Key(kid string) (JWK, error) {
	key, found, waiting, err := k.kept(kid)
	if found || err != nil {
		return key, err
	}
	<-waiting.done
	if waiting.err != nil {
		return JWK{}, waiting.err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if key, found = k.keys[kid]; !found {
		return JWK{}, ErrNoKey
	}
	return key, nil
}

// kept gives a key held and fresh, or the fetch to wait for: the one under way, or one it starts when the last try
// is a minute old. Within that minute an unknown key id is refused.
func (k *KeySet) kept(kid string) (JWK, bool, *flight, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	if key, held := k.keys[kid]; held && now.Sub(k.fetched) < keysKept {
		return key, true, nil, nil
	}
	if k.flight != nil {
		return JWK{}, false, k.flight, nil
	}
	if !k.tried.IsZero() && now.Sub(k.tried) < keysAgain {
		return JWK{}, false, nil, ErrNoKey
	}
	k.tried = now
	k.flight = &flight{done: make(chan struct{})}
	go k.land(k.flight)
	return JWK{}, false, k.flight, nil
}

// land fetches the set outside the lock, keeps what it read, and lets every check waiting on the fetch go on.
func (k *KeySet) land(started *flight) {
	keys, err := k.fetch()
	k.mu.Lock()
	defer k.mu.Unlock()
	if err == nil {
		k.keys, k.fetched = keys, k.now()
	}
	started.err, k.flight = err, nil
	close(started.done)
}

func (k *KeySet) fetch() (map[string]JWK, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keysTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, k.address, http.NoBody)
	if err != nil {
		return nil, err
	}
	response, err := k.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, keysLimit))
	if err != nil || response.StatusCode != http.StatusOK {
		return nil, ErrRefused
	}
	return ParseKeys(data)
}

type publishedKey struct {
	Kty          string   `json:"kty"`
	Kid          string   `json:"kid"`
	N            string   `json:"n"`
	E            string   `json:"e"`
	Crv          string   `json:"crv"`
	X            string   `json:"x"`
	Y            string   `json:"y"`
	Endorsements []string `json:"endorsements"`
}

// ParseKeys reads a published key set, each RSA or P-256 key by its id; a key that cannot be read is left out.
func ParseKeys(data []byte) (map[string]JWK, error) {
	var set struct {
		Keys []publishedKey `json:"keys"`
	}
	if err := json.Unmarshal(data, &set); err != nil {
		return nil, ErrRefused
	}
	keys := map[string]JWK{}
	for _, one := range set.Keys {
		if public := one.public(); public != nil {
			keys[one.Kid] = JWK{Public: public, Endorsements: one.Endorsements}
		}
	}
	return keys, nil
}

func (p publishedKey) public() any {
	first, firstErr := base64.RawURLEncoding.DecodeString(p.N + p.X)
	second, secondErr := base64.RawURLEncoding.DecodeString(p.E + p.Y)
	if firstErr != nil || secondErr != nil || len(first) == 0 || len(second) == 0 {
		return nil
	}
	if p.Kty == "RSA" && p.X == "" && len(second) <= 4 {
		return &rsa.PublicKey{N: new(big.Int).SetBytes(first), E: int(new(big.Int).SetBytes(second).Int64())}
	}
	return p.curvePoint(first, second)
}

func (p publishedKey) curvePoint(x, y []byte) any {
	if p.Kty != "EC" || p.Crv != "P-256" || p.N != "" || len(x) != 32 || len(y) != 32 {
		return nil
	}
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append([]byte{4}, append(x, y...)...))
	if err != nil {
		return nil
	}
	return key
}
